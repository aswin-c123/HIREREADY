"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import type { Interview } from "@/lib/interview";
import { Plan } from "./Plan";
import { ReportView } from "./ReportView";

/** One address for an interview: it shows the plan, the running room, or the report, depending on where it is. */
export function Detail({ id }: { id: string }) {
  const router = useRouter();
  const [iv, setIv] = useState<Interview | null>(null);
  const [error, setError] = useState<ApiError | null>(null);

  const load = useCallback(async () => {
    try {
      setIv(await api<Interview>(`/interviews/${id}`));
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e : new ApiError(0, "network", "Could not reach the server"));
    }
  }, [id]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void load();
  }, [load]);

  const waiting = iv?.status === "planning";
  useEffect(() => {
    if (!waiting) return;
    const t = setInterval(() => void load(), 2000);
    return () => clearInterval(t);
  }, [waiting, load]);

  useEffect(() => {
    if (iv?.status === "active") router.replace(`/interview/${id}/live`);
  }, [iv?.status, id, router]);

  if (error) return <LoadError message={error.status === 404 ? "This interview was not found." : error.message} onRetry={load} />;
  if (!iv) return <Loading label="Loading" />;

  if (iv.status === "planning")
    return (
      <div style={{ maxWidth: 700, margin: "0 auto" }} className="card">
        <div style={{ padding: 32, display: "flex", flexDirection: "column", gap: 12 }}>
          <Loading label="Reading the job description and your resume" />
          <p className="muted">This takes 10 to 20 seconds. You can leave this page and come back, and it will keep going.</p>
        </div>
      </div>
    );
  if (iv.status === "failed" || iv.status === "discarded")
    return (
      <div className="card" role="alert" style={{ maxWidth: 700, margin: "0 auto", padding: 32, display: "flex", flexDirection: "column", gap: 16 }}>
        <h1 style={{ fontSize: 22 }}>We could not prepare this interview</h1>
        <p className="ink2">{iv.error || "The interviewer had a problem reading your text. Nothing was lost. Try again."}</p>
        <div><Link href="/interview/new" className="btn btn-primary">Start again</Link></div>
      </div>
    );
  if (iv.status === "ready") return <Plan iv={iv} onChange={setIv} />;
  if (iv.status === "active") return <Loading label="Opening your interview" />;
  return <ReportView id={id} />;
}
