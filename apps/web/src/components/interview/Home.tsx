"use client";

import Link from "next/link";
import { useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { api } from "@/lib/api";
import { ago } from "@/lib/format";
import { KIND_LABEL, type ListRow, type Status } from "@/lib/interview";
import { useApi } from "@/lib/useApi";

const STATE: Record<string, string> = {
  planning: "Preparing", ready: "Plan ready", active: "In progress", finishing: "Grading", finished: "Finished", failed: "Could not prepare", discarded: "Discarded",
};

export function InterviewHome() {
  const list = useApi<{ interviews: ListRow[]; open: { id: string; status: string } | null }>("/interviews");
  const status = useApi<Status>("/interviews/status");
  const [err, setErr] = useState("");
  if (list.error) return <LoadError message={list.error.message} onRetry={list.reload} />;
  if (!list.data) return <Loading label="Loading your interviews" />;

  const st = status.data;
  const open = list.data.open;
  let blocked = "";
  if (st?.interviewer === "offline") blocked = "The interviewer is not available right now. Everything else on HireReady still works.";
  else if (st?.busy && !open) blocked = "Another interview is running on this machine. Try again in a few minutes.";
  const canNew = !blocked && !open;

  async function remove(id: string) {
    setErr("");
    try {
      await api(`/interviews/${id}`, { method: "DELETE" });
      list.reload();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Could not delete");
    }
  }

  return (
    <div style={{ maxWidth: 900, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "16px 24px" }}>
        <div style={{ flex: "1 1 280px" }}>
          <h1 style={{ fontSize: 28 }}>Mock interview</h1>
          <p className="muted">Paste a job description, add your resume, and get interviewed on both.</p>
        </div>
        {canNew ? <Link href="/interview/new" className="btn btn-primary">New interview</Link> : <button type="button" className="btn btn-primary" disabled>New interview</button>}
      </div>

      {blocked && <p className="card" role="status" style={{ padding: 16 }}>{blocked}</p>}
      {st?.interviewer === "degraded" && !blocked && <p className="card" role="status" style={{ padding: 16 }}>The interviewer is warming up or running slower than usual. Replies may take a few seconds longer.</p>}
      {open && (
        <div className="card" style={{ padding: 16, display: "flex", flexWrap: "wrap", gap: 12, alignItems: "center" }}>
          <p style={{ flex: 1 }}>You have an interview {open.status === "active" ? "in progress" : "waiting"}.</p>
          <Link href={open.status === "active" ? `/interview/${open.id}/live` : `/interview/${open.id}`} className="btn">{open.status === "active" ? "Resume" : "Open"}</Link>
        </div>
      )}
      {err && <p role="alert" className="bad">{err}</p>}

      <section className="card" style={{ padding: 8 }} aria-label="Past interviews">
        {list.data.interviews.length === 0 ? (
          <p className="muted" style={{ padding: 16 }}>No interviews yet. Your first one takes about 15 minutes.</p>
        ) : (
          list.data.interviews.map((r) => (
            <div key={r.id} className="row" style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 12, padding: "12px 16px" }}>
              <Link href={r.status === "active" ? `/interview/${r.id}/live` : `/interview/${r.id}`} style={{ flex: "1 1 240px", minWidth: 0 }}>
                <div style={{ fontWeight: 500, overflowWrap: "anywhere" }}>{r.role || "Interview"}</div>
                <div className="muted" style={{ fontSize: 14 }}>{KIND_LABEL[r.kind] ?? r.kind}, {r.question_count} questions, {r.mode}, {ago(r.created_at)} ago</div>
              </Link>
              <span className="tag">{STATE[r.status] ?? r.status}</span>
              {r.overall !== null && <span className="num mono" style={{ minWidth: 56, textAlign: "right" }}>{r.overall.toFixed(1)} / 10</span>}
              {r.status !== "active" && <button type="button" className="btn" onClick={() => remove(r.id)} aria-label={`Delete interview ${r.role}`}>Delete</button>}
            </div>
          ))
        )}
      </section>
    </div>
  );
}
