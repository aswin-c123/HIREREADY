"use client";

import { Fragment, useState } from "react";
import type { Doc } from "@/lib/resume";

/** The resume as it will be written. Changed parts are marked; with onEdit, a line can be reworded by hand. */
export function DocView({ doc, changed, onEdit, large }: { doc: Doc; changed: string[]; onEdit?: (key: string, text: string) => void; large?: boolean }) {
  const marked = new Set(changed);
  const [open, setOpen] = useState<{ key: string; text: string } | null>(null);

  const text = (key: string, value: string, add: boolean) => {
    const shown = <span className={add ? "add" : undefined}>{value}</span>;
    if (!onEdit) return shown;
    if (open?.key !== key) {
      return <button type="button" className="edit" title="Edit this line" onClick={() => setOpen({ key, text: value })}>{shown}</button>;
    }
    return (
      <span style={{ display: "flex", flexDirection: "column", gap: 8, margin: "4px 0" }}>
        <textarea className="input" aria-label="Edit line" autoFocus rows={3} maxLength={900} value={open.text} onChange={(e) => setOpen({ key, text: e.target.value })} />
        <span style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
          <button type="button" className="btn" onClick={() => { onEdit(key, open.text); setOpen(null); }}>Save line</button>
          <button type="button" className="btn" onClick={() => setOpen(null)}>Cancel</button>
          <span className="muted">Save it empty to remove the line.</span>
        </span>
      </span>
    );
  };

  return (
    <section className="doc" aria-label="Resume preview" style={large ? { padding: 40, fontSize: 14 } : undefined}>
      <div style={{ fontSize: large ? 24 : 18, fontWeight: 600 }}>{doc.name}</div>
      {doc.contact.map((c, i) => <div key={i} className="muted">{c}</div>)}
      {doc.sections.map((s, i) => (
        <Fragment key={`${s.key}-${i}`}>
          <h3>{s.title}</h3>
          {s.key === "summary" && <p>{text("summary", s.text ?? "", marked.has("summary"))}</p>}
          {s.groups?.map((g) => (
            <p key={g.id}>
              {g.label && <strong>{g.label}: </strong>}
              {g.items.map((item, j) => (
                <Fragment key={`${item}-${j}`}>
                  {j > 0 && ", "}
                  <span className={marked.has(`${g.id}:${item}`) ? "add" : undefined}>{item}</span>
                </Fragment>
              ))}
            </p>
          ))}
          {s.entries?.map((e) => (
            <div key={e.id} style={{ marginTop: 8 }}>
              {e.head.map((h, j) => <div key={j} style={j === 0 ? { fontWeight: 600 } : undefined}>{text(`${e.id}:${j}`, h, marked.has(e.id))}</div>)}
              {e.bullets.length > 0 && (
                <ul>{e.bullets.map((b) => <li key={b.id}>{text(b.id, b.text, marked.has(b.id) || marked.has(e.id))}</li>)}</ul>
              )}
            </div>
          ))}
        </Fragment>
      ))}
    </section>
  );
}
