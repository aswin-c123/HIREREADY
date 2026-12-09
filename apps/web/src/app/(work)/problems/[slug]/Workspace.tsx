"use client";

import Editor, { loader, type BeforeMount, type OnMount } from "@monaco-editor/react";
import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import Markdown from "react-markdown";
import { LogoMark } from "@/components/Logo";
import { LoadError, Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { ago, difficultyLabel, verdictLabel } from "@/lib/format";
import { useApi } from "@/lib/useApi";

// Load the editor from our own origin (public/monaco, copied by scripts/copy-monaco.mjs), not from a public CDN.
loader.config({ paths: { vs: "/monaco/vs" } });

type Param = { name: string; type: string };
// A function problem has name, params and returns. A design problem has a
// class and methods, and each test is a call sequence {ops, args}.
type Spec = { kind?: "design"; name?: string; params?: Param[]; returns?: string; class?: string; methods?: { name: string; params: Param[] }[] };
type Problem = {
  slug: string; title: string; difficulty: string; tags: string[];
  topic: { slug: string; name: string }; position: number; in_topic: number;
  description: string; constraints: string; spec: Spec; time_limit_ms: number;
  starter_code: string; examples: { input: Record<string, unknown>; expected: unknown; explanation?: string }[];
  hints: string[]; hints_total: number; status: string; last_code: string;
};
type CaseOut = { index: number; group: string; hidden: boolean; custom?: boolean; status: string; input?: Record<string, unknown>; expected?: unknown; output?: unknown; ms: number; error?: string; stdout?: string };
type Verdict = { status: string; error?: string; passed: number; total: number; runtime_ms: number; cases: CaseOut[]; groups?: { name: string; passed: number; total: number }[] };
type Result = { kind: "run" | "submit"; verdict: Verdict; newlySolved?: boolean } | { kind: "error"; message: string };
type Sub = { id: string; status: string; passed: number; total: number; runtime_ms: number; created_at: string };

const show = (v: unknown) => JSON.stringify(v);
const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const isDesign = (spec: Spec) => spec.kind === "design";
type Calls = { ops: string[]; args: unknown[][] };
const callText = (op: string, args: unknown[] = []) => `${op}(${args.map(show).join(", ")})`;
/** One test input as text: "nums = [1,2], target = 3" or "MinStack(), push(1), getMin()". */
const inputText = (spec: Spec, input: Record<string, unknown> = {}) => {
  if (isDesign(spec)) {
    const { ops = [], args = [] } = input as Partial<Calls>;
    return ops.map((op, i) => callText(op, args[i])).join(", ");
  }
  return (spec.params ?? []).map((p) => `${p.name} = ${show(input[p.name])}`).join(", ");
};
/** For a design case, the first call whose return value differs. */
const firstDiff = (input: Record<string, unknown> | undefined, expected: unknown, output: unknown) => {
  if (!input || !Array.isArray(expected) || !Array.isArray(output)) return null;
  const { ops = [], args = [] } = input as Partial<Calls>;
  for (let i = 0; i < Math.max(expected.length, output.length); i++) {
    if (show(expected[i]) !== show(output[i])) {
      return `First difference at call ${i + 1}, ${callText(ops[i] ?? "?", args[i])}: expected ${show(expected[i])}, got ${show(output[i])}`;
    }
  }
  return null;
};

export function Workspace({ slug }: { slug: string }) {
  const { data: p, error, reload } = useApi<Problem>(`/problems/${slug}`);
  if (error) {
    return (
      <Shell>
        <div style={{ padding: 32, maxWidth: 640 }}>
          {error.status === 404 ? (
            <p>That problem does not exist. <Link href="/dsa" className="tlink" style={{ textDecoration: "underline" }}>Open the roadmap</Link></p>
          ) : (
            <LoadError message={error.message} onRetry={reload} />
          )}
        </div>
      </Shell>
    );
  }
  if (!p) return <Shell><div style={{ padding: 32 }}><Loading label="Loading the problem" /></div></Shell>;
  return <Loaded key={p.slug} p={p} />;
}

function Shell({ children, header }: { children: React.ReactNode; header?: React.ReactNode }) {
  return (
    <div style={{ height: "100dvh", minHeight: 640, display: "flex", flexDirection: "column", background: "var(--color-paper)" }}>
      <header style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "12px 16px", padding: "8px 16px", borderBottom: "1px solid var(--color-rule)", background: "var(--color-deep)" }}>
        <Link href="/dashboard" aria-label="HireReady dashboard" style={{ display: "flex", padding: 4 }}><LogoMark /></Link>
        {header ?? <span style={{ flex: 1 }} />}
      </header>
      {children}
    </div>
  );
}

function Loaded({ p }: { p: Problem }) {
  const [code, setCode] = useState(p.last_code || p.starter_code);
  const [saveState, setSaveState] = useState<"saved" | "saving" | "unsaved" | "error">("saved");
  const savedRef = useRef(code);
  const [ltab, setLtab] = useState<"desc" | "hints" | "subs">("desc");
  const [btab, setBtab] = useState<"cases" | "custom" | "result">("cases");
  const [busy, setBusy] = useState<null | "run" | "submit">(null);
  const [result, setResult] = useState<Result | null>(null);
  const [solved, setSolved] = useState(p.status === "solved");
  const [hints, setHints] = useState(p.hints);
  const [hintBusy, setHintBusy] = useState(false);
  const [custom, setCustom] = useState("");
  const [customErr, setCustomErr] = useState<string | null>(null);
  const [subsTick, setSubsTick] = useState(0);
  const resultRef = useRef<HTMLDivElement>(null);

  // draft autosave, 1.5 s after typing stops
  useEffect(() => {
    if (code === savedRef.current) return;
    setSaveState("unsaved");
    const t = setTimeout(async () => {
      setSaveState("saving");
      try {
        await api(`/problems/${p.slug}/draft`, { method: "PUT", body: JSON.stringify({ code }) });
        savedRef.current = code;
        setSaveState("saved");
      } catch {
        setSaveState("error");
      }
    }, 1500);
    return () => clearTimeout(t);
  }, [code, p.slug]);

  const parseCustom = useCallback((): Record<string, unknown>[] | null => {
    const lines = custom.split("\n").map((l) => l.trim()).filter(Boolean);
    const out: Record<string, unknown>[] = [];
    for (const [i, line] of lines.entries()) {
      let v: unknown;
      try {
        v = JSON.parse(line);
      } catch {
        setCustomErr(`Line ${i + 1} is not valid JSON.`);
        return null;
      }
      const isObj = v !== null && typeof v === "object" && !Array.isArray(v);
      const params = p.spec.params ?? [];
      if (isDesign(p.spec)) {
        if (isObj && Array.isArray((v as Calls).ops) && Array.isArray((v as Calls).args)) out.push(v as Record<string, unknown>);
        else {
          setCustomErr(`Line ${i + 1} needs {"ops": ["${p.spec.class}", ...], "args": [[], ...]}.`);
          return null;
        }
      } else if (isObj && params.every((pr) => pr.name in (v as object))) out.push(v as Record<string, unknown>);
      else if (params.length === 1) out.push({ [params[0].name]: v });
      else {
        setCustomErr(`Line ${i + 1} needs every parameter: ${params.map((x) => x.name).join(", ")}.`);
        return null;
      }
    }
    if (out.length > 5) {
      setCustomErr("Up to 5 custom inputs per run.");
      return null;
    }
    setCustomErr(null);
    return out;
  }, [custom, p.spec]);

  const execute = useCallback(
    async (kind: "run" | "submit") => {
      if (busy) return;
      let customInputs: Record<string, unknown>[] = [];
      if (kind === "run") {
        const parsed = parseCustom();
        if (!parsed) {
          setBtab("custom");
          return;
        }
        customInputs = parsed;
      }
      setBusy(kind);
      setBtab("result");
      try {
        if (kind === "run") {
          const v = await api<Verdict>(`/problems/${p.slug}/run`, { method: "POST", body: JSON.stringify({ code, custom_inputs: customInputs }) });
          setResult({ kind, verdict: v });
        } else {
          const r = await api<{ verdict: Verdict; newly_solved: boolean }>(`/problems/${p.slug}/submit`, { method: "POST", body: JSON.stringify({ code }) });
          setResult({ kind, verdict: r.verdict, newlySolved: r.newly_solved });
          if (r.verdict.status === "accepted") setSolved(true);
          setSubsTick((t) => t + 1);
        }
        savedRef.current = code; // run and submit store the code as the draft too
        setSaveState("saved");
      } catch (e) {
        setResult({ kind: "error", message: e instanceof ApiError ? e.message : "Could not reach the server" });
      } finally {
        setBusy(null);
        resultRef.current?.focus();
      }
    },
    [busy, code, p.slug, parseCustom],
  );

  // keyboard: Ctrl+Enter runs, Ctrl+Shift+Enter submits (also inside the editor)
  const execRef = useRef(execute);
  useEffect(() => {
    execRef.current = execute;
  }, [execute]);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
        e.preventDefault();
        void execRef.current(e.shiftKey ? "submit" : "run");
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const beforeMount: BeforeMount = (monaco) => {
    const css = getComputedStyle(document.documentElement);
    const v = (n: string) => css.getPropertyValue(n).trim();
    const hex = (n: string) => v(n).replace("#", "");
    monaco.editor.defineTheme("hireready", {
      base: "vs-dark",
      inherit: true,
      rules: [
        { token: "keyword", foreground: hex("--code-kw") },
        { token: "number", foreground: hex("--code-num") },
        { token: "comment", foreground: hex("--color-muted") },
        { token: "string", foreground: hex("--code-fn") },
      ],
      colors: {
        "editor.background": v("--color-deep"),
        "editor.foreground": v("--color-ink"),
        "editorLineNumber.foreground": v("--color-muted"),
        "editorLineNumber.activeForeground": v("--color-ink-2"),
        "editorCursor.foreground": v("--color-accent"),
        "editor.lineHighlightBackground": v("--color-paper-2"),
        "editor.selectionBackground": v("--color-paper-3"),
        "editorIndentGuide.background1": v("--color-paper-3"),
      },
    });
  };
  const onMount: OnMount = (editor, monaco) => {
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyCode.Enter, () => void execRef.current("run"));
    editor.addCommand(monaco.KeyMod.CtrlCmd | monaco.KeyMod.Shift | monaco.KeyCode.Enter, () => void execRef.current("submit"));
  };

  const revealHint = async () => {
    setHintBusy(true);
    try {
      const r = await api<{ hints: string[] }>(`/problems/${p.slug}/hint`, { method: "POST" });
      setHints(r.hints);
    } catch {
      /* the button stays available to retry */
    } finally {
      setHintBusy(false);
    }
  };

  const saveLabel = { saved: "Draft saved", saving: "Saving", unsaved: "Unsaved changes", error: "Draft not saved, retrying on next edit" }[saveState];
  const fontFamily = typeof window === "undefined" ? "monospace" : getComputedStyle(document.documentElement).getPropertyValue("--font-mono");

  return (
    <Shell
      header={
        <>
          <nav aria-label="Breadcrumb" style={{ display: "flex", flexWrap: "wrap", gap: 8, fontSize: 14, flex: 1, minWidth: 200 }}>
            <Link href="/dsa" className="tlink">DSA roadmap</Link>
            <span className="muted" aria-hidden="true">/</span>
            <Link href={`/dsa?topic=${p.topic.slug}`} className="tlink">{p.topic.name}</Link>
            <span className="muted" aria-hidden="true">/</span>
            <span aria-current="page">Problem {p.position} of {p.in_topic}</span>
          </nav>
          <span className="muted" style={{ fontSize: 14 }}>Python 3.12</span>
          <button type="button" className="btn" onClick={() => void execute("run")} disabled={!!busy} aria-keyshortcuts="Control+Enter" title="Run sample cases (Ctrl+Enter)">
            {busy === "run" ? <span className="spinner" aria-hidden="true" /> : <svg className="ico" viewBox="0 0 24 24" aria-hidden="true"><path d="M7 5v14l11-7z" /></svg>}
            {busy === "run" ? "Running" : "Run"}
          </button>
          <button type="button" className="btn btn-primary" onClick={() => void execute("submit")} disabled={!!busy} aria-keyshortcuts="Control+Shift+Enter" title="Submit against every test (Ctrl+Shift+Enter)">
            {busy === "submit" && <span className="spinner" aria-hidden="true" />}
            {busy === "submit" ? "Judging" : "Submit"}
          </button>
        </>
      }
    >
      <div style={{ flex: 1, minHeight: 0, display: "flex", flexWrap: "wrap", gap: 8, padding: 8 }}>
        <section className="card" style={{ flex: "1 1 420px", minWidth: 0, height: "100%", minHeight: 480, display: "flex", flexDirection: "column", overflow: "hidden" }}>
          <Tabs
            label="Problem"
            value={ltab}
            onChange={setLtab}
            items={[["desc", "Description"], ["hints", "Hints"], ["subs", "Submissions"]]}
          />
          <div role="tabpanel" style={{ flex: 1, overflowY: "auto", padding: 24 }}>
            {ltab === "desc" && (
              <>
                <h1 style={{ fontSize: 24 }}>{p.title}</h1>
                <p className="muted" style={{ fontSize: 14, margin: "4px 0 20px" }}>
                  {difficultyLabel[p.difficulty]}. {p.tags.join(", ")}
                  {solved && <span className="ok">. Solved</span>}
                </p>
                <div className="prose-q"><Markdown>{p.description}</Markdown></div>
                {p.examples.map((ex, i) => (
                  <div key={i}>
                    <h2 style={{ fontSize: 15, margin: "20px 0 8px" }}>Example {i + 1}</h2>
                    <pre className="code"><code>{`${isDesign(p.spec) ? "Calls: " : "Input: "} ${inputText(p.spec, ex.input)}\nOutput: ${show(ex.expected)}${ex.explanation ? `\nReason: ${ex.explanation.replace(/`/g, "")}` : ""}`}</code></pre>
                  </div>
                ))}
                <h2 style={{ fontSize: 15, margin: "20px 0 8px" }}>Constraints</h2>
                <div className="prose-q">
                  <Markdown>{`${p.constraints}\n- ${p.time_limit_ms} ms per test`}</Markdown>
                </div>
              </>
            )}
            {ltab === "hints" && (
              <>
                <p className="muted" style={{ fontSize: 14, marginBottom: 16 }}>Hints open one at a time and never affect your solved status</p>
                <ol style={{ listStyle: "none", margin: "0 0 16px", padding: 0, display: "flex", flexDirection: "column", gap: 8 }}>
                  {Array.from({ length: p.hints_total }, (_, i) => (
                    <li key={i} style={{ display: "flex", gap: 12, padding: 12, border: "1px solid var(--color-rule)", borderRadius: "var(--radius-control)" }}>
                      <span className={i < hints.length ? "bub on" : "bub"} style={{ marginTop: 4 }} />
                      <div>
                        <div className="ink2" style={{ fontSize: 13 }}>Hint {i + 1}</div>
                        <div className={i < hints.length ? "prose-q" : "muted"}>
                          {i < hints.length ? <Markdown>{hints[i]}</Markdown> : "Not opened yet"}
                        </div>
                      </div>
                    </li>
                  ))}
                </ol>
                <button type="button" className="btn" onClick={revealHint} disabled={hintBusy || hints.length >= p.hints_total}>
                  {hints.length >= p.hints_total ? "All hints open" : `Open hint ${hints.length + 1}`}
                </button>
              </>
            )}
            {ltab === "subs" && <Submissions slug={p.slug} tick={subsTick} onLoad={setCode} />}
          </div>
        </section>

        <section style={{ flex: "1.4 1 540px", minWidth: 0, height: "100%", minHeight: 480, display: "flex", flexDirection: "column", gap: 8 }}>
          <div className="card" style={{ flex: 1, minHeight: 240, display: "flex", flexDirection: "column", overflow: "hidden" }}>
            <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 16, padding: "8px 16px", borderBottom: "1px solid var(--color-rule)", fontSize: 13 }}>
              <span className="mono ink2" style={{ flex: 1 }}>solution.py</span>
              <span className={saveState === "error" ? "bad" : "muted"} role="status">{saveLabel}</span>
              <button
                type="button"
                className="tlink"
                style={{ background: "none", border: 0, font: "inherit", cursor: "pointer", padding: 0 }}
                onClick={() => {
                  if (window.confirm("Replace your code with the starter code?")) setCode(p.starter_code);
                }}
              >
                Reset
              </button>
            </div>
            <div style={{ flex: 1, minHeight: 0, background: "var(--color-deep)" }}>
              <Editor
                language="python"
                theme="hireready"
                value={code}
                onChange={(v) => setCode(v ?? "")}
                beforeMount={beforeMount}
                onMount={onMount}
                loading={<Loading label="Loading the editor" />}
                options={{
                  fontFamily,
                  fontSize: 14,
                  lineHeight: 24,
                  tabSize: 4,
                  insertSpaces: true,
                  minimap: { enabled: false },
                  scrollBeyondLastLine: false,
                  padding: { top: 16 },
                  automaticLayout: true,
                  renderLineHighlight: "line",
                  ariaLabel: "Code editor, Python",
                }}
              />
            </div>
          </div>

          <div className="card" style={{ height: 300, flex: "none", display: "flex", flexDirection: "column", overflow: "hidden" }}>
            <Tabs label="Console" value={btab} onChange={setBtab} items={[["cases", "Test cases"], ["custom", "Custom input"], ["result", "Result"]]} />
            <div role="tabpanel" ref={resultRef} tabIndex={-1} style={{ flex: 1, overflowY: "auto", padding: 16 }}>
              {btab === "cases" && (
                <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
                  {p.examples.map((ex, i) => (
                    <div key={i} style={{ flex: "1 1 160px", minWidth: 0 }}>
                      <div className="muted" style={{ fontSize: 13, marginBottom: 4 }}>Case {i + 1}</div>
                      <pre className="code"><code>{inputText(p.spec, ex.input)}</code></pre>
                    </div>
                  ))}
                </div>
              )}
              {btab === "custom" && (
                <>
                  <label htmlFor="custom" className="ink2" style={{ fontSize: 13 }}>
                    Custom input, one per line, up to 5. Expected answers come from the reference solution
                  </label>
                  <textarea
                    id="custom"
                    className="input mono"
                    value={custom}
                    onChange={(e) => setCustom(e.target.value)}
                    placeholder={!isDesign(p.spec) && p.spec.params?.length === 1 ? show(p.examples[0]?.input[p.spec.params[0].name]) : show(p.examples[0]?.input)}
                    aria-invalid={!!customErr}
                    aria-describedby={customErr ? "custom-err" : undefined}
                    spellCheck={false}
                    style={{ display: "block", width: "100%", marginTop: 8, fontSize: 13 }}
                  />
                  {customErr && <p id="custom-err" className="bad" style={{ fontSize: 13, marginTop: 6 }}>{customErr}</p>}
                </>
              )}
              {btab === "result" && <ResultView busy={busy} result={result} solved={solved} topic={p.topic} spec={p.spec} />}
            </div>
          </div>
        </section>
      </div>
    </Shell>
  );
}

function Tabs<T extends string>({ label, value, onChange, items }: { label: string; value: T; onChange: (v: T) => void; items: [T, string][] }) {
  const refs = useRef<(HTMLButtonElement | null)[]>([]);
  return (
    <div role="tablist" aria-label={label} style={{ display: "flex", gap: 4, padding: "0 8px", borderBottom: "1px solid var(--color-rule)", flex: "none" }}>
      {items.map(([id, text], i) => (
        <button
          key={id}
          ref={(el) => {
            refs.current[i] = el;
          }}
          type="button"
          role="tab"
          className="tab"
          aria-selected={id === value}
          tabIndex={id === value ? 0 : -1}
          onClick={() => onChange(id)}
          onKeyDown={(e) => {
            if (e.key !== "ArrowRight" && e.key !== "ArrowLeft") return;
            const n = (i + (e.key === "ArrowRight" ? 1 : items.length - 1)) % items.length;
            onChange(items[n][0]);
            refs.current[n]?.focus();
          }}
        >
          {text}
        </button>
      ))}
    </div>
  );
}

function ResultView({ busy, result, solved, topic, spec }: { busy: null | "run" | "submit"; result: Result | null; solved: boolean; topic: { slug: string; name: string }; spec: Spec }) {
  if (busy) return <Loading label={busy === "run" ? "Running the sample cases" : "Judging every test"} />;
  if (!result) return <p className="muted">Run tests the sample cases. Submit judges every hidden test</p>;
  if (result.kind === "error") return <p className="bad" role="alert">{result.message}</p>;

  const v = result.verdict;
  const allPassed = v.status === "accepted";
  const title = allPassed
    ? result.kind === "submit" ? "Accepted, every hidden test passed" : "Sample cases passed"
    : verdictLabel[v.status] ?? v.status;
  const unit = result.kind === "submit" ? "tests" : "cases";
  const failed = v.cases.filter((c) => c.status !== "passed");

  return (
    <div role="status">
      <div className={allPassed ? "ok" : "bad"} style={{ fontSize: 20, fontWeight: 500 }}>{title}</div>
      {v.status === "compile_error" || v.status === "internal_error" ? (
        <pre className="code" style={{ marginTop: 12 }}><code>{v.error}</code></pre>
      ) : (
        <>
          <div className="muted num" style={{ fontSize: 14, margin: "4px 0 16px" }}>
            {v.passed} of {v.total} {unit}{allPassed ? ` in ${v.runtime_ms} ms` : ""}, Python 3.12
          </div>
          {v.groups && (
            <div style={{ display: "flex", flexWrap: "wrap", gap: "8px 20px", fontSize: 14 }}>
              {v.groups.map((g) => (
                <span key={g.name} style={{ display: "flex", alignItems: "center", gap: 8 }}>
                  <span className={g.passed === g.total ? "bub on" : "bub miss"} />
                  {cap(g.name)}, {g.passed} of {g.total}
                </span>
              ))}
            </div>
          )}
          {failed.map((c) => (
            <div key={c.index} style={{ marginTop: 16 }}>
              <div className="ink2" style={{ fontSize: 13, marginBottom: 4 }}>
                {c.custom ? "Custom case" : c.hidden ? `Hidden test ${c.index}` : `Case ${c.index}`}, {verdictLabel[c.status] ?? (c.status === "failed" ? "wrong answer" : c.status)}
              </div>
              {c.hidden ? (
                <p className="muted" style={{ fontSize: 14 }}>{c.error ?? "Hidden tests do not show their input."}</p>
              ) : (
                <pre className="code"><code>
                  {`${isDesign(spec) ? "Calls:   " : "Input:   "} ${inputText(spec, c.input)}\n`}
                  {c.expected !== undefined && `Expected: ${show(c.expected)}\n`}
                  {c.output !== undefined && `Output:   ${show(c.output)}\n`}
                  {c.error && `Error:    ${c.error}\n`}
                  {c.stdout && `Printed:  ${c.stdout}`}
                  {isDesign(spec) && c.status === "failed" && `\n${firstDiff(c.input, c.expected, c.output) ?? ""}`}
                </code></pre>
              )}
            </div>
          ))}
          {result.kind === "submit" && allPassed && solved && (
            <p style={{ marginTop: 16, fontSize: 14 }}>
              {result.newlySolved ? "Solved. " : "Solved again. "}
              <Link href={`/dsa?topic=${topic.slug}`} className="tlink" style={{ textDecoration: "underline" }}>Back to {topic.name.toLowerCase()}</Link>
            </p>
          )}
        </>
      )}
    </div>
  );
}

function Submissions({ slug, tick, onLoad }: { slug: string; tick: number; onLoad: (code: string) => void }) {
  const { data, error, reload } = useApi<{ submissions: Sub[] }>(`/problems/${slug}/submissions?t=${tick}`);
  const [loading, setLoading] = useState<string | null>(null);
  if (error) return <LoadError message={error.message} onRetry={reload} />;
  if (!data) return <Loading label="Loading submissions" />;
  if (data.submissions.length === 0) return <p className="ink2">No submissions yet. Submit judges your code against every hidden test.</p>;
  const load = async (id: string) => {
    setLoading(id);
    try {
      const s = await api<{ code: string }>(`/submissions/${id}`);
      if (window.confirm("Replace the editor with this submission's code?")) onLoad(s.code);
    } finally {
      setLoading(null);
    }
  };
  return (
    <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 14 }}>
      <thead>
        <tr className="muted" style={{ textAlign: "left" }}>
          <th style={{ fontWeight: 400, padding: 8 }}>Result</th>
          <th style={{ fontWeight: 400, padding: 8 }}>Tests</th>
          <th style={{ fontWeight: 400, padding: 8 }}>When</th>
          <th style={{ fontWeight: 400, padding: 8, textAlign: "right" }}><span className="sr-only">Code</span></th>
        </tr>
      </thead>
      <tbody>
        {data.submissions.map((s) => (
          <tr key={s.id} style={{ borderTop: "1px solid var(--color-rule)" }}>
            <td className={s.status === "accepted" ? "ok" : "bad"} style={{ padding: "10px 8px" }}>{verdictLabel[s.status] ?? s.status}</td>
            <td className="ink2 num" style={{ padding: "10px 8px" }}>{s.passed} of {s.total}{s.status === "accepted" ? `, ${s.runtime_ms} ms` : ""}</td>
            <td className="muted num" style={{ padding: "10px 8px" }}>{ago(s.created_at)}</td>
            <td style={{ padding: "10px 8px", textAlign: "right" }}>
              <button type="button" className="tlink" style={{ background: "none", border: 0, font: "inherit", cursor: "pointer", padding: 0 }} onClick={() => void load(s.id)} disabled={loading === s.id}>
                Load code
              </button>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
