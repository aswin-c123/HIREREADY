"use client";

import Link from "next/link";
import { useState } from "react";
import { Loading, LoadError } from "@/components/States";
import { ApiError } from "@/lib/api";
import { saveFile } from "@/lib/resume";
import { DocView } from "./DocView";
import { useCheck } from "./useCheck";

export function Download({ id }: { id: string }) {
  const { check, preview, error, saveError, saving, change, flush, reload } = useCheck(id);
  const [busy, setBusy] = useState("");
  const [err, setErr] = useState("");

  if (!check || !preview) {
    return error ? <LoadError message={error} onRetry={reload} /> : <Loading label="Preparing your resume" />;
  }
  const missing = preview.missing_blanks;

  async function download(format: "pdf" | "docx") {
    setErr("");
    setBusy(format);
    try {
      if (await flush()) await saveFile(`/resume/checks/${id}/download?format=${format}`, `resume.${format}`);
    } catch (e) {
      setErr(e instanceof ApiError ? e.message : "Could not make the file");
    } finally {
      setBusy("");
    }
  }

  return (
    <div style={{ maxWidth: 1180, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div>
        <Link href={`/resume/${id}/improve`} className="tlink" style={{ fontSize: 14 }}>Back to the changes</Link>
        <h1 style={{ fontSize: 28 }}>Your new resume</h1>
        <p className="muted">Read every line once. Click a line to edit it.</p>
      </div>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 16, alignItems: "flex-start" }}>
        <div style={{ flex: "2 1 500px", minWidth: 0 }}>
          <DocView large doc={preview.doc} changed={preview.changed} onEdit={(key, text) => change((c) => ({ ...c, edits: { ...c.edits, [key]: text } }))} />
        </div>
        <aside style={{ flex: "1 1 280px", minWidth: 0, display: "flex", flexDirection: "column", gap: 16 }}>
          <section className="card" aria-label="Download" style={{ padding: 24, display: "flex", flexDirection: "column", gap: 12 }}>
            <div style={{ display: "flex", alignItems: "baseline", gap: 16 }}>
              <span className="score">{preview.score.total}</span>
              <span className="muted num">was {check.original.score.total}</span>
            </div>
            {missing > 0 && <p role="alert" className="bad" style={{ fontSize: 14 }}>{missing} {missing === 1 ? "blank is" : "blanks are"} still empty. Fill {missing === 1 ? "it" : "them"} on the changes page, or edit the line here.</p>}
            <button type="button" className="btn btn-primary" disabled={missing > 0 || saving || !!busy} onClick={() => download("pdf")}>{busy === "pdf" ? "Making the PDF" : "Download PDF"}</button>
            <button type="button" className="btn" disabled={missing > 0 || saving || !!busy} onClick={() => download("docx")}>{busy === "docx" ? "Making the file" : "Download Word"}</button>
            {(err || saveError) && <p role="alert" className="bad" style={{ fontSize: 14 }}>{err || saveError}</p>}
            <p className="muted" style={{ fontSize: 13 }}>One column, standard headings, real text. Your original design is not kept, and your uploaded file stays unchanged.</p>
            {check.lost > 0 && <p className="bad" style={{ fontSize: 13 }}>Some words of your file could not be placed. Compare with your original before you send this.</p>}
          </section>
          <section className="card" style={{ padding: 24 }}>
            <h2 style={{ fontSize: 17, marginBottom: 8 }}>Next step</h2>
            <p className="ink2" style={{ fontSize: 14, marginBottom: 12 }}>Practise answering questions about what you added.</p>
            {missing > 0 || saving
              ? <button type="button" className="btn" disabled>Start a mock interview with this resume</button>
              : <Link href={`/interview/new?check=${id}`} className="btn">Start a mock interview with this resume</Link>}
          </section>
        </aside>
      </div>
    </div>
  );
}
