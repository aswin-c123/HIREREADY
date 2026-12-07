"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Loading, LoadError } from "@/components/States";
import { api } from "@/lib/api";
import type { Check, Keyword } from "@/lib/resume";
import { useApi } from "@/lib/useApi";

const STATE: Record<Keyword["state"], [string, string]> = {
  missing: ["Missing", "miss"],
  listed: ["Listed only", "new"],
  found: ["Found", "same"],
  covered: ["Covered", ""],
};
const ORDER: Keyword["state"][] = ["missing", "listed", "covered", "found"];

function note(k: Keyword): string {
  const need = k.required ? "Required" : "Nice to have";
  if (k.state === "listed") return `${need}. In your resume, but no line shows you using it.`;
  if (k.state === "covered") return "The job accepts another one that you have.";
  if (k.state === "found") return `${need}. Shown in your work.`;
  return need;
}

export function Report({ id }: { id: string }) {
  const router = useRouter();
  const { data, error, reload } = useApi<Check>(`/resume/checks/${id}`);
  const [err, setErr] = useState("");

  if (error) return <LoadError message={error.message} onRetry={reload} />;
  if (!data) return <Loading label="Loading the score" />;
  const { score, advice } = data.original;
  const words = [...score.keywords].sort((a, b) => ORDER.indexOf(a.state) - ORDER.indexOf(b.state) || Number(b.required) - Number(a.required));
  const row = { padding: "12px 0", borderTop: "1px solid var(--color-rule)" };

  async function remove() {
    if (!window.confirm("Delete this check? Your saved resume stays.")) return;
    try {
      await api(`/resume/checks/${id}`, { method: "DELETE" });
      router.push("/resume");
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not delete it");
    }
  }

  return (
    <div style={{ maxWidth: 1180, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div>
        <Link href="/resume" className="tlink" style={{ fontSize: 14 }}>Back</Link>
        <h1 style={{ fontSize: 28 }}>{data.role}</h1>
        <p className="muted">{data.resume_name} compared with this job</p>
      </div>
      {data.lost > 0 && <p className="card bad" role="alert" style={{ padding: 16 }}>Some words of your file could not be placed. Compare the new resume with your original before you send it.</p>}
      <section className="card" aria-label="Match estimate" style={{ padding: 24, display: "flex", flexWrap: "wrap", gap: 32 }}>
        <div style={{ flex: "1 1 240px" }}>
          <div className="ink2" style={{ fontSize: 14 }}>Match estimate</div>
          <div style={{ margin: "8px 0" }}><span className="score">{score.total}</span><span className="muted" style={{ fontSize: 20 }}> of 100</span></div>
          <p className="muted" style={{ fontSize: 13 }}>Screening software differs between companies, so no tool can give the real score. This one counts what such software usually looks for.</p>
          <Link href={`/resume/${id}/improve`} className="btn btn-primary" style={{ marginTop: 16 }}>Improve my resume</Link>
        </div>
        <div style={{ flex: "2 1 420px", minWidth: 0, display: "flex", flexDirection: "column", gap: 16 }}>
          {score.parts.map((p) => (
            <div key={p.name} style={{ display: "flex", flexDirection: "column", gap: 6 }}>
              <div style={{ display: "flex", justifyContent: "space-between", gap: 12 }}><span>{p.name}</span><span className="mono num">{p.got} of {p.of}</span></div>
              <div className="bar"><div style={{ width: `${Math.round((100 * p.got) / p.of)}%` }} /></div>
              <span className="muted" style={{ fontSize: 13 }}>{p.note}</span>
            </div>
          ))}
        </div>
      </section>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 16, alignItems: "flex-start" }}>
        <section className="card" aria-label="Keywords from the job" style={{ flex: "1 1 360px", minWidth: 0, padding: 24 }}>
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>Keywords from the job</h2>
          {words.map((k) => (
            <div key={k.name} style={{ ...row, display: "flex", justifyContent: "space-between", alignItems: "center", gap: 12 }}>
              <div style={{ minWidth: 0 }}>{k.name}<div className="muted" style={{ fontSize: 13 }}>{note(k)}</div></div>
              <span className={`badge ${STATE[k.state][1]}`}>{STATE[k.state][0]}</span>
            </div>
          ))}
        </section>
        <div style={{ flex: "1 1 360px", minWidth: 0, display: "flex", flexDirection: "column", gap: 16 }}>
          <section className="card" style={{ padding: 24 }}>
            <h2 style={{ fontSize: 17, marginBottom: 12 }}>How to improve</h2>
            {advice.length === 0 && <p className="ink2" style={{ fontSize: 14 }}>Nothing obvious to fix for this job.</p>}
            {advice.map((a) => <div key={a.title} style={row}>{a.title}<div className="muted" style={{ fontSize: 13 }}>{a.text}</div></div>)}
          </section>
          <section className="card" style={{ padding: 24 }}>
            <h2 style={{ fontSize: 17, marginBottom: 12 }}>Layout checks</h2>
            {score.checks.map((c) => (
              <div key={c.name} style={row}>
                <span className={c.ok ? "ok" : "bad"}>{c.ok ? "Passed" : "Fix"}</span>&nbsp; {c.name}
                {!c.ok && <div className="muted" style={{ fontSize: 13 }}>{c.fix}</div>}
              </div>
            ))}
          </section>
        </div>
      </div>
      {err && <p role="alert" className="bad">{err}</p>}
      <div><button type="button" className="btn" onClick={remove}>Delete this check</button></div>
    </div>
  );
}
