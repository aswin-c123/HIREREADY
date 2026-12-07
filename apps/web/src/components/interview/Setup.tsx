"use client";

import { useRouter } from "next/navigation";
import { useRef, useState } from "react";
import { Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { type Status, uploadResume } from "@/lib/interview";
import { useApi } from "@/lib/useApi";

export function Setup({ check }: { check?: string }) {
  // coming from the resume review: fill in that job and the new resume
  const from = useApi<{ role: string; jd_text: string; preview: { text: string } }>(check ? `/resume/checks/${encodeURIComponent(check)}` : null);
  const router = useRouter();
  const status = useApi<Status>("/interviews/status");
  const [typedJd, setJd] = useState<string | null>(null);
  const [typedResume, setResume] = useState<string | null>(null);
  const jd = typedJd ?? (from.data ? `${from.data.role}\n${from.data.jd_text}` : "");
  const resume = typedResume ?? from.data?.preview.text ?? "";
  const [file, setFile] = useState("");
  const [kind, setKind] = useState("mixed");
  const [count, setCount] = useState(10);
  const [level, setLevel] = useState("auto");
  const [mode, setMode] = useState("text");
  const [busy, setBusy] = useState(false);
  const [reading, setReading] = useState(false);
  const [err, setErr] = useState("");
  const [fileErr, setFileErr] = useState("");
  const input = useRef<HTMLInputElement>(null);

  if ((!status.data && !status.error) || (check && !from.data && !from.error)) return <Loading label="Checking the interviewer" />;
  const st = status.data;
  const offline = status.error !== null || st?.interviewer === "offline";
  const voiceOk = !!st?.voice;

  async function pick(f: File | undefined) {
    if (!f) return;
    setFileErr("");
    setReading(true);
    try {
      const r = await uploadResume(f);
      setResume(r.text);
      setFile(f.name);
    } catch (e) {
      setFileErr(e instanceof ApiError ? e.message : "Could not read that file. Paste your resume text instead.");
    } finally {
      setReading(false);
      if (input.current) input.current.value = "";
    }
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setErr("");
    setBusy(true);
    try {
      const r = await api<{ id: string }>("/interviews", { method: "POST", body: JSON.stringify({ jd_text: jd, resume_text: resume, kind, mode, questions: count, level }) });
      router.push(`/interview/${r.id}`);
    } catch (e2) {
      setErr(e2 instanceof Error ? e2.message : "Could not create the interview");
      setBusy(false);
    }
  }

  const seg = (name: string, value: string | number, cur: string | number, set: (v: never) => void, label: string, disabled = false, hint = "") => (
    <button key={name + value} type="button" className={cur === value ? "tag on" : "tag"} aria-pressed={cur === value} disabled={disabled} title={hint}
      onClick={() => set(value as never)} style={disabled ? { opacity: 0.5, cursor: "not-allowed" } : undefined}>{label}</button>
  );

  return (
    <form onSubmit={submit} style={{ maxWidth: 900, margin: "0 auto", display: "flex", flexDirection: "column", gap: 20 }}>
      <div>
        <h1 style={{ fontSize: 28 }}>New mock interview</h1>
        <p className="muted">The interviewer asks from the job description and from your resume.</p>
      </div>
      {from.data && <p className="card" style={{ padding: 16 }}>Filled in from your resume review for {from.data.role}. Check it before you start.</p>}
      {offline && <p className="card" role="alert" style={{ padding: 16 }}>The interviewer is not available right now. You can fill this in, but you cannot start until it is back.</p>}

      <div className="field">
        <label htmlFor="jd">Job description</label>
        <textarea id="jd" className="input" style={{ minHeight: 180 }} value={jd} onChange={(e) => setJd(e.target.value)} placeholder="Paste the whole job posting" required minLength={60} maxLength={20000} />
      </div>

      <div className="field">
        <label htmlFor="resume">Your resume</label>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 12, alignItems: "center" }}>
          <input ref={input} id="resume-file" type="file" accept=".pdf,.docx,application/pdf" onChange={(e) => pick(e.target.files?.[0])} hidden />
          <button type="button" className="btn" disabled={reading} onClick={() => input.current?.click()}>{reading ? "Reading the file" : "Upload PDF or Word"}</button>
          {file && !reading && <span className="ink2">Read from {file}. Check it below.</span>}
          <span className="muted" style={{ fontSize: 14 }}>The file is not kept. Only the text is saved with the interview.</span>
        </div>
        {fileErr && <p role="alert" className="bad" style={{ fontSize: 14 }}>{fileErr}</p>}
        <textarea id="resume" className="input" style={{ minHeight: 180 }} value={resume} onChange={(e) => setResume(e.target.value)} placeholder="Or paste your resume text here" required minLength={150} maxLength={20000} />
      </div>

      <div style={{ display: "flex", flexWrap: "wrap", gap: "20px 40px" }}>
        <div className="field"><span style={{ fontSize: 14 }} className="ink2">Type</span>
          <div style={{ display: "flex", gap: 8 }}>{[["mixed", "Mixed"], ["technical", "Technical"], ["hr", "HR"]].map(([v, l]) => seg("k", v, kind, setKind, l))}</div></div>
        <div className="field"><span style={{ fontSize: 14 }} className="ink2">Questions</span>
          <div style={{ display: "flex", gap: 8 }}>{[10, 15, 20].map((n) => seg("n", n, count, setCount, String(n)))}</div></div>
        <div className="field"><span style={{ fontSize: 14 }} className="ink2">Experience</span>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>{[["auto", "From the job"], ["fresher", "Fresher"], ["mid", "1 to 3 years"], ["senior", "3+ years"]].map(([v, l]) => seg("l", v, level, setLevel, l))}</div></div>
        <div className="field"><span style={{ fontSize: 14 }} className="ink2">Answer by</span>
          <div style={{ display: "flex", gap: 8 }}>
            {seg("m", "text", mode, setMode, "Typing")}
            {seg("m", "voice", mode, setMode, "Voice", !voiceOk, voiceOk ? "" : "The voice service is not running")}
          </div></div>
      </div>
      {!voiceOk && <p className="muted" style={{ fontSize: 14 }}>Voice needs the speech service running on this machine. It is off right now, so you can type your answers.</p>}

      {err && <p role="alert" className="bad">{err}</p>}
      <div><button type="submit" className="btn btn-primary btn-lg" disabled={busy || offline}>{busy ? "Preparing" : "Prepare my interview"}</button></div>
    </form>
  );
}
