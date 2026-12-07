"use client";

import { ApiError, authFetch, errorOf } from "./api";

export type Topic = { id: number; kind: string; title: string; source: string; grading: string; why: string; enabled: boolean; locked: boolean };
export type Progress = { index: number; total: number };
export type TurnView = { turn_id: string; question: string; kind: string; topic_title: string; finished: boolean; progress: Progress };
export type Line = { role: "interviewer" | "candidate"; text: string };
export type Requirement = { name: string; must_have: boolean; state: string; note: string };
export type Interview = {
  id: string; status: string; kind: string; mode: string; role: string; error: string;
  analysis: { role?: string; level?: string; level_source?: string; requirements?: Requirement[]; claims?: string[] } | null;
  topics: Topic[]; warnings: string[]; question_count: number; planned_seconds: number;
  created_at: string; started_at: string | null; ended_at: string | null;
  awaiting: "" | "answer" | "question"; current: TurnView | null; transcript: Line[]; progress: Progress; elapsed_seconds?: number;
};
export type Status = { interviewer: "ready" | "degraded" | "offline"; warm: boolean; voice: boolean; busy: boolean };
export type ListRow = { id: string; kind: string; mode: string; status: string; role: string; question_count: number; created_at: string; ended_at: string | null; overall: number | null };

export type Eval = {
  score: number | null; accuracy: number | null; communication: number | null;
  points: { point: string; covered: "yes" | "partial" | "no" }[];
  went_well: string[]; missing: string[]; feedback: string; better: string; flags: string[]; graded_by: string;
  stats: { words: number; fillers: number; wpm: number };
};
export type TopicReport = { id: number; title: string; kind: string; source: string; grading: string; qa: { kind: string; question: string; answer: string }[]; status: string; eval: Eval | null };
export type Report = {
  id: string; status: string; role: string; kind: string; mode: string; created_at: string; ended_at: string | null;
  topics: TopicReport[]; pending: number;
  report: null | {
    overall: number | null; accuracy: number | null; communication: number | null; pace_wpm: number | null; fillers: number;
    questions_asked: number; questions_graded: number; questions_ungraded: number; minutes: number; planned_minutes: number;
    by_topic: { name: string; score: number; kind: string }[];
    fit: { name: string; state: string; note: string; resume: string }[];
    next_steps: { text: string; label: string; href: string }[];
  };
};

/**
 * Sends one answer and streams the interviewer's reply. onSay gets the whole text so far each time, so a replaced
 * text (a template used after the model's words failed a check) simply replaces what was shown.
 */
export async function streamTurn(
  id: string, body: { turn_id: string; answer: string; answer_ms: number },
  onSay: (text: string) => void, signal?: AbortSignal,
): Promise<TurnView> {
  const res = await authFetch(`/interviews/${id}/turn`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal });
  if (!res.ok || !res.body) throw await errorOf(res);
  const reader = res.body.getReader();
  const dec = new TextDecoder();
  let buf = "";
  let done: TurnView | null = null;
  for (;;) {
    const { value, done: end } = await reader.read();
    if (value) buf += dec.decode(value, { stream: true });
    let cut: number;
    while ((cut = buf.indexOf("\n\n")) >= 0) {
      const block = buf.slice(0, cut);
      buf = buf.slice(cut + 2);
      const ev = /^event: (.+)$/m.exec(block)?.[1];
      const data = /^data: (.*)$/m.exec(block)?.[1];
      if (!ev || !data) continue;
      const j = JSON.parse(data);
      if (ev === "say") onSay(j.text as string);
      else if (ev === "done") done = j as TurnView;
      else if (ev === "error") throw new ApiError(502, "turn", (j.message as string) || "The interviewer had a problem");
    }
    if (end) break;
  }
  if (!done) throw new ApiError(502, "turn", "The reply was cut off. Send your answer again.");
  return done;
}

export async function uploadResume(file: File): Promise<{ text: string; pages: number; words: number; warnings: string[] }> {
  const fd = new FormData();
  fd.append("file", file);
  const res = await authFetch("/interviews/resume", { method: "POST", body: fd });
  if (!res.ok) throw await errorOf(res);
  return res.json();
}

export const KIND_LABEL: Record<string, string> = { technical: "Technical", hr: "HR", mixed: "Mixed" };
export const GRADING_LABEL: Record<string, string> = { reference: "Checked against a reference answer", ai: "AI judgement only", none: "Not graded" };
