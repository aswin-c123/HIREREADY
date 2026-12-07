"use client";

import { api, authFetch, errorOf } from "./api";

export type Line = { id: string; text: string };
export type Entry = { id: string; head: string[]; bullets: Line[] };
export type Section = { key: string; title: string; text?: string; groups?: { id: string; label: string; items: string[] }[]; entries?: Entry[] };
export type Doc = { name: string; contact: string[]; sections: Section[] };

export type Keyword = { name: string; category: string; required: boolean; state: "found" | "listed" | "missing" | "covered" };
export type Score = {
  total: number;
  parts: { name: string; got: number; of: number; note: string }[];
  keywords: Keyword[];
  checks: { name: string; ok: boolean; fix: string }[];
};
export type Advice = { title: string; text: string };

export type Suggestion = {
  id: string;
  type: "order" | "words" | "skill" | "bullet" | "project" | "summary" | "rewrite";
  kind: "same" | "new";
  section: string;
  text: string;
  old?: string;
  why?: string;
  keyword?: string;
  entry?: string;
  entry_label?: string;
  bullet?: string;
  blanks?: string[];
  options?: { id: string; label: string }[];
  // project ideas
  name?: string;
  about?: string;
  tech?: string[];
  bullets?: string[];
  steps?: string[];
  covers?: string[];
};

export type Choices = {
  on: Record<string, string[]>;
  entry: Record<string, string>;
  project: { id: string; mode: "built" | "wip"; values: string[] } | null;
  edits: Record<string, string>;
};

export type Preview = { doc: Doc; changed: string[]; missing_blanks: number; score: Score; advice: Advice[]; ceiling: number; text: string };

export type Check = {
  id: string;
  resume_id: string;
  resume_name: string;
  lost: number;
  role: string;
  jd_text: string;
  status: "writing" | "done" | "offline";
  progress: { done: number; total: number };
  original: { score: Score; advice: Advice[] };
  original_doc: Doc;
  suggestions: Suggestion[];
  choices: Partial<Choices> | null;
  preview: Preview;
};

export type Overview = {
  resumes: { id: string; name: string; created_at: string; has_file: boolean }[];
  checks: { id: string; resume_id: string; resume_name: string; role_title: string; score_original: number; score_now: number; status: string; created_at: string }[];
  writer: "ready" | "offline";
};

export type Saved = { id: string; name: string; doc: Doc; lost: number; warnings: string[] };

export function fullChoices(c: Partial<Choices> | null | undefined): Choices {
  return { on: c?.on ?? {}, entry: c?.entry ?? {}, project: c?.project ?? null, edits: c?.edits ?? {} };
}

export async function uploadFile(file: File): Promise<Saved> {
  const fd = new FormData();
  fd.append("file", file);
  const res = await authFetch("/resume/files", { method: "POST", body: fd });
  if (!res.ok) throw await errorOf(res);
  return res.json();
}

export const pasteText = (text: string) => api<Saved>("/resume/text", { method: "POST", body: JSON.stringify({ text }) });

/** Fetches a file with the session token and hands it to the browser's download. */
export async function saveFile(path: string, fallback: string): Promise<void> {
  const res = await authFetch(path);
  if (!res.ok) throw await errorOf(res);
  const name = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? fallback;
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 10_000);
}

/** One sentence about what the reader found, so a badly read file is noticed before it is scored. */
export function found(doc: Doc): string {
  const n = (key: string) => doc.sections.filter((s) => s.key === key).reduce((t, s) => t + (s.entries?.length ?? 0), 0);
  const skills = doc.sections.flatMap((s) => s.groups ?? []).reduce((t, g) => t + g.items.length, 0);
  const parts = [
    n("experience") ? `${n("experience")} in experience` : "no experience section",
    n("projects") ? `${n("projects")} project${n("projects") > 1 ? "s" : ""}` : "no projects section",
    skills ? `${skills} skills` : "no skills section",
    n("education") ? "education" : "no education section",
  ];
  return `Found: ${parts.join(", ")}.`;
}
