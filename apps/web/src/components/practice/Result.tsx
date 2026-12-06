"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { MODULES, type ModuleKey, type Option, marks, pct } from "@/lib/aptitude";
import { ago } from "@/lib/format";
import { useApi } from "@/lib/useApi";

type Review = {
  id: string;
  n: number;
  stem: string;
  options: Option[];
  chosen: number | null;
  correct_index: number;
  verdict: "correct" | "wrong" | "skipped";
  explanation: string;
  time_ms: number;
  flagged: boolean;
};
type ResultData = {
  id: string;
  title: string;
  status: string;
  started_at: string;
  duration_seconds: number;
  used_seconds: number;
  score: number;
  max_score: number;
  correct: number;
  wrong: number;
  skipped: number;
  accuracy: number | null;
  avg_seconds: number | null;
  is_template: boolean;
  percentile: number | null;
  attempts: number;
  percentile_min_attempts: number;
  topics: { name: string; total: number; correct: number }[];
  questions: Review[];
};

const LETTERS = "ABCDEF";
const ordinal = (n: number) => {
  const v = n % 100;
  const s = ["th", "st", "nd", "rd"];
  return n + (s[(v - 20) % 10] ?? s[v] ?? s[0]);
};

export function Result({ mod, id }: { mod: ModuleKey; id: string }) {
  const m = MODULES[mod];
  const router = useRouter();
  const { data, error, reload } = useApi<ResultData>(`${m.base}/exams/${id}/result`);
  const [show, setShow] = useState<"missed" | "all">("missed");
  const [reported, setReported] = useState<Set<string>>(new Set());

  // The exam is still running: go back to it.
  useEffect(() => {
    if (error?.code === "exam_running") router.replace(`${m.base}/exam/${id}`);
  }, [error, id, router, m.base]);

  if (error && error.code !== "exam_running") return <LoadError message={error.message} onRetry={reload} />;
  if (!data) return <Loading label="Loading your result" />;

  const rows = data.questions.filter((q) => show === "all" || q.verdict !== "correct");
  const cards = [
    { label: "Score", value: `${marks(data.score)} / ${marks(data.max_score)}`, sub: `${data.correct} correct, ${data.wrong} wrong, ${data.skipped} skipped` },
    { label: "Accuracy", value: data.accuracy === null ? "none" : `${data.accuracy}%`, sub: "Of the questions you answered" },
    data.is_template
      ? data.percentile !== null
        ? { label: "Percentile", value: ordinal(data.percentile), sub: `Among ${data.attempts} attempts of this exam` }
        : { label: "Percentile", value: "not yet", sub: `Shown once ${data.percentile_min_attempts} people have taken this exam` }
      : { label: "Percentile", value: "none", sub: "Custom exams are not ranked" },
    { label: "Average time", value: data.avg_seconds === null ? "none" : `${data.avg_seconds} s`, sub: "Per question you spent time on" },
  ];

  async function report(qid: string) {
    try {
      await api(`${m.base}/questions/${qid}/report`, { method: "POST", body: JSON.stringify({ reason: "wrong_answer" }) });
      setReported((s) => new Set(s).add(qid));
    } catch (e) {
      if (!(e instanceof ApiError)) throw e;
    }
  }

  return (
    <div style={{ maxWidth: 1100, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div>
        <Link href={`${m.base}/exams`} className="ink2" style={{ fontSize: 14 }}>Mock exams</Link>
        <h1 style={{ fontSize: 28 }}>{data.title}</h1>
        <p className="muted">
          {data.status === "expired" ? "Time ran out, answers saved so far were marked" : "Submitted"} {ago(data.started_at) === "now" ? "just now" : `${ago(data.started_at)} ago`}, {Math.max(1, Math.round(data.used_seconds / 60))} of {Math.round(data.duration_seconds / 60)} minutes used
        </p>
      </div>

      <section className="card" style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))" }}>
        {cards.map((s) => (
          <div key={s.label} style={{ padding: 20, borderRight: "1px solid var(--color-rule)" }}>
            <div className="ink2" style={{ fontSize: 14 }}>{s.label}</div>
            <div className="num" style={{ fontSize: 28, fontWeight: 500, margin: "4px 0" }}>{s.value}</div>
            <div className="muted" style={{ fontSize: 13 }}>{s.sub}</div>
          </div>
        ))}
      </section>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 16 }}>
        <section className="card" style={{ flex: "1 1 320px", padding: 24 }}>
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>By topic</h2>
          {data.topics.map((t) => (
            <div key={t.name} style={{ padding: "10px 0" }}>
              <div style={{ display: "flex", justifyContent: "space-between" }}>
                <span>{t.name}</span>
                <span className="num ink2">{t.correct} of {t.total}</span>
              </div>
              <div className="bar" style={{ marginTop: 8 }}><div style={{ width: `${pct(t.correct, t.total)}%` }} /></div>
            </div>
          ))}
        </section>
        <section className="card" style={{ flex: "1.4 1 420px", padding: 24 }}>
          <h2 style={{ fontSize: 17, marginBottom: 4 }}>Answer sheet</h2>
          <p className="muted" style={{ fontSize: 14, marginBottom: 16 }}>Each bubble is a question. Green is right, red is wrong, empty is skipped.</p>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
            {data.questions.map((q) => (
              <a key={q.id} href={`#q${q.n}`} className={q.verdict === "correct" ? "sheet right" : q.verdict === "wrong" ? "sheet wrong" : "sheet"} aria-label={`Question ${q.n}, ${q.verdict}`} onClick={() => setShow("all")}>
                {q.n}
              </a>
            ))}
          </div>
        </section>
      </div>

      <section className="card" style={{ padding: 24 }}>
        <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 12, marginBottom: 12 }}>
          <h2 style={{ fontSize: 17, flex: 1 }}>Review</h2>
          <div role="tablist" aria-label="Which questions">
            <button type="button" role="tab" className="tab" aria-selected={show === "missed"} onClick={() => setShow("missed")}>Wrong and skipped</button>
            <button type="button" role="tab" className="tab" aria-selected={show === "all"} onClick={() => setShow("all")}>All questions</button>
          </div>
        </div>
        {rows.length === 0 && <p className="ok">Nothing to review: every question was right.</p>}
        {rows.map((r) => {
          const text = (idx: number | null) => {
            const i = r.options.findIndex((o) => o.index === idx);
            return i < 0 ? "nothing" : `${LETTERS[i]}. ${r.options[i].text}`;
          };
          return (
            <div key={r.id} id={`q${r.n}`} style={{ padding: "16px 0", borderTop: "1px solid var(--color-rule)", scrollMarginTop: 16 }}>
              <div style={{ display: "flex", flexWrap: "wrap", gap: "8px 16px", alignItems: "baseline" }}>
                <span className="mono muted">Q{r.n}</span>
                <span className={r.verdict === "correct" ? "ok" : r.verdict === "wrong" ? "bad" : "muted"} style={{ fontWeight: 500 }}>
                  {r.verdict === "correct" ? "Correct" : r.verdict === "wrong" ? "Wrong" : "Skipped"}
                </span>
                {r.time_ms >= 1000 && <span className="muted" style={{ fontSize: 13 }}>{Math.round(r.time_ms / 1000)} s</span>}
              </div>
              <p style={{ margin: "8px 0", whiteSpace: "pre-line" }}>{r.stem}</p>
              <p className="ink2" style={{ fontSize: 14 }}>You chose {text(r.chosen)}. Correct answer: {text(r.correct_index)}.</p>
              {r.explanation && <p className="ink2" style={{ fontSize: 14, marginTop: 6, lineHeight: 1.6, whiteSpace: "pre-line" }}>{r.explanation}</p>}
              {reported.has(r.id) ? (
                <p className="muted" style={{ fontSize: 13, marginTop: 8 }}>Reported, thank you</p>
              ) : (
                <button type="button" className="btn" style={{ background: "transparent", minHeight: 36, marginTop: 8 }} onClick={() => report(r.id)}>Report a problem</button>
              )}
            </div>
          );
        })}
      </section>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 12 }}>
        <Link href={`${m.base}/exams`} className="btn btn-primary">Take another exam</Link>
        <Link href={m.base} className="btn">Back to {m.label}</Link>
      </div>
    </div>
  );
}
