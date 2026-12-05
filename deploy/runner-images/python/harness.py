"""Sandbox harness for HireReady's code runner.

Reads one JSON request on stdin and writes one JSON result line, prefixed with
the request's random token, to the real stdout. User output is captured, so a
print() in user code can never forge or corrupt the result.

The harness never sees expected outputs: it only executes code on inputs and
returns serialized outputs. Comparison happens in the Go API.

Request:
  {"mode": "run", "token": str, "code": str, "time_limit_ms": int,
   "spec": {"name": str, "params": [{"name": str, "type": str}], "returns": str},
   "inputs": [{param_name: json_value, ...}, ...]}
  {"mode": "generate", "token": str, "code": str, "seed": int}

Design problems (a class with state) use a different spec and input shape:
  spec:  {"kind": "design", "class": str,
          "methods": [{"name": str, "params": [...], "returns": str}, ...]}
  input: {"ops": ["ClassName", "method", ...], "args": [[...], [...], ...]}
  The first op constructs the object (its output is null); each later op calls
  a method. The case's output is the list of return values, one per op.

Types: int, float, str, bool, None, list[T], ListNode, TreeNode (level order, null for gaps).
"""

import io
import json
import os
import random
import signal
import sys
import time
import traceback

MAX_CAPTURE = 2048
MAX_OUTPUT_CHARS = 200_000


class ListNode:
    def __init__(self, val=0, next=None):
        self.val = val
        self.next = next

    def __repr__(self):
        return f"ListNode({self.val})"


class TreeNode:
    def __init__(self, val=0, left=None, right=None):
        self.val = val
        self.left = left
        self.right = right

    def __repr__(self):
        return f"TreeNode({self.val})"


class TimeLimit(Exception):
    pass


def _inner(t):
    t = t.strip()
    if t.startswith("list[") and t.endswith("]"):
        return t[5:-1]
    return None


def to_list_node(values):
    head = cur = None
    for v in values:
        node = ListNode(v)
        if head is None:
            head = cur = node
        else:
            cur.next = node
            cur = node
    return head


def from_list_node(node, limit=100_000):
    out = []
    while node is not None and len(out) < limit:
        out.append(node.val)
        node = node.next
    return out


def to_tree(values):
    if not values or values[0] is None:
        return None
    root = TreeNode(values[0])
    queue, i = [root], 1
    while queue and i < len(values):
        node = queue.pop(0)
        if i < len(values) and values[i] is not None:
            node.left = TreeNode(values[i])
            queue.append(node.left)
        i += 1
        if i < len(values) and values[i] is not None:
            node.right = TreeNode(values[i])
            queue.append(node.right)
        i += 1
    return root


def from_tree(root, limit=100_000):
    if root is None:
        return []
    out, queue = [], [root]
    while queue and len(out) < limit:
        node = queue.pop(0)
        if node is None:
            out.append(None)
            continue
        out.append(node.val)
        queue.append(node.left)
        queue.append(node.right)
    while out and out[-1] is None:
        out.pop()
    return out


def decode(value, t):
    t = t.strip()
    if t == "ListNode":
        return to_list_node(value or [])
    if t == "TreeNode":
        return to_tree(value or [])
    inner = _inner(t)
    if inner is not None and value is not None:
        return [decode(v, inner) for v in value]
    if t == "float" and value is not None:
        return float(value)
    return value


def encode(value, t):
    t = (t or "").strip()
    if isinstance(value, ListNode) or (t == "ListNode" and value is None):
        return from_list_node(value)
    if isinstance(value, TreeNode) or (t == "TreeNode" and value is None):
        return from_tree(value)
    inner = _inner(t)
    if isinstance(value, (list, tuple)):
        return [encode(v, inner or "") for v in value]
    if isinstance(value, (set, frozenset)):
        return [encode(v, inner or "") for v in value]
    if isinstance(value, float) and (value != value or value in (float("inf"), float("-inf"))):
        return str(value)
    if value is None or isinstance(value, (bool, int, float, str)):
        return value
    raise TypeError(f"cannot return a value of type {type(value).__name__}")


def short_error(exc):
    tb = traceback.extract_tb(exc.__traceback__)
    user = [f for f in tb if f.filename == "solution.py"]
    where = f" (line {user[-1].lineno})" if user else ""
    return f"{type(exc).__name__}: {exc}{where}"[:500]


def on_alarm(_signum, _frame):
    raise TimeLimit()


def run_design(req, ns):
    spec = req["spec"]
    cname = spec["class"]
    limit = max(50, int(req.get("time_limit_ms", 1000))) / 1000.0
    signal.signal(signal.SIGALRM, on_alarm)
    cls = ns.get(cname)
    if not isinstance(cls, type):
        return {"status": "compile_error", "error": f"Define a class named {cname}."}
    methods = {m["name"]: m for m in spec.get("methods", [])}
    init = methods.get("__init__", {"params": []})
    results = []
    for case in req.get("inputs", []):
        buf = io.StringIO()
        sys.stdout = buf
        entry = {"status": "ok"}
        call, op = 0, cname
        try:
            ops, args = case.get("ops") or [], case.get("args") or []
            out = []
            signal.setitimer(signal.ITIMER_REAL, limit)
            t0 = time.perf_counter()
            try:
                obj = None
                for call, (op, a) in enumerate(zip(ops, args)):
                    if call == 0:
                        obj = cls(*[decode(v, p["type"]) for v, p in zip(a, init["params"])])
                        out.append(None)
                        continue
                    m = methods.get(op)
                    if m is None or op.startswith("_"):
                        raise AttributeError(f"{cname} has no method {op}")
                    r = getattr(obj, op)(*[decode(v, p["type"]) for v, p in zip(a, m["params"])])
                    out.append(encode(r, m.get("returns", "")))
            finally:
                elapsed = time.perf_counter() - t0
                signal.setitimer(signal.ITIMER_REAL, 0)
            entry["ms"] = round(elapsed * 1000, 2)
            entry["output"] = out
        except TimeLimit:
            entry = {"status": "tle", "ms": round(limit * 1000, 2)}
        except MemoryError:
            entry = {"status": "mle", "error": "MemoryError"}
        except Exception as exc:  # user code may raise anything
            entry = {"status": "runtime_error", "error": f"call {call + 1}, {op}: {short_error(exc)}"[:500]}
        finally:
            sys.stdout = sys.__stdout__
        captured = buf.getvalue()
        if captured:
            entry["stdout"] = captured[:MAX_CAPTURE]
        results.append(entry)
    return {"status": "ok", "results": results}


def run(req, ns):
    spec = req["spec"]
    if spec.get("kind") == "design":
        return run_design(req, ns)
    params = spec.get("params", [])
    limit = max(50, int(req.get("time_limit_ms", 1000))) / 1000.0
    signal.signal(signal.SIGALRM, on_alarm)
    results = []
    sol_cls = ns.get("Solution")
    if sol_cls is None:
        return {"status": "compile_error", "error": "Define a class named Solution."}
    for case in req.get("inputs", []):
        buf = io.StringIO()
        sys.stdout = buf
        entry = {"status": "ok"}
        try:
            args = [decode(case.get(p["name"]), p["type"]) for p in params]
            fn = getattr(sol_cls(), spec["name"])
            signal.setitimer(signal.ITIMER_REAL, limit)
            t0 = time.perf_counter()
            try:
                out = fn(*args)
            finally:
                elapsed = time.perf_counter() - t0
                signal.setitimer(signal.ITIMER_REAL, 0)
            entry["ms"] = round(elapsed * 1000, 2)
            entry["output"] = encode(out, spec.get("returns", ""))
        except TimeLimit:
            entry = {"status": "tle", "ms": round(limit * 1000, 2)}
        except RecursionError as exc:
            entry = {"status": "runtime_error", "error": short_error(exc)}
        except MemoryError:
            entry = {"status": "mle", "error": "MemoryError"}
        except Exception as exc:  # user code may raise anything
            entry = {"status": "runtime_error", "error": short_error(exc)}
        finally:
            sys.stdout = sys.__stdout__
        captured = buf.getvalue()
        if captured:
            entry["stdout"] = captured[:MAX_CAPTURE]
        results.append(entry)
    return {"status": "ok", "results": results}


def generate(req, ns):
    gen = ns.get("gen")
    if gen is None:
        return {"status": "compile_error", "error": "Generator must define gen(rng)."}
    inputs = gen(random.Random(int(req.get("seed", 1))))
    return {"status": "ok", "inputs": inputs}


def main():
    real_out = os.fdopen(os.dup(1), "w")
    sys.stdout = io.StringIO()
    token = ""
    try:
        req = json.loads(sys.stdin.read())
        token = str(req.get("token", ""))
        sys.setrecursionlimit(5000)
        ns = {"__name__": "solution", "ListNode": ListNode, "TreeNode": TreeNode}
        try:
            exec("from typing import *", ns)
            code = compile(req.get("code", ""), "solution.py", "exec")
            exec(code, ns)
        except SyntaxError as exc:
            result = {"status": "compile_error", "error": f"SyntaxError: {exc.msg} (line {exc.lineno})"}
        except Exception as exc:
            result = {"status": "compile_error", "error": short_error(exc)}
        else:
            result = generate(req, ns) if req.get("mode") == "generate" else run(req, ns)
    except Exception as exc:  # harness failure, never user-caused output
        result = {"status": "internal", "error": f"{type(exc).__name__}: {exc}"[:500]}
    text = json.dumps(result, separators=(",", ":"))
    if len(text) > MAX_OUTPUT_CHARS * 50:
        text = json.dumps({"status": "internal", "error": "result too large"})
    real_out.write(token + text + "\n")
    real_out.flush()


if __name__ == "__main__":
    main()
