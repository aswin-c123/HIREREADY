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

/** One practice-and-exam module. Aptitude and Core CS share every screen; this is what differs. */
export type ModuleKey = "aptitude" | "core-cs";
export type ModuleCfg = {
  key: ModuleKey;
  label: string;
  /** URL prefix of the pages and of the API routes. */
  base: string;
  tagline: string;
  topicsHint: string;
  showDifficulty: boolean;
  /** Said under the home screen. */
  credit: string;
};
export const MODULES: Record<ModuleKey, ModuleCfg> = {
  aptitude: {
    key: "aptitude",
    label: "Aptitude",
    base: "/aptitude",
    tagline: "Practice by topic, then test yourself against the clock",
    topicsHint: "Pick a topic. Each question shows the worked solution after you answer.",
    showDifficulty: true,
    credit: "Questions come from open research datasets, checked against their answer formulas.",
  },
  "core-cs": {
    key: "core-cs",
    label: "Core CS",
    base: "/core-cs",
    tagline: "The theory interviewers ask after the coding round",
    topicsHint: "Open a topic for a short background note, then answer questions.",
    showDifficulty: false,
    credit: "Questions come from the CS-Bench dataset, for non-commercial use. Concept notes are from Wikipedia.",
  },
};

/** The module an exam belongs to, from the API's module name. */
export function moduleOfExam(apiModule: string | undefined): ModuleCfg {
  return apiModule === "corecs" ? MODULES["core-cs"] : MODULES.aptitude;
}

export type TopicNote = { text: string; source: string; url: string; license: string };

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
