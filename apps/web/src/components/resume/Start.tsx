"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";
import { Loading, LoadError } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { ago } from "@/lib/format";
import { found, type Overview, pasteText, type Saved, saveFile, uploadFile } from "@/lib/resume";
import { useApi } from "@/lib/useApi";

const when = (iso: string) => (ago(iso) === "now" ? "just now" : `${ago(iso)} ago`);
const message = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback);

export function Start() {
  const router = useRouter();
  const { data, error, reload } = useApi<Overview>("/resume");
  const [picked, setPicked] = useState<{ id: string; name: string; note: string; lost: number; warnings: string[] } | null>(null);
  const [pasting, setPasting] = useState(false);
  const [pasted, setPasted] = useState("");
  const [title, setTitle] = useState("");
  const [jd, setJd] = useState("");
  const [reading, setReading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [over, setOver] = useState(false);
  const [fileErr, setFileErr] = useState("");
  const [err, setErr] = useState("");
  const input = useRef<HTMLInputElement>(null);

  if (error) return <LoadError message={error.message} onRetry={reload} />;
  if (!data) return <Loading label="Loading your resumes" />;

  const take = (r: Saved) => {
    setPicked({ id: r.id, name: r.name, note: found(r.doc), lost: r.lost, warnings: r.warnings });
    reload();
  };

  async function read(work: () => Promise<Saved>) {
    setFileErr("");
    setReading(true);
    try {
      take(await work());
      setPasting(false);
      setPasted("");
    } catch (e) {
      setFileErr(message(e, "Could not read that. Try another file, or paste the text."));
    } finally {
      setReading(false);
      if (input.current) input.current.value = "";
    }
  }

  async function check(e: React.FormEvent) {
    e.preventDefault();
    if (!picked) return;
    setErr("");
    setBusy(true);
    try {
      const r = await api<{ id: string }>("/resume/checks", { method: "POST", body: JSON.stringify({ resume_id: picked.id, title, jd_text: jd }) });
      router.push(`/resume/${r.id}`);
    } catch (e2) {
      setErr(message(e2, "Could not check the resume"));
      setBusy(false);
    }
  }

  async function remove(id: string) {
    if (!window.confirm("Delete this resume, its file and its checks?")) return;
    try {
      await api(`/resume/files/${id}`, { method: "DELETE" });
      if (picked?.id === id) setPicked(null);
      reload();
    } catch (e) {
      setErr(message(e, "Could not delete it"));
    }
  }

  const ready = !!picked && title.trim().length >= 2 && jd.trim().length >= 40;
  const need = [!picked && "your resume", title.trim().length < 2 && "the job title", jd.trim().length < 40 && "the job description"].filter(Boolean).join(", ");

  return (
    <div style={{ maxWidth: 1180, margin: "0 auto", display: "flex", flexDirection: "column", gap: 20 }}>
      <div>
        <h1 style={{ fontSize: 28 }}>Resume review</h1>
        <p className="muted">Check your resume against one job, then improve it for that job.</p>
      </div>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 16, alignItems: "flex-start" }}>
        <form onSubmit={check} className="card" style={{ flex: "2 1 520px", minWidth: 0, padding: 24, display: "flex", flexDirection: "column", gap: 24 }}>
          <div className="field">
            <span style={{ fontWeight: 500 }}>Your resume</span>
            <input ref={input} id="resume-file" type="file" accept=".pdf,.docx,application/pdf" hidden onChange={(e) => { const f = e.target.files?.[0]; if (f) read(() => uploadFile(f)); }} />
            {picked ? (
              <div className="drop done">
                <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
                  <span><span className="ok">Ready</span>&nbsp; {picked.name}</span>
                  <button type="button" className="btn" onClick={() => setPicked(null)}>Use another</button>
                </div>
                {picked.note && <span className="muted" style={{ fontSize: 13 }}>{picked.note}</span>}
                {picked.warnings.map((w) => <span key={w} className="muted" style={{ fontSize: 13 }}>{w}</span>)}
                {picked.lost > 0 && <span className="bad" style={{ fontSize: 13 }}>Some words could not be placed. Compare the new resume with your original before you send it.</span>}
              </div>
            ) : pasting ? (
              <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
                <textarea className="input" aria-label="Resume text" style={{ minHeight: 220 }} value={pasted} onChange={(e) => setPasted(e.target.value)} maxLength={20000} placeholder="Paste your whole resume, headings and all" />
                <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
                  <button type="button" className="btn" disabled={reading || pasted.trim().length < 200} onClick={() => read(() => pasteText(pasted))}>{reading ? "Reading" : "Use this text"}</button>
                  <button type="button" className="btn" onClick={() => setPasting(false)}>Upload a file instead</button>
                </div>
              </div>
            ) : (
              <div className={over ? "drop over" : "drop"} onDragOver={(e) => { e.preventDefault(); setOver(true); }} onDragLeave={() => setOver(false)}
                onDrop={(e) => { e.preventDefault(); setOver(false); const f = e.dataTransfer.files[0]; if (f) read(() => uploadFile(f)); }}>
                <span>Drop a PDF or Word file here</span>
                <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
                  <button type="button" className="btn" disabled={reading} onClick={() => input.current?.click()}>{reading ? "Reading the file" : "Choose file"}</button>
                  <button type="button" className="btn" onClick={() => setPasting(true)}>Paste the text instead</button>
                </div>
                <span className="muted" style={{ fontSize: 13 }}>Up to 5 MB. A scanned picture cannot be read.</span>
              </div>
            )}
            {fileErr && <p role="alert" className="bad" style={{ fontSize: 14 }}>{fileErr}</p>}
          </div>
          <div className="field">
            <label htmlFor="title">Job title</label>
            <input id="title" className="input" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={120} placeholder="For example, Junior Backend Engineer" />
          </div>
          <div className="field">
            <label htmlFor="jd">Job description</label>
            <textarea id="jd" className="input" style={{ minHeight: 200 }} value={jd} onChange={(e) => setJd(e.target.value)} maxLength={20000} placeholder="Paste the whole posting here" />
          </div>
          {err && <p role="alert" className="bad">{err}</p>}
          <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 16 }}>
            <button type="submit" className="btn btn-primary btn-lg" disabled={!ready || busy}>{busy ? "Checking" : "Check my resume"}</button>
            <span className="ink2" style={{ fontSize: 14 }}>{ready ? "The score takes a few seconds. Suggestions follow." : `Still needed: ${need}.`}</span>
          </div>
        </form>

        <aside style={{ flex: "1 1 300px", minWidth: 0, display: "flex", flexDirection: "column", gap: 16 }}>
          <section className="card" aria-label="Earlier checks" style={{ padding: 24 }}>
            <h2 style={{ fontSize: 17, marginBottom: 8 }}>Earlier checks</h2>
            {data.checks.length === 0 && <p className="ink2" style={{ fontSize: 14 }}>Your checks show up here.</p>}
            {data.checks.slice(0, 6).map((c) => (
              <Link key={c.id} href={`/resume/${c.id}`} className="row" style={{ display: "flex", justifyContent: "space-between", gap: 12, padding: "12px 8px" }}>
                <span style={{ minWidth: 0 }}>{c.role_title}<br /><span className="muted" style={{ fontSize: 13 }}>{when(c.created_at)}</span></span>
                <span className="mono num">{c.score_now}</span>
              </Link>
            ))}
          </section>
          {data.resumes.length > 0 && (
            <section className="card" aria-label="Saved resumes" style={{ padding: 24 }}>
              <h2 style={{ fontSize: 17, marginBottom: 8 }}>Saved resumes</h2>
              {data.resumes.map((r) => (
                <div key={r.id} style={{ padding: "12px 0", borderTop: "1px solid var(--color-rule)", display: "flex", flexDirection: "column", gap: 8 }}>
                  <span style={{ overflowWrap: "anywhere" }}>{r.name}<br /><span className="muted" style={{ fontSize: 13 }}>{when(r.created_at)}</span></span>
                  <span style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
                    <button type="button" className="btn" onClick={() => { setFileErr(""); setPicked({ id: r.id, name: r.name, note: "", lost: 0, warnings: [] }); }}>Use</button>
                    {r.has_file && <button type="button" className="btn" onClick={() => saveFile(`/resume/files/${r.id}/original`, r.name).catch((e) => setErr(message(e, "Could not download it")))}>Download</button>}
                    <button type="button" className="btn" onClick={() => remove(r.id)}>Delete</button>
                  </span>
                </div>
              ))}
            </section>
          )}
          <section className="card" style={{ padding: 24 }}>
            <h2 style={{ fontSize: 17, marginBottom: 8 }}>What is kept</h2>
            <p className="ink2" style={{ fontSize: 14 }}>Your file, its text and the job, until you delete them. The AI runs on our own machine.</p>
          </section>
        </aside>
      </div>
    </div>
  );
}
