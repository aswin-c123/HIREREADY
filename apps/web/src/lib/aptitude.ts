export type Subject = { slug: string; name: string; is_live: boolean };
export type Topic = { slug: string; name: string; subject: string; question_count: number; answered: number; correct: number };
export type Overview = {
  subjects: Subject[];
  topics: Topic[];
  weak: { slug: string; name: string; answered: number; correct: number }[];
  recent_exams: { id: string; title: string; status: string; started_at: string; score: number; correct: number }[];
  score: { percent: number | null; answered: number };
};

export type Option = { index: number; text: string };

export function pct(correct: number, answered: number): number {
  return answered > 0 ? Math.round((correct * 100) / answered) : 0;
}

/** 14.5 -> "14.5", 14 -> "14", 13.75 -> "13.75" */
export function marks(n: number): string {
  return String(Math.round(n * 100) / 100);
}

export function clock(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const r = s % 60;
  const mm = String(m).padStart(2, "0");
  const ss = String(r).padStart(2, "0");
  return h > 0 ? `${h}:${mm}:${ss}` : `${mm}:${ss}`;
}

/** The device clock in ms. Kept in one place so components only read it from event handlers and effects. */
export function nowMs(): number {
  return Date.now();
}
