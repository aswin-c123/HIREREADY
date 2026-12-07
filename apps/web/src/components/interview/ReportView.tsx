"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { GRADING_LABEL, type Report, type TopicReport } from "@/lib/interview";

const FIT: Record<string, string> = { strong: "Strong", partial: "Partly there", weak: "Weak", not_asked: "Not asked", not_shown: "Not asked" }; // not_shown: reports saved before 2026-12-07
const fix = (n: number | null | undefined) => (n === null || n === undefined ? "n/a" : n.toFixed(1));

export function ReportView({ id }: { id: string }) {
  const [r, setR] = useState<Report | null>(null);
  const [error, setError] = useState<ApiError | null>(null);
  const [n, setN] = useState(0);

  useEffect(() => {
    let live = true;
    api<Report>(`/interviews/${id}/report`)
      .then((d) => live && (setR(d), setError(null)))
      .catch((e) => live && setError(e instanceof ApiError ? e : new ApiError(0, "network", "Could not reach the server")));
    return () => { live = false; };
  }, [id, n]);

  const waiting = r !== null && (r.status === "finishing" || r.report === null || r.pending > 0);
  useEffect(() => {
    if (!waiting) return;
    const t = setTimeout(() => setN((x) => x + 1), 2500);
    return () => clearTimeout(t);
  }, [waiting, n]);

  if (error) return <LoadError message={error.message} onRetry={() => setN((x) => x + 1)} />;
  if (!r) return <Loading label="Loading your report" />;
  const rep = r.report;

  return (
    <div style={{ maxWidth: 960, margin: "0 auto", display: "flex", flexDirection: "column", gap: 20 }}>
      <div style={{ display: "flex", flexWrap: "wrap", gap: "12px 24px", alignItems: "center" }}>
        <div style={{ flex: "1 1 320px" }}>
          <h1 style={{ fontSize: 28 }}>{r.role || "Interview"} report</h1>
          {rep && <p className="muted">{rep.questions_asked} {rep.questions_asked === 1 ? "question" : "questions"}, {Math.max(1, Math.round(rep.minutes))} {Math.round(rep.minutes) <= 1 ? "minute" : "minutes"}{rep.planned_minutes ? ` of about ${Math.round(rep.planned_minutes)} planned` : ""}.</p>}
        </div>
        <Link href="/interview" className="tlink">All interviews</Link>
        <Link href="/interview/new" className="btn">Another interview</Link>
      </div>

      {waiting && <p className="card" role="status" style={{ padding: 16, display: "flex", gap: 8, alignItems: "center" }}><span className="spinner" aria-hidden="true" /> Grading your answers. {r.pending > 0 ? `${r.pending} left.` : ""} This page updates by itself.</p>}

      {rep && (
        <section className="card" style={{ padding: 24, display: "flex", flexWrap: "wrap", gap: "16px 40px" }} aria-label="Scores">
          <Stat label="Overall" value={fix(rep.overall)} big />
          <Stat label="Accuracy" value={fix(rep.accuracy)} />
          <Stat label="Communication" value={fix(rep.communication)} />
          <Stat label="Pace" value={rep.pace_wpm ? `${rep.pace_wpm} wpm` : "n/a"} />
          <Stat label="Filler words" value={String(rep.fillers)} />
          {rep.questions_ungraded > 0 && <p className="muted" style={{ flexBasis: "100%", fontSize: 14 }}>{rep.questions_ungraded} answer{rep.questions_ungraded > 1 ? "s were" : " was"} not graded, so the scores leave {rep.questions_ungraded > 1 ? "them" : "it"} out.</p>}
        </section>
      )}

      {rep && rep.by_topic.length > 0 && (
        <section className="card" style={{ padding: 24 }} aria-label="Score by topic">
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>By topic</h2>
          <div style={{ display: "flex", flexDirection: "column", gap: 12 }}>
            {rep.by_topic.map((t) => (
              <div key={t.name}>
                <div style={{ display: "flex", justifyContent: "space-between", gap: 12 }}><span style={{ overflowWrap: "anywhere" }}>{t.name}</span><span className="num mono">{t.score.toFixed(1)}</span></div>
                <div className="bar" role="img" aria-label={`${t.score} out of 10`}><div style={{ width: `${t.score * 10}%` }} /></div>
              </div>
            ))}
          </div>
        </section>
      )}

      {rep && rep.fit.length > 0 && (
        <section className="card" style={{ padding: 24 }} aria-label="Fit for the job">
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>Fit for the job</h2>
          <ul style={{ margin: 0, padding: 0, listStyle: "none", display: "flex", flexDirection: "column", gap: 10 }}>
            {rep.fit.map((f) => (
              <li key={f.name} style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", gap: "4px 16px" }}>
                <span><strong style={{ fontWeight: 500 }}>{f.name}</strong> <span className="muted" style={{ fontSize: 14 }}>{f.note}</span></span>
                <span className={f.state === "strong" ? "ok" : f.state === "weak" ? "bad" : "ink2"}>{FIT[f.state] ?? f.state}</span>
              </li>
            ))}
          </ul>
        </section>
      )}

      {rep && rep.next_steps.length > 0 && (
        <section className="card" style={{ padding: 24 }} aria-label="Next steps">
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>What to do next</h2>
          <ul style={{ margin: 0, paddingLeft: 20, display: "flex", flexDirection: "column", gap: 8 }}>
            {rep.next_steps.map((s) => <li key={s.text}>{s.text} {s.href && <Link href={s.href} className="tlink" style={{ textDecoration: "underline" }}>{s.label}</Link>}</li>)}
          </ul>
        </section>
      )}

      <section aria-label="Every question" style={{ display: "flex", flexDirection: "column", gap: 12 }}>
        <h2 style={{ fontSize: 17 }}>Question by question</h2>
        {r.topics.map((t) => <TopicCard key={t.id} t={t} />)}
      </section>
    </div>
  );
}

function Stat({ label, value, big }: { label: string; value: string; big?: boolean }) {
  return <div><div className="muted" style={{ fontSize: 14 }}>{label}</div><div className="num mono" style={{ fontSize: big ? 40 : 24, lineHeight: 1.1 }}>{value}</div></div>;
}

function TopicCard({ t }: { t: TopicReport }) {
  const e = t.eval;
  return (
    <details className="card" style={{ padding: 16 }}>
      <summary style={{ cursor: "pointer", display: "flex", flexWrap: "wrap", gap: "4px 12px", alignItems: "center" }}>
        <span style={{ flex: "1 1 240px", fontWeight: 500, overflowWrap: "anywhere" }}>{t.title}</span>
        <span className="tag">{GRADING_LABEL[t.grading] ?? t.grading}</span>
        <span className="num mono" style={{ minWidth: 64, textAlign: "right" }}>{t.status === "graded" && e?.score != null ? `${e.score.toFixed(1)} / 10` : t.status === "queued" ? "Grading" : t.status === "failed" ? "Not graded" : "Skipped"}</span>
      </summary>
      <div style={{ display: "flex", flexDirection: "column", gap: 12, marginTop: 16 }}>
        {t.qa.map((q, i) => (
          <div key={i}>
            <p className="muted" style={{ fontSize: 14 }}>{q.kind === "follow_up" ? "Follow-up" : q.kind === "clarify" ? "Clarifying" : "Question"}</p>
            <p>{q.question}</p>
            <p className="muted" style={{ fontSize: 14, marginTop: 8 }}>Your answer</p>
            <p className="ink2" style={{ overflowWrap: "anywhere" }}>{q.answer || "No answer."}</p>
          </div>
        ))}
        {t.status === "failed" && <p className="ink2">The grader could not finish this answer, so it is left out of your scores.</p>}
        {e && t.status === "graded" && (
          <>
            {e.flags?.includes("injection_attempt") && <p className="bad">Part of this answer looked like instructions to the grader. Those words were ignored.</p>}
            {e.feedback && <p>{e.feedback}</p>}
            {e.points.length > 0 && (
              <ul style={{ margin: 0, padding: 0, listStyle: "none", display: "flex", flexDirection: "column", gap: 6 }}>
                {e.points.map((p) => <li key={p.point} style={{ display: "flex", gap: 10 }}><span className={`bub bub-lg ${p.covered === "yes" ? "on" : p.covered === "no" ? "miss" : ""}`} aria-hidden="true" /><span><span className="sr" style={{ position: "absolute", left: -9999 }}>{p.covered}: </span>{p.point}</span></li>)}
              </ul>
            )}
            {e.better && <div><p className="muted" style={{ fontSize: 14 }}>{t.grading === "reference" ? "Reference answer" : "How to answer it well"}</p><p>{e.better}</p></div>}
            <p className="muted" style={{ fontSize: 14 }}>Accuracy {fix(e.accuracy)}, communication {fix(e.communication)}.</p>
          </>
        )}
      </div>
    </details>
  );
}
