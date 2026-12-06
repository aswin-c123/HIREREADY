"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { MODULES, type ModuleKey, type Option, type Overview, type TopicNote, nowMs, pct } from "@/lib/aptitude";

type Question = { id: string; stem: string; difficulty: string; options: Option[]; topic: { slug: string; name: string; note: TopicNote | null } };
type Checked = { correct: boolean; correct_index: number; explanation: string };

const LETTERS = "ABCDEF";
const REASONS: [string, string][] = [
  ["wrong_answer", "The answer is wrong"],
  ["unclear", "The question is unclear"],
  ["typo", "There is a typo"],
  ["other", "Something else"],
];

export function Practice({ mod, topic }: { mod: ModuleKey; topic: string }) {
  const m = MODULES[mod];
  const [q, setQ] = useState<Question | null>(null);
  const [err, setErr] = useState<ApiError | null>(null);
  const [picked, setPicked] = useState<number | null>(null);
  const [checked, setChecked] = useState<Checked | null>(null);
  const [busy, setBusy] = useState(false);
  const [session, setSession] = useState<boolean[]>([]);
  const [stats, setStats] = useState<{ answered: number; correct: number } | null>(null);
  const [reporting, setReporting] = useState(false);
  const [reported, setReported] = useState(false);
  const shownAt = useRef(0);

  const fetchNext = useCallback(async () => {
    try {
      const next = await api<Question>(`${m.base}/topics/${topic}/next`);
      shownAt.current = nowMs();
      setQ(next);
    } catch (e) {
      setErr(e instanceof ApiError ? e : new ApiError(0, "network", "Could not reach the server"));
    }
  }, [topic, m.base]);

  // The Next button and the retry button: clear the last question, then fetch another.
  function load() {
    setErr(null);
    setPicked(null);
    setChecked(null);
    setReporting(false);
    setReported(false);
    void fetchNext();
  }

  useEffect(() => {
    let live = true;
    api<Question>(`${m.base}/topics/${topic}/next`)
      .then((next) => {
        if (!live) return;
        shownAt.current = nowMs();
        setQ(next);
      })
      .catch((e: unknown) => {
        if (live) setErr(e instanceof ApiError ? e : new ApiError(0, "network", "Could not reach the server"));
      });
    api<Overview>(m.base)
      .then((o) => {
        const t = o.topics.find((x) => x.slug === topic);
        if (live && t) setStats({ answered: t.answered, correct: t.correct });
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [topic, m.base]);

  async function check() {
    if (!q || picked === null || busy) return;
    setBusy(true);
    try {
      const r = await api<Checked>(`${m.base}/questions/${q.id}/answer`, {
        method: "POST",
        body: JSON.stringify({ chosen: picked, time_ms: nowMs() - shownAt.current }),
      });
      setChecked(r);
      setSession((s) => [...s, r.correct]);
      setStats((s) => ({ answered: (s?.answered ?? 0) + 1, correct: (s?.correct ?? 0) + (r.correct ? 1 : 0) }));
    } catch (e) {
      setErr(e instanceof ApiError ? e : new ApiError(0, "network", "Could not reach the server"));
    } finally {
      setBusy(false);
    }
  }

  async function report(reason: string) {
    if (!q) return;
    try {
      await api(`${m.base}/questions/${q.id}/report`, { method: "POST", body: JSON.stringify({ reason }) });
      setReported(true);
      setReporting(false);
    } catch {
      /* the thank-you is not worth blocking on: leave the form open to retry */
    }
  }

  const back = <Link href={m.base} className="ink2" style={{ fontSize: 14 }}>{m.label}</Link>;
  if (err && !q) {
    const empty = err.code === "no_questions" || err.code === "not_found";
    return (
      <div style={{ maxWidth: 1100, margin: "0 auto" }}>
        {back}
        {empty ? <p className="ink2" style={{ marginTop: 16 }}>{err.message}.</p> : <LoadError message={err.message} onRetry={load} />}
      </div>
    );
  }
  if (!q) return <Loading label="Loading a question" />;

  const right = session.filter(Boolean).length;
  const last10 = session.slice(-10);

  return (
    <div style={{ maxWidth: 1100, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "12px 24px" }}>
        <div style={{ flex: "1 1 280px" }}>{back}<h1 style={{ fontSize: 28 }}>{q.topic.name}</h1></div>
        <div className="ink2 num" style={{ fontSize: 14 }}>
          This session: <span className="ok">{right} correct</span>, <span className={session.length - right ? "bad" : ""}>{session.length - right} wrong</span>
        </div>
      </div>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 16, alignItems: "flex-start" }}>
        <div style={{ flex: "2 1 560px", minWidth: 0, display: "flex", flexDirection: "column", gap: 16 }}>
        {q.topic.note && (
          <details className="card" style={{ padding: "16px 24px" }}>
            <summary style={{ cursor: "pointer", fontWeight: 500 }}>Background: {q.topic.name}</summary>
            <p className="ink2" style={{ lineHeight: 1.6, marginTop: 12 }}>{q.topic.note.text}</p>
            <p className="muted" style={{ fontSize: 13, marginTop: 8 }}>
              From <a href={q.topic.note.url} target="_blank" rel="noreferrer noopener" style={{ textDecoration: "underline" }}>{q.topic.note.source}</a>, {q.topic.note.license}.
            </p>
          </details>
        )}
        <section className="card" style={{ minWidth: 0, padding: 24, display: "flex", flexDirection: "column", gap: 20 }}>
          <div style={{ display: "flex", gap: 8 }}>
            {m.showDifficulty && <span className="tag">{q.difficulty[0].toUpperCase() + q.difficulty.slice(1)}</span>}
            <span className="tag">Question {session.length + (checked ? 0 : 1)} of this session</span>
          </div>
          <p style={{ fontSize: 18, lineHeight: 1.55, whiteSpace: "pre-line" }}>{q.stem}</p>
          <div style={{ display: "flex", flexDirection: "column", gap: 10 }} role="group" aria-label="Answer options">
            {q.options.map((o, i) => {
              let cls = "opt";
              if (checked) {
                if (o.index === checked.correct_index) cls += " right";
                else if (o.index === picked) cls += " wrong";
              } else if (o.index === picked) cls += " sel";
              return (
                <button key={o.index} type="button" className={cls} disabled={!!checked} aria-pressed={o.index === picked} onClick={() => setPicked(o.index)}>
                  <span className="ob">{LETTERS[i]}</span>
                  <span style={{ flex: 1 }}>{o.text}</span>
                  {checked && o.index === checked.correct_index && <span className="ok" style={{ fontSize: 13 }}>Correct</span>}
                </button>
              );
            })}
          </div>
          {checked && (
            <div role="status" style={{ borderTop: "1px solid var(--color-rule)", paddingTop: 16 }}>
              <h2 style={{ fontSize: 15, marginBottom: 8 }}>
                {checked.correct ? <span className="ok">Correct</span> : <span className="bad">Not quite. The right answer is {LETTERS[q.options.findIndex((o) => o.index === checked.correct_index)]}.</span>}
              </h2>
              {checked.explanation ? (
                <p className="ink2" style={{ lineHeight: 1.6, whiteSpace: "pre-line" }}>{checked.explanation}</p>
              ) : (
                <p className="muted">No worked solution is available for this question.</p>
              )}
            </div>
          )}
          {err && <p role="alert" className="bad" style={{ fontSize: 14 }}>{err.message}</p>}
          <div style={{ display: "flex", flexWrap: "wrap", gap: 12, alignItems: "center" }}>
            {checked ? (
              <button type="button" className="btn btn-primary" onClick={load}>Next question</button>
            ) : (
              <button type="button" className="btn btn-primary" onClick={check} disabled={picked === null || busy}>{busy ? "Checking" : "Check answer"}</button>
            )}
            <span style={{ flex: 1 }} />
            {reported ? (
              <span className="muted" style={{ fontSize: 14 }}>Thanks, we will look at it</span>
            ) : (
              <button type="button" className="btn" style={{ background: "transparent" }} aria-expanded={reporting} onClick={() => setReporting((v) => !v)}>Report a problem with this question</button>
            )}
          </div>
          {reporting && (
            <div role="group" aria-label="Report reason" style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
              {REASONS.map(([k, label]) => <button key={k} type="button" className="btn" onClick={() => report(k)}>{label}</button>)}
            </div>
          )}
        </section>
        </div>

        <aside className="card" style={{ flex: "1 1 280px", padding: 24 }}>
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>Your topic stats</h2>
          {stats && stats.answered > 0 ? (
            <>
              <div className="num" style={{ fontSize: 32, fontWeight: 500 }}>{pct(stats.correct, stats.answered)}%</div>
              <p className="muted" style={{ fontSize: 13, marginBottom: 16 }}>{stats.correct} of {stats.answered} correct</p>
            </>
          ) : (
            <p className="muted" style={{ fontSize: 14, marginBottom: 16 }}>Your accuracy appears after your first answer.</p>
          )}
          {last10.length > 0 && (
            <>
              <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }} role="img" aria-label={`Last ${last10.length} answers this session: ${last10.filter(Boolean).length} correct`}>
                {last10.map((ok, i) => <span key={i} className={ok ? "bub bub-lg on" : "bub bub-lg"} />)}
              </div>
              <p className="muted" style={{ fontSize: 13, marginTop: 8 }}>Last answers this session, newest on the right. Filled is correct.</p>
            </>
          )}
          <p className="ink2" style={{ fontSize: 14, marginTop: 16 }}>Questions you have not seen come first, then the ones you answered longest ago.</p>
        </aside>
      </div>
    </div>
  );
}
