"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { api } from "@/lib/api";
import { GRADING_LABEL, type Interview, KIND_LABEL } from "@/lib/interview";

const LEVEL_LABEL: Record<string, string> = { fresher: "Fresher", mid: "1 to 3 years", senior: "3+ years" };
const STATE_LABEL: Record<string, string> = { shown: "On your resume", weak: "Mentioned once", not_found: "Not on your resume", soft: "Judged in the interview" };

export function Plan({ iv, onChange }: { iv: Interview; onChange: (v: Interview) => void }) {
  const router = useRouter();
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const on = iv.topics.filter((t) => t.enabled).length;
  const reqs = iv.analysis?.requirements ?? [];

  async function toggle(id: number, enabled: boolean) {
    setErr("");
    const off = iv.topics.filter((t) => (t.id === id ? !enabled : !t.enabled)).map((t) => t.id);
    try {
      onChange(await api<Interview>(`/interviews/${iv.id}/plan`, { method: "PATCH", body: JSON.stringify({ off }) }));
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not change the plan");
    }
  }

  async function start() {
    setErr("");
    setBusy(true);
    try {
      await api(`/interviews/${iv.id}/start`, { method: "POST" });
      router.push(`/interview/${iv.id}/live`);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not start");
      setBusy(false);
    }
  }

  return (
    <div style={{ maxWidth: 960, margin: "0 auto", display: "flex", flexDirection: "column", gap: 20 }}>
      <div style={{ display: "flex", flexWrap: "wrap", gap: "12px 24px", alignItems: "center" }}>
        <div style={{ flex: "1 1 320px" }}>
          <h1 style={{ fontSize: 28 }}>{iv.role || "Your interview"}</h1>
          <p className="muted">{KIND_LABEL[iv.kind]} interview, {on} questions, about {Math.round((on * 140) / 60)} minutes, by {iv.mode === "voice" ? "voice" : "typing"}.</p>
          {LEVEL_LABEL[iv.analysis?.level ?? ""] && (
            <p className="muted">Questions are set for: {LEVEL_LABEL[iv.analysis?.level ?? ""]}{iv.analysis?.level_source === "chosen" ? ", as you chose" : ", read from the job"}.</p>
          )}
        </div>
        <Link href="/interview" className="tlink">Back</Link>
        <button type="button" className="btn btn-primary btn-lg" onClick={start} disabled={busy}>{busy ? "Starting" : "Start interview"}</button>
      </div>
      {err && <p role="alert" className="bad">{err}</p>}
      {iv.warnings.length > 0 && (
        <div className="card" style={{ padding: 16 }} role="note">
          <h2 style={{ fontSize: 15, marginBottom: 8 }}>Things to know</h2>
          <ul style={{ margin: 0, paddingLeft: 20 }} className="ink2">{iv.warnings.map((w) => <li key={w}>{w}</li>)}</ul>
        </div>
      )}

      <div style={{ display: "flex", flexWrap: "wrap", gap: 16, alignItems: "flex-start" }}>
        <section className="card" style={{ flex: "3 1 440px", minWidth: 0, padding: 8 }} aria-label="Questions in this interview">
          <p className="muted" style={{ padding: "8px 12px", fontSize: 14 }}>Questions stay hidden until you are asked. Switch a topic off to skip it. The opening and the closing cannot be skipped.</p>
          {iv.topics.map((t) => (
            <label key={t.id} className="row" style={{ display: "flex", gap: 12, alignItems: "flex-start", padding: "12px", cursor: t.locked ? "default" : "pointer" }}>
              <input type="checkbox" checked={t.enabled} disabled={t.locked} onChange={(e) => toggle(t.id, e.target.checked)} style={{ marginTop: 4, accentColor: "var(--color-accent)" }} />
              <span style={{ minWidth: 0 }}>
                <span style={{ display: "block", fontWeight: 500, overflowWrap: "anywhere" }}>{t.title}</span>
                <span className="muted" style={{ display: "block", fontSize: 14 }}>{t.source}. {GRADING_LABEL[t.grading] ?? ""}</span>
                {t.why && <span className="ink2" style={{ display: "block", fontSize: 14 }}>{t.why}</span>}
              </span>
            </label>
          ))}
        </section>

        <section className="card" style={{ flex: "2 1 300px", minWidth: 0, padding: 16 }} aria-label="Job requirements against your resume">
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>The job against your resume</h2>
          {reqs.length === 0 ? <p className="muted">No clear requirements were found in the posting.</p> : (
            <ul style={{ margin: 0, padding: 0, listStyle: "none", display: "flex", flexDirection: "column", gap: 10 }}>
              {reqs.map((r) => (
                <li key={r.name} style={{ display: "flex", justifyContent: "space-between", gap: 12 }}>
                  <span style={{ overflowWrap: "anywhere" }}>{r.name}{r.must_have ? "" : " (nice to have)"}</span>
                  <span className={r.state === "not_found" ? "bad" : r.state === "shown" ? "ok" : "ink2"} style={{ fontSize: 14, textAlign: "right", flex: "none" }}>{STATE_LABEL[r.state] ?? r.state}</span>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}
