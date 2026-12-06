"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { MODULES, type ModuleKey, type Overview, marks, moduleOfExam } from "@/lib/aptitude";
import { ago } from "@/lib/format";
import { useApi } from "@/lib/useApi";

type Template = { slug: string; name: string; description: string; topics: string[]; question_count: number; duration_seconds: number };
type ExamList = {
  templates: Template[];
  active: string | null;
  active_module: string;
  history: { id: string; title: string; status: string; started_at: string; score: number; correct: number; wrong: number; skipped: number }[];
  marks: { correct: number; wrong: number };
};

export function Exams({ mod }: { mod: ModuleKey }) {
  const m = MODULES[mod];
  const router = useRouter();
  const list = useApi<ExamList>(`${m.base}/exams`);
  const ov = useApi<Overview>(m.base);
  const [chosen, setChosen] = useState<string[]>([]);
  const [count, setCount] = useState(15);
  const [minutes, setMinutes] = useState(20);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState("");

  if (list.error) return <LoadError message={list.error.message} onRetry={list.reload} />;
  if (!list.data) return <Loading label="Loading exams" />;
  const d = list.data;
  const topics = (ov.data?.topics ?? []).filter((t) => t.question_count > 0);

  async function start(body: object) {
    setBusy(true);
    setMsg("");
    try {
      const r = await api<{ id: string }>(`${m.base}/exams`, { method: "POST", body: JSON.stringify(body) });
      router.push(`${m.base}/exam/${r.id}`);
    } catch (e) {
      const err = e instanceof ApiError ? e : new ApiError(0, "network", "Could not reach the server");
      setMsg(err.message);
      if (err.code === "exam_active") list.reload();
      setBusy(false);
    }
  }

  function toggle(slug: string) {
    setChosen((c) => (c.includes(slug) ? c.filter((s) => s !== slug) : [...c, slug]));
  }

  return (
    <div style={{ maxWidth: 1100, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div>
        <Link href={m.base} className="ink2" style={{ fontSize: 14 }}>{m.label}</Link>
        <h1 style={{ fontSize: 28 }}>Mock exams</h1>
        <p className="muted">Timed, one question at a time. Questions and option order are shuffled for every attempt.</p>
      </div>

      {d.active && (
        <div className="card" role="status" style={{ padding: 20, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 16, borderColor: "var(--color-accent)" }}>
          <p style={{ flex: "1 1 260px" }}>You have an exam running. Finish or submit it before starting another.</p>
          <Link href={`${moduleOfExam(d.active_module).base}/exam/${d.active}`} className="btn btn-primary">Continue exam</Link>
        </div>
      )}
      {msg && <p role="alert" className="bad" style={{ fontSize: 14 }}>{msg}</p>}

      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))", gap: 16 }}>
        {d.templates.map((t) => (
          <section key={t.slug} className="card" style={{ padding: 24, display: "flex", flexDirection: "column", gap: 12 }}>
            <h2 style={{ fontSize: 17 }}>{t.name}</h2>
            <p className="ink2" style={{ fontSize: 14, flex: 1 }}>{t.description}</p>
            <div className="num ink2" style={{ fontSize: 14 }}>{t.question_count} questions, {t.duration_seconds / 60} minutes</div>
            <button type="button" className="btn btn-primary" disabled={busy || !!d.active} onClick={() => start({ template: t.slug })}>Start exam</button>
          </section>
        ))}
      </div>

      <section className="card" style={{ padding: 24 }}>
        <h2 style={{ fontSize: 17, marginBottom: 4 }}>Build your own</h2>
        <p className="muted" style={{ fontSize: 14, marginBottom: 16 }}>Choose topics, question count and time. Custom exams have no percentile.</p>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 8, marginBottom: 16 }} role="group" aria-label="Topics">
          {topics.map((t) => (
            <button key={t.slug} type="button" className={chosen.includes(t.slug) ? "tag on" : "tag"} aria-pressed={chosen.includes(t.slug)} onClick={() => toggle(t.slug)}>{t.name}</button>
          ))}
        </div>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 16, alignItems: "flex-end" }}>
          <div className="field">
            <label htmlFor="count">Questions (5 to 50)</label>
            <input id="count" className="input num" type="number" min={5} max={50} value={count} onChange={(e) => setCount(Number(e.target.value))} style={{ width: 140 }} />
          </div>
          <div className="field">
            <label htmlFor="minutes">Minutes (5 to 120)</label>
            <input id="minutes" className="input num" type="number" min={5} max={120} value={minutes} onChange={(e) => setMinutes(Number(e.target.value))} style={{ width: 140 }} />
          </div>
          <span className="ink2" style={{ flex: 1, fontSize: 14, minWidth: 160 }}>{chosen.length === 0 ? "All topics" : `${chosen.length} topic${chosen.length > 1 ? "s" : ""}`}</span>
          <button type="button" className="btn" disabled={busy || !!d.active} onClick={() => start({ custom: { topics: chosen, count, minutes } })}>Start custom exam</button>
        </div>
      </section>

      <p className="muted" style={{ fontSize: 14 }}>
        Marking: +{marks(d.marks.correct)} for a correct answer, minus {marks(d.marks.wrong)} for a wrong one, 0 for skipped. You can run one exam at a time. The timer is kept by the server, so closing the tab does not pause it.
      </p>

      <section className="card" style={{ padding: 24 }}>
        <h2 style={{ fontSize: 17, marginBottom: 12 }}>History</h2>
        {d.history.length === 0 ? (
          <p className="ink2" style={{ fontSize: 14 }}>No exams yet.</p>
        ) : (
          <div style={{ overflowX: "auto" }}>
            <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 14 }}>
              <thead>
                <tr className="muted" style={{ textAlign: "left" }}>
                  <th style={{ fontWeight: 400, padding: 8 }}>Exam</th>
                  <th style={{ fontWeight: 400, padding: 8 }}>Score</th>
                  <th style={{ fontWeight: 400, padding: 8 }}>Correct, wrong, skipped</th>
                  <th style={{ fontWeight: 400, padding: 8, textAlign: "right" }}>When</th>
                </tr>
              </thead>
              <tbody>
                {d.history.map((h) => (
                  <tr key={h.id} style={{ borderTop: "1px solid var(--color-rule)" }}>
                    <td style={{ padding: "10px 8px" }}>
                      {h.status === "in_progress" ? (
                        <Link href={`${m.base}/exam/${h.id}`} style={{ textDecoration: "underline" }}>{h.title} (running)</Link>
                      ) : (
                        <Link href={`${m.base}/exam/${h.id}/result`} style={{ textDecoration: "underline" }}>{h.title}</Link>
                      )}
                    </td>
                    <td className="num" style={{ padding: "10px 8px" }}>{h.status === "in_progress" ? "" : marks(h.score)}</td>
                    <td className="num ink2" style={{ padding: "10px 8px" }}>{h.status === "in_progress" ? "" : `${h.correct}, ${h.wrong}, ${h.skipped}`}</td>
                    <td className="muted num" style={{ padding: "10px 8px", textAlign: "right" }}>{ago(h.started_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  );
}
