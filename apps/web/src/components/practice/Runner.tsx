"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { MODULES, type ModuleKey, type Option, clock, nowMs } from "@/lib/aptitude";

type Q = { id: string; stem: string; options: Option[] };
type Ans = { chosen: number | null; flagged: boolean };
type Exam =
  | { id: string; finished: true }
  | { id: string; finished?: false; title: string; questions: Q[]; answers: Record<string, Ans>; duration_seconds: number; deadline_at: string; server_now: string };

const LETTERS = "ABCDEF";

export function Runner({ mod, id }: { mod: ModuleKey; id: string }) {
  const m = MODULES[mod];
  const router = useRouter();
  const [exam, setExam] = useState<Exam | null>(null);
  const [err, setErr] = useState<ApiError | null>(null);
  const [cur, setCur] = useState(0);
  const [ans, setAns] = useState<Record<string, Ans>>({});
  const [left, setLeft] = useState<number | null>(null);
  const [confirm, setConfirm] = useState(false);
  const [saveErr, setSaveErr] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const offset = useRef(0); // server clock minus this device's clock
  const deadline = useRef(0);
  const enteredAt = useRef(0);
  const ended = useRef(false);

  const toResult = useCallback(() => router.replace(`${m.base}/exam/${id}/result`), [router, id, m.base]);

  useEffect(() => {
    api<Exam>(`${m.base}/exams/${id}`)
      .then((e) => {
        if (e.finished) return toResult();
        offset.current = Date.parse(e.server_now) - nowMs();
        deadline.current = Date.parse(e.deadline_at);
        setAns(e.answers);
        enteredAt.current = nowMs();
        setExam(e);
      })
      .catch((e: unknown) => setErr(e instanceof ApiError ? e : new ApiError(0, "network", "Could not reach the server")));
  }, [id, toResult, m.base]);

  const submit = useCallback(async () => {
    if (ended.current) return;
    ended.current = true;
    setSubmitting(true);
    try {
      await api(`${m.base}/exams/${id}/submit`, { method: "POST" });
      toResult();
    } catch (e) {
      ended.current = false;
      setSubmitting(false);
      setSaveErr(e instanceof ApiError ? e.message : "Could not submit. Try again.");
    }
  }, [id, toResult, m.base]);

  // The server owns the deadline; this clock only displays it and triggers the submit.
  useEffect(() => {
    if (!exam || exam.finished) return;
    const t = setInterval(() => {
      const s = (deadline.current - (nowMs() + offset.current)) / 1000;
      setLeft(Math.max(0, s));
      if (s <= 0) void submit();
    }, 250);
    return () => clearInterval(t);
  }, [exam, submit]);

  if (err) return <div style={{ padding: 32 }}><LoadError message={err.message} onRetry={() => location.reload()} /></div>;
  if (!exam || exam.finished) return <div style={{ padding: 32 }}><Loading label="Loading your exam" /></div>;

  const qs = exam.questions;
  const q = qs[cur];
  const a = ans[q.id] ?? { chosen: null, flagged: false };
  const answered = qs.filter((x) => ans[x.id]?.chosen != null).length;

  async function save(qid: string, next: Ans) {
    const time_ms = nowMs() - enteredAt.current;
    enteredAt.current = nowMs();
    setAns((m) => ({ ...m, [qid]: next }));
    try {
      await api(`${m.base}/exams/${id}/answers/${qid}`, { method: "PUT", body: JSON.stringify({ chosen: next.chosen, flagged: next.flagged, time_ms }) });
      setSaveErr("");
    } catch (e) {
      if (e instanceof ApiError && e.code === "time_up") return void submit();
      setSaveErr("Your last change could not be saved. Check your connection, then change the answer again.");
    }
  }

  function go(i: number) {
    if (i < 0 || i >= qs.length || i === cur) return;
    // leaving a question you touched records the time spent on it
    if (ans[q.id]) void save(q.id, ans[q.id]);
    enteredAt.current = nowMs();
    setCur(i);
  }

  const urgent = left !== null && left <= 60;

  return (
    <div style={{ minHeight: "100vh", display: "flex", flexDirection: "column", background: "var(--color-paper)" }}>
      <header style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "12px 24px", padding: "12px 24px", background: "var(--color-deep)", borderBottom: "1px solid var(--color-rule)" }}>
        <div style={{ flex: "1 1 240px" }}>
          <div style={{ fontWeight: 500 }}>{exam.title}</div>
          <div className="muted num" style={{ fontSize: 13 }}>{answered} of {qs.length} answered</div>
        </div>
        <div className="mono num" role="timer" aria-label={left === null ? "Time left" : `Time left ${clock(left)}`} style={{ fontSize: 28, fontWeight: 500, color: urgent ? "var(--color-error)" : "var(--color-accent)" }}>
          {left === null ? "--:--" : clock(left)}
        </div>
        <button type="button" className="btn btn-primary" disabled={submitting} onClick={() => setConfirm(true)}>Submit exam</button>
      </header>

      {confirm && (
        <div role="alertdialog" aria-label="Submit the exam" className="card" style={{ margin: "16px 24px 0", padding: 20, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 16, borderColor: "var(--color-accent)" }}>
          <p style={{ flex: "1 1 280px" }}>
            Submit now? {qs.length - answered > 0 ? `${qs.length - answered} question${qs.length - answered > 1 ? "s are" : " is"} unanswered and will score 0.` : "Every question is answered."}
          </p>
          <button type="button" className="btn" onClick={() => setConfirm(false)}>Keep working</button>
          <button type="button" className="btn btn-primary" disabled={submitting} onClick={submit}>{submitting ? "Submitting" : "Submit exam"}</button>
        </div>
      )}
      {saveErr && <p role="alert" className="bad" style={{ margin: "12px 24px 0", fontSize: 14 }}>{saveErr}</p>}

      <div style={{ flex: 1, display: "flex", flexWrap: "wrap", gap: 24, padding: 24, maxWidth: 1280, width: "100%", margin: "0 auto" }}>
        <main style={{ flex: "3 1 520px", minWidth: 0, display: "flex", flexDirection: "column", gap: 20 }}>
          <div className="ink2 num" style={{ fontSize: 14 }}>Question {cur + 1} of {qs.length}</div>
          <p style={{ fontSize: 20, lineHeight: 1.55, whiteSpace: "pre-line" }}>{q.stem}</p>
          <div style={{ display: "flex", flexDirection: "column", gap: 10 }} role="group" aria-label="Answer options">
            {q.options.map((o, i) => (
              <button key={o.index} type="button" className={a.chosen === o.index ? "opt sel" : "opt"} aria-pressed={a.chosen === o.index} onClick={() => save(q.id, { ...a, chosen: o.index })}>
                <span className="ob">{LETTERS[i]}</span>
                <span>{o.text}</span>
              </button>
            ))}
          </div>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 12 }}>
            <button type="button" className="btn" disabled={cur === 0} onClick={() => go(cur - 1)}>Previous</button>
            <button type="button" className="btn" disabled={a.chosen === null} onClick={() => save(q.id, { ...a, chosen: null })}>Clear answer</button>
            <button type="button" className="btn" aria-pressed={a.flagged} onClick={() => save(q.id, { ...a, flagged: !a.flagged })}>{a.flagged ? "Remove flag" : "Flag for review"}</button>
            <span style={{ flex: 1 }} />
            <button type="button" className="btn btn-primary" disabled={cur === qs.length - 1} onClick={() => go(cur + 1)}>Save and next</button>
          </div>
          <p className="muted" style={{ fontSize: 13 }}>Answers are saved as you go. The correct answer is never sent to this page until the exam ends.</p>
        </main>

        <aside className="card" style={{ flex: "1 1 300px", alignSelf: "flex-start", padding: 20 }}>
          <h2 style={{ fontSize: 15, marginBottom: 12 }}>Questions</h2>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(40px, 1fr))", gap: "12px 8px", justifyItems: "center" }}>
            {qs.map((x, i) => {
              const s = ans[x.id];
              const cls = ["pal", s?.chosen != null ? "done" : "", s?.flagged ? "flag" : "", i === cur ? "cur" : ""].filter(Boolean).join(" ");
              return (
                <button key={x.id} type="button" className={cls} aria-label={`Question ${i + 1}${s?.chosen != null ? ", answered" : ""}${s?.flagged ? ", flagged" : ""}`} aria-current={i === cur ? "true" : undefined} onClick={() => go(i)}>
                  {i + 1}
                </button>
              );
            })}
          </div>
          <div className="ink2" style={{ fontSize: 13, marginTop: 16, display: "flex", flexDirection: "column", gap: 8 }}>
            {[
              ["Answered", "bub on", undefined],
              ["Not answered", "bub", undefined],
              ["Current", "bub now", undefined],
              ["Flagged for review", "bub", { boxShadow: "0 0 0 2px var(--color-paper-2), 0 0 0 3.5px var(--color-accent)" }],
            ].map(([label, cls, style]) => (
              <span key={label as string} style={{ display: "flex", alignItems: "center", gap: 8 }}>
                <span className={cls as string} style={style as React.CSSProperties | undefined} />
                {label as string}
              </span>
            ))}
          </div>
        </aside>
      </div>
    </div>
  );
}
