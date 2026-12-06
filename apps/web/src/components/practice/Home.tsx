"use client";

import Link from "next/link";
import { useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { MODULES, type ModuleKey, type Overview, marks, pct } from "@/lib/aptitude";
import { ago } from "@/lib/format";
import { useApi } from "@/lib/useApi";

export function Home({ mod }: { mod: ModuleKey }) {
  const m = MODULES[mod];
  const { data, error, reload } = useApi<Overview>(m.base);
  const [pick, setPick] = useState<string | null>(null);
  if (error) return <LoadError message={error.message} onRetry={reload} />;
  if (!data) return <Loading label={`Loading ${m.label}`} />;

  const live = data.subjects.filter((s) => s.is_live);
  const soon = data.subjects.filter((s) => !s.is_live);
  const current = live.find((s) => s.slug === pick) ?? live[0];
  const topics = data.topics.filter((t) => t.subject === current?.slug);

  return (
    <div style={{ maxWidth: 1100, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "16px 24px" }}>
        <div style={{ flex: "1 1 280px" }}>
          <h1 style={{ fontSize: 28 }}>{m.label}</h1>
          <p className="muted">{m.tagline}</p>
        </div>
        <Link href={`${m.base}/exams`} className="btn btn-primary">Take a mock exam</Link>
      </div>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
        {live.map((s) => (
          <button key={s.slug} type="button" className={s.slug === current?.slug ? "tag on" : "tag"} aria-pressed={s.slug === current?.slug} onClick={() => setPick(s.slug)}>{s.name}</button>
        ))}
        {soon.map((s) => <span key={s.slug} className="tag" style={{ opacity: 0.7 }}>{s.name}, coming soon</span>)}
      </div>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 16 }}>
        <section className="card" style={{ flex: "2 1 560px", minWidth: 0, padding: 24 }}>
          <h2 style={{ fontSize: 17, marginBottom: 4 }}>{current?.name} topics</h2>
          <p className="muted" style={{ fontSize: 14, marginBottom: 16 }}>{m.topicsHint}</p>
          {topics.length === 0 ? (
            <p className="ink2">No questions yet. Import content with the seed-aptitude command.</p>
          ) : (
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(240px, 1fr))", gap: 12 }}>
              {topics.map((t) => {
                const started = t.answered > 0;
                const empty = t.question_count === 0;
                const card = (
                  <>
                    <div style={{ display: "flex", justifyContent: "space-between", gap: 8 }}>
                      <span style={{ fontWeight: 500 }}>{t.name}</span>
                      <span className="num ink2">{started ? `${pct(t.correct, t.answered)}%` : empty ? "" : "new"}</span>
                    </div>
                    <div className="bar" style={{ margin: "10px 0 6px" }}><div style={{ width: `${started ? pct(t.correct, t.answered) : 0}%` }} /></div>
                    <div className="muted num" style={{ fontSize: 13 }}>
                      {empty ? "No questions yet" : started ? `${t.answered} answered, ${t.question_count.toLocaleString()} questions` : `Not started, ${t.question_count.toLocaleString()} questions`}
                    </div>
                  </>
                );
                const box = { display: "block", padding: 16, border: "1px solid var(--color-rule)", background: "var(--color-paper)" } as const;
                return empty ? (
                  <div key={t.slug} className="row" style={{ ...box, opacity: 0.6 }}>{card}</div>
                ) : (
                  <Link key={t.slug} href={`${m.base}/practice/${t.slug}`} className="row" style={box}>{card}</Link>
                );
              })}
            </div>
          )}
        </section>

        <section className="card" style={{ flex: "1 1 300px", padding: 24 }}>
          <h2 style={{ fontSize: 17 }}>Fix next</h2>
          <p className="muted" style={{ fontSize: 14, marginBottom: 12 }}>Topics under 60% after 5 or more answers</p>
          {data.weak.length === 0 ? (
            <p className="ink2" style={{ fontSize: 14 }}>Nothing yet. Answer at least 5 questions in a topic and the weak ones show here.</p>
          ) : (
            data.weak.map((w) => (
              <Link key={w.slug} href={`${m.base}/practice/${w.slug}`} className="row" style={{ display: "block", padding: "12px 8px" }}>
                <div style={{ display: "flex", justifyContent: "space-between", gap: 8 }}>
                  <span style={{ fontWeight: 500 }}>{w.name}</span>
                  <span className="num bad">{pct(w.correct, w.answered)}%</span>
                </div>
                <div className="muted" style={{ fontSize: 13 }}>{w.correct} of {w.answered} correct</div>
              </Link>
            ))
          )}
          <div style={{ borderTop: "1px solid var(--color-rule)", marginTop: 12, paddingTop: 16 }}>
            <div className="ink2" style={{ fontSize: 14 }}>{m.label} score</div>
            <div className="num" style={{ fontSize: 32, fontWeight: 500 }}>
              {data.score.percent ?? "none"}
              {data.score.percent != null && <span className="muted" style={{ fontSize: 16 }}> / 100</span>}
            </div>
            <p className="muted" style={{ fontSize: 13 }}>
              {data.score.answered > 0 ? `Accuracy over your last ${Math.min(100, data.score.answered)} answers` : "Appears after your first answer"}
            </p>
          </div>
        </section>
      </div>

      <section className="card" style={{ padding: 24 }}>
        <h2 style={{ fontSize: 17, marginBottom: 12 }}>Recent exams</h2>
        {data.recent_exams.length === 0 ? (
          <p className="ink2" style={{ fontSize: 14 }}>No exams yet. Your results and review appear here.</p>
        ) : (
          data.recent_exams.map((e) => (
            <Link key={e.id} href={`${m.base}/exam/${e.id}/result`} className="row" style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "8px 16px", padding: "12px 8px" }}>
              <div style={{ flex: "1 1 220px" }}>
                <div style={{ fontWeight: 500 }}>{e.title}</div>
                <div className="muted" style={{ fontSize: 13 }}>{ago(e.started_at)} ago{e.status === "expired" ? ", time ran out" : ""}</div>
              </div>
              <span className="num">{marks(e.score)} marks</span>
              <span className="ink2 num" style={{ minWidth: 110, textAlign: "right" }}>{e.correct} correct</span>
            </Link>
          ))
        )}
      </section>
      <p className="muted" style={{ fontSize: 13 }}>
        {m.credit}{" "}
        <Link href={`${m.base}/sources`} style={{ textDecoration: "underline" }}>Question sources</Link>
      </p>
    </div>
  );
}
