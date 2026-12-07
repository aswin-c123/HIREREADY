"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Loading, LoadError } from "@/components/States";
import { api } from "@/lib/api";
import type { Check, Choices, Suggestion } from "@/lib/resume";
import { DocView } from "./DocView";
import { useCheck } from "./useCheck";

const BLANK = /\[([^\][]{2,60})\]/g;

function Tick({ on, label, onClick }: { on: boolean; label: string; onClick: () => void }) {
  return (
    <button type="button" className={on ? "tick sel" : "tick"} aria-pressed={on} onClick={onClick}>
      <span className="ob" aria-hidden="true">{on ? "✓" : ""}</span>
      {label}
    </button>
  );
}

function Blank({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  return (
    <label style={{ display: "flex", flexDirection: "column", gap: 4, fontSize: 13 }}>
      <span style={{ color: "var(--color-accent)" }}>Fill in: {label}</span>
      <input className="input" value={value} maxLength={60} onChange={(e) => onChange(e.target.value)} />
    </label>
  );
}

const without = <T,>(record: Record<string, T>, key: string): Record<string, T> => Object.fromEntries(Object.entries(record).filter(([k]) => k !== key));

type Change = (next: (c: Choices) => Choices) => void;

function Card({ s, choices, change }: { s: Suggestion; choices: Choices; change: Change }) {
  const on = s.id in choices.on;
  const values = choices.on[s.id] ?? [];
  const toggle = () =>
    change((c) =>
      s.id in c.on
        ? { ...c, on: without(c.on, s.id), edits: without(c.edits, s.type === "rewrite" ? s.bullet! : s.type === "summary" ? "summary" : s.id) }
        : { ...c, on: { ...c.on, [s.id]: [] } },
    );
  const set = (i: number, v: string) =>
    change((c) => {
      const next = (s.blanks ?? []).map((_, j) => (j === i ? v : (c.on[s.id]?.[j] ?? "")));
      return { ...c, on: { ...c.on, [s.id]: next } };
    });
  return (
    <div style={{ padding: "16px 0", borderTop: "1px solid var(--color-rule)", display: "flex", flexDirection: "column", gap: 8 }}>
      <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", gap: 8 }}>
        <span className={`badge ${s.kind}`}>{s.kind === "new" ? "New: not in your resume" : "Same facts, better words"}</span>
        {s.keyword && <span className="muted" style={{ fontSize: 13 }}>Covers {s.keyword}</span>}
      </div>
      {s.entry_label && <div className="ink2" style={{ fontSize: 13 }}>{s.type === "bullet" ? "A new line for" : "In"} {s.entry_label}</div>}
      {s.old && <div className="muted" style={{ fontSize: 13 }}>Your line: {s.old}</div>}
      <div>{s.text}</div>
      {s.why && <div className="ink2" style={{ fontSize: 13 }}>{s.why}</div>}
      {on && s.options && s.options.length > 1 && (
        <label style={{ display: "flex", flexDirection: "column", gap: 4, fontSize: 13 }}>
          <span className="ink2">Add it under</span>
          <select className="input" value={choices.entry[s.id] ?? s.entry} onChange={(e) => change((c) => ({ ...c, entry: { ...c.entry, [s.id]: e.target.value } }))}>
            {s.options.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
          </select>
        </label>
      )}
      {on && s.blanks?.map((b, i) => <Blank key={i} label={b} value={values[i] ?? ""} onChange={(v) => set(i, v)} />)}
      <Tick on={on} onClick={toggle} label={s.type === "order" ? "Reorder for this job" : s.kind === "same" ? "Use this wording" : "This is true, add it"} />
    </div>
  );
}

function Group({ title, items, choices, change }: { title: string; items: Suggestion[]; choices: Choices; change: Change }) {
  if (items.length === 0) return null;
  return (
    <section className="card" aria-label={title} style={{ padding: 24 }}>
      <h2 style={{ fontSize: 17, marginBottom: 8 }}>{title}</h2>
      {items.map((s) => <Card key={s.id} s={s} choices={choices} change={change} />)}
    </section>
  );
}

function Skills({ items, choices, change }: { items: Suggestion[]; choices: Choices; change: Change }) {
  if (items.length === 0) return null;
  return (
    <section className="card" aria-label="Skills" style={{ padding: 24, display: "flex", flexDirection: "column", gap: 12 }}>
      <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", gap: 8 }}>
        <h2 style={{ fontSize: 17 }}>Skills the job names</h2>
        <span className="badge new">Not in your resume</span>
      </div>
      <p className="muted" style={{ fontSize: 13 }}>Tick only what you have used. Interviewers ask about these.</p>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
        {items.map((s) => (
          <Tick key={s.id} on={s.id in choices.on} label={s.keyword!}
            onClick={() => change((c) => ({ ...c, on: s.id in c.on ? without(c.on, s.id) : { ...c.on, [s.id]: [] } }))} />
        ))}
      </div>
    </section>
  );
}

function Project({ ideas, choices, change }: { ideas: Suggestion[]; choices: Choices; change: Change }) {
  const picked = ideas.findIndex((p) => p.id === choices.project?.id);
  const [shown, setShown] = useState<number | null>(null);
  if (ideas.length === 0) return null;
  const at = shown ?? Math.max(0, picked);
  const p = ideas[at % ideas.length];
  const mine = choices.project?.id === p.id ? choices.project : null;
  const choose = (mode: "built" | "wip") =>
    change((c) => ({ ...c, project: c.project?.id === p.id && c.project.mode === mode ? null : { id: p.id, mode, values: c.project?.id === p.id ? c.project.values : [] } }));
  const blanks = (p.bullets ?? []).flatMap((line) => [...line.matchAll(BLANK)].map((m) => ({ label: m[1], line })));
  return (
    <section className="card" aria-label="New project for this job" style={{ padding: 24, display: "flex", flexDirection: "column", gap: 12 }}>
      <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", gap: 8 }}>
        <h2 style={{ fontSize: 17 }}>New project for this job</h2>
        <span className="badge new">Not in your resume</span>
      </div>
      <div>
        <div style={{ fontWeight: 500 }}>{p.name}</div>
        <p className="muted" style={{ fontSize: 13 }}>{p.about}</p>
        <p className="muted" style={{ fontSize: 13 }}>Uses {p.tech?.join(", ")}.{p.covers?.length ? ` Covers ${p.covers.join(", ")}.` : ""}</p>
      </div>
      <ul style={{ margin: 0, paddingLeft: 20, listStyle: "disc" }}>{p.bullets?.map((b) => <li key={b}>{b}</li>)}</ul>
      <div className="muted" style={{ fontSize: 13 }}>
        Not built yet? Build it first:
        <ol style={{ margin: "4px 0 0", paddingLeft: 20, listStyle: "decimal" }}>{p.steps?.map((s) => <li key={s}>{s}</li>)}</ol>
      </div>
      {mine?.mode === "built" && blanks.map((b, i) => (
        <Blank key={`${p.id}-${i}`} label={b.label} value={mine.values[i] ?? ""}
          onChange={(v) => change((c) => ({ ...c, project: { id: p.id, mode: "built", values: blanks.map((_, j) => (j === i ? v : (c.project?.values[j] ?? ""))) } }))} />
      ))}
      <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
        <Tick on={mine?.mode === "built"} label="I built this, add it" onClick={() => choose("built")} />
        <Tick on={mine?.mode === "wip"} label="I am building it, add as In progress" onClick={() => choose("wip")} />
      </div>
      {ideas.length > 1 && <button type="button" className="btn" style={{ alignSelf: "flex-start" }} onClick={() => setShown((at + 1) % ideas.length)}>Suggest a different project</button>}
    </section>
  );
}

function Writer({ check, onRetry }: { check: Check; onRetry: () => void }) {
  if (check.status === "writing") {
    const { done, total } = check.progress;
    return (
      <div className="card" role="status" style={{ padding: 16, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 12 }}>
        <span aria-hidden="true" style={{ display: "flex", gap: 6 }}>
          {Array.from({ length: total }, (_, i) => <span key={i} className={i < done ? "bub on" : i === done ? "bub now" : "bub"} />)}
        </span>
        <span className="ink2" style={{ fontSize: 14 }}>Writing suggestions: {done} of {total} parts done. You can tick the ones already here.</span>
      </div>
    );
  }
  if (check.status === "offline") {
    return (
      <div className="card" role="alert" style={{ padding: 16, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 12 }}>
        <span style={{ flex: "1 1 260px", fontSize: 14 }}>The AI is offline, so some lines could not be reworded. The score and the other suggestions work.</span>
        <button type="button" className="btn" onClick={onRetry}>Try again</button>
      </div>
    );
  }
  return null;
}

export function Improve({ id }: { id: string }) {
  const router = useRouter();
  const { check, choices, preview, error, saveError, saving, change, flush, reload } = useCheck(id);
  const [leaving, setLeaving] = useState(false);

  if (!check || !preview) {
    return error ? <LoadError message={error} onRetry={reload} /> : <Loading label="Loading the suggestions" />;
  }
  const of = (type: Suggestion["type"]) => check.suggestions.filter((s) => s.type === type);
  const lines = [...of("rewrite"), ...of("bullet")];
  const inSection = (key: string) => lines.filter((s) => (key === "experience") === (s.section === "experience"));
  const before = check.original.score.total;
  const now = preview.score.total;
  const ticked = Object.keys(choices.on).length + (choices.project ? 1 : 0);
  const missing = preview.missing_blanks;

  async function next() {
    setLeaving(true);
    if (await flush()) router.push(`/resume/${id}/download`);
    else setLeaving(false);
  }

  return (
    <div style={{ maxWidth: 1180, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div>
        <Link href={`/resume/${id}`} className="tlink" style={{ fontSize: 14 }}>Back to the score</Link>
        <h1 style={{ fontSize: 28 }}>Improve for this job</h1>
        <p className="muted">Nothing is added until you tick it. Tick new items only if they are true: interviewers ask about them.</p>
      </div>
      <Writer check={check} onRetry={() => api(`/resume/checks/${id}/retry`, { method: "POST" }).then(reload, reload)} />
      <div style={{ display: "flex", flexWrap: "wrap", gap: 16, alignItems: "flex-start" }}>
        <div style={{ flex: "1 1 440px", minWidth: 0, display: "flex", flexDirection: "column", gap: 16 }}>
          <Group title="Summary" items={of("summary")} choices={choices} change={change} />
          <Group title="Experience" items={inSection("experience")} choices={choices} change={change} />
          <Group title="Projects" items={inSection("projects")} choices={choices} change={change} />
          <Skills items={of("skill")} choices={choices} change={change} />
          <Project ideas={of("project")} choices={choices} change={change} />
          <Group title="Spelling and order" items={[...of("words"), ...of("order")]} choices={choices} change={change} />
        </div>
        <aside style={{ flex: "1 1 360px", minWidth: 0, display: "flex", flexDirection: "column", gap: 16 }}>
          <section className="card" aria-label="Match estimate with your ticks" style={{ padding: 24 }}>
            <div className="ink2" style={{ fontSize: 14 }}>Match estimate with your ticks</div>
            <div style={{ display: "flex", alignItems: "baseline", gap: 16, margin: "8px 0" }}>
              <span className="score" data-testid="score">{now}</span>
              <span className="muted num">was {before}</span>
            </div>
            <div className="bar"><div style={{ width: `${now}%` }} /></div>
            <p className="muted" style={{ fontSize: 13, marginTop: 8 }}>
              If every suggestion here were true and ticked, this resume would reach about {preview.ceiling} for this job.
              {preview.ceiling < 90 ? " The rest needs experience that editing cannot add." : ""}
            </p>
            <p role="status" style={{ fontSize: 14, marginTop: 8 }} className={missing ? "bad" : "ink2"}>
              {saving ? "Saving" : missing ? `Fill in ${missing} ${missing === 1 ? "blank" : "blanks"} before you can download.` : `${ticked} ${ticked === 1 ? "change" : "changes"} ticked.`}
            </p>
            {saveError && <p role="alert" className="bad" style={{ fontSize: 14 }}>{saveError}</p>}
            <button type="button" className="btn btn-primary" style={{ marginTop: 12 }} disabled={missing > 0 || saving || leaving} onClick={next}>Review and download</button>
          </section>
          <DocView doc={preview.doc} changed={preview.changed} />
        </aside>
      </div>
    </div>
  );
}
