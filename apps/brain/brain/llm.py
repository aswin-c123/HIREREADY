"""Calls to the local model through Ollama, built so a bad moment never ends an interview.

Every call goes down a ladder until one works:
  level 0  the main model with every layer on the GPU (fast, needs free GPU memory)
  level 1  the main model with Ollama's own split between GPU and CPU (slower, always loads)
  level 2  the smaller fallback model on the GPU
A failure at level 0 or 1 is remembered, so later calls start lower, and level 0 is tried again after a while,
because GPU memory may have been freed. The current level is reported by /health so the page can say
"slower right now" instead of failing.
"""
from __future__ import annotations

import json
import re
import time
from dataclasses import dataclass, asdict
from typing import Any, AsyncIterator, Callable

import httpx

from .config import CFG


class LLMError(Exception):
    pass


@dataclass
class Trace:
    name: str
    ms: int
    model: str
    level: int
    ok: bool
    tokens: int = 0
    note: str = ""

    def as_dict(self) -> dict[str, Any]:
        return asdict(self)


_SAY_RE = re.compile(r'"say"\s*:\s*"')
_ESC = {'"': '"', "\\": "\\", "/": "/", "b": "\b", "f": "\f", "n": "\n", "r": "\r", "t": "\t"}


def extract_say(partial: str) -> str:
    """The text of the "say" field decoded so far from a partly received JSON object."""
    m = _SAY_RE.search(partial)
    if not m:
        return ""
    out: list[str] = []
    i = m.end()
    n = len(partial)
    while i < n:
        ch = partial[i]
        if ch == '"':
            break
        if ch == "\\":
            if i + 1 >= n:
                break
            nxt = partial[i + 1]
            if nxt == "u":
                if i + 6 > n:
                    break
                try:
                    out.append(chr(int(partial[i + 2:i + 6], 16)))
                except ValueError:
                    pass
                i += 6
                continue
            out.append(_ESC.get(nxt, nxt))
            i += 2
            continue
        out.append(ch)
        i += 1
    return "".join(out)


class LLM:
    def __init__(self) -> None:
        self.client = httpx.AsyncClient(base_url=CFG.ollama_url, timeout=httpx.Timeout(CFG.call_timeout_s, connect=3))
        self.level = 0
        self.level_since = 0.0
        self.last_error = ""

    # ---- ladder -------------------------------------------------------------------------------
    def _levels(self) -> list[tuple[str, int | None]]:
        return [(CFG.model, CFG.num_gpu), (CFG.model, None), (CFG.fallback_model, CFG.num_gpu)]

    def _start(self) -> int:
        if self.level and time.time() - self.level_since > CFG.recover_after_s:
            self.level = 0
        return self.level

    def _drop_to(self, level: int, why: str) -> None:
        if level > self.level:
            self.level, self.level_since = level, time.time()
        self.last_error = why[:200]

    @property
    def degraded(self) -> bool:
        return self.level > 0

    def _body(self, level: int, messages: list[dict], schema: dict | None, temperature: float, max_tokens: int, stream: bool) -> dict:
        model, gpu = self._levels()[level]
        opts: dict[str, Any] = {"num_ctx": CFG.num_ctx, "temperature": temperature, "num_predict": max_tokens}
        if gpu is not None:
            opts["num_gpu"] = gpu
        body: dict[str, Any] = {"model": model, "messages": messages, "stream": stream, "keep_alive": CFG.keep_alive, "options": opts}
        if schema is not None:
            body["format"] = schema
        if "instruct" not in model:
            body["think"] = False
        return body

    # ---- calls --------------------------------------------------------------------------------
    async def chat_json(
        self,
        name: str,
        messages: list[dict],
        schema: dict,
        *,
        check: Callable[[dict], str | None] | None = None,
        temperature: float = 0.3,
        max_tokens: int = 300,
    ) -> tuple[dict, Trace]:
        """One JSON answer that matches the schema and passes `check` (which returns a problem text, or None)."""
        last = "no attempt"
        for level in range(self._start(), len(self._levels())):
            for attempt in range(2):
                t0 = time.perf_counter()
                model = self._levels()[level][0]
                try:
                    r = await self.client.post("/api/chat", json=self._body(level, messages, schema, temperature + 0.2 * attempt, max_tokens, False))
                    if r.status_code >= 400:
                        last = f"HTTP {r.status_code}: {r.text[:160]}"
                        self._drop_to(level + 1, last)
                        break  # a load or memory error: go to the next level, retrying will not help
                    d = r.json()
                    data = json.loads(d["message"]["content"])
                    if not isinstance(data, dict):
                        raise ValueError("not an object")
                    problem = check(data) if check else None
                    if problem:
                        last = problem
                        continue
                    ms = int((time.perf_counter() - t0) * 1000)
                    return data, Trace(name, ms, model, level, True, int(d.get("eval_count", 0)), "")
                except (httpx.ConnectError, httpx.ConnectTimeout) as e:
                    raise LLMError(f"model server is not running: {e}") from e
                except (httpx.ReadTimeout, httpx.RemoteProtocolError, httpx.ReadError) as e:
                    last = f"{type(e).__name__}"
                    self._drop_to(level + 1, last)
                    break
                except (ValueError, KeyError, json.JSONDecodeError) as e:
                    last = f"bad output: {e}"
        raise LLMError(f"{name} failed: {last}")

    async def stream_json(
        self,
        name: str,
        messages: list[dict],
        schema: dict,
        *,
        temperature: float = 0.3,
        max_tokens: int = 120,
    ) -> AsyncIterator[tuple[str, Any]]:
        """Yields ("say", text_so_far) while the model writes, then ("final", dict, Trace).

        Raises LLMError if no level can produce a complete JSON object.
        """
        last = "no attempt"
        for level in range(self._start(), len(self._levels())):
            t0 = time.perf_counter()
            model = self._levels()[level][0]
            text, tokens, emitted = "", 0, ""
            try:
                async with self.client.stream("POST", "/api/chat", json=self._body(level, messages, schema, temperature, max_tokens, True)) as r:
                    if r.status_code >= 400:
                        body = (await r.aread()).decode("utf-8", "replace")[:160]
                        last = f"HTTP {r.status_code}: {body}"
                        self._drop_to(level + 1, last)
                        continue
                    async for line in r.aiter_lines():
                        if not line:
                            continue
                        d = json.loads(line)
                        text += d.get("message", {}).get("content", "")
                        if d.get("done"):
                            tokens = int(d.get("eval_count", 0))
                        say = extract_say(text)
                        if len(say) > len(emitted):
                            emitted = say
                            yield ("say", say)
                data = json.loads(text)
                if not isinstance(data, dict):
                    raise ValueError("not an object")
                yield ("final", data, Trace(name, int((time.perf_counter() - t0) * 1000), model, level, True, tokens, ""))
                return
            except (httpx.ConnectError, httpx.ConnectTimeout) as e:
                raise LLMError(f"model server is not running: {e}") from e
            except (httpx.ReadTimeout, httpx.RemoteProtocolError, httpx.ReadError) as e:
                last = type(e).__name__
                self._drop_to(level + 1, last)
            except (ValueError, json.JSONDecodeError) as e:
                last = f"bad output: {e}"
                if emitted:
                    # the caller already received words from this attempt; do not start a different sentence
                    raise LLMError(f"{name} stopped part way: {last}") from e
        raise LLMError(f"{name} failed: {last}")

    async def warm(self) -> bool:
        """Load the model into memory now, so the first real call is not a 3 to 87 second cold start."""
        try:
            await self.chat_json("warm", [{"role": "user", "content": 'Reply with {"ok": true}'}],
                                 {"type": "object", "properties": {"ok": {"type": "boolean"}}, "required": ["ok"]}, max_tokens=8)
            return True
        except LLMError:
            return False

    async def ping(self) -> bool:
        try:
            r = await self.client.get("/api/version", timeout=2)
            return r.status_code == 200
        except httpx.HTTPError:
            return False

    async def aclose(self) -> None:
        await self.client.aclose()
