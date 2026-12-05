export function ago(iso: string): string {
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return "now";
  if (s < 3600) return `${Math.floor(s / 60)} min`;
  if (s < 86400) return `${Math.floor(s / 3600)} h`;
  const d = Math.floor(s / 86400);
  return d === 1 ? "1 d" : `${d} d`;
}

export const verdictLabel: Record<string, string> = {
  accepted: "Accepted",
  wrong_answer: "Wrong answer",
  tle: "Time limit",
  mle: "Memory limit",
  runtime_error: "Runtime error",
  compile_error: "Compile error",
  internal_error: "Judge error",
};

export const difficultyLabel: Record<string, string> = { easy: "Easy", medium: "Medium", hard: "Hard" };

export function longDate(iso: string): string {
  const d = new Date(iso + "T00:00:00");
  return d.toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
}

export function shortDate(iso: string): string {
  return new Date(iso + "T00:00:00").toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}
