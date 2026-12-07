"use client";

import Link from "next/link";
import { LoadError, Loading } from "@/components/States";
import { ago, longDate, shortDate, verdictLabel } from "@/lib/format";
import { useApi } from "@/lib/useApi";

type Day = { date: string; active: boolean; count: number; today?: boolean; future?: boolean };
type Data = {
  user: { name: string };
  today: string;
  streak: { current: number; longest: number; week: Day[] };
  readiness: { score: number | null; basis: string[]; change: number | null };
  trend: { week: string; score: number }[];
  modules: { key: string; label: string; status: string; value?: string; sub?: string; href: string }[];
  weak_areas: { topic: string; pct: number; display: string; meta: string; href: string }[];
  continue: { slug: string; title: string; topic_name: string; has_draft: boolean }[];
  recent: { id: string; status: string; passed: number; total: number; created_at: string; slug: string; title: string }[];
  activity: Day[];
  active_days: number;
};

const bubFor = (d: Day) => (d.today ? (d.active ? "bub on now" : "bub now") : d.active ? "bub on" : "bub");

export function Dashboard() {
  const { data, error, reload } = useApi<Data>("/dashboard");
  if (error) return <Wrap><LoadError message={error.message} onRetry={reload} /></Wrap>;
  if (!data) return <Wrap><Loading label="Loading your dashboard" /></Wrap>;

  const { readiness: r, streak } = data;
  const pts = data.trend.map((t, i) => [Math.round(8 + i * (624 / 7)), Math.round(190 - (t.score / 100) * 180)]);
  const last = pts[pts.length - 1];
  const weekActive = streak.week.filter((d) => d.active).length;
  const dsaHref = data.continue[0] ? `/problems/${data.continue[0].slug}` : "/dsa";

  return (
    <Wrap>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "16px 24px", marginBottom: 8 }}>
        <div style={{ flex: "1 1 260px" }}>
          <h1 style={{ fontSize: 28 }}>Dashboard</h1>
          <p className="muted">{longDate(data.today)}</p>
        </div>
        <div>
          <div style={{ display: "flex", gap: 6 }} role="img" aria-label={`Active on ${weekActive} of the 7 days this week`}>
            {streak.week.map((d) => <span key={d.date} className={bubFor(d)} />)}
          </div>
          <div className="ink2 num" style={{ fontSize: 13, marginTop: 4 }}>
            {streak.current === 1 ? "1 day streak" : `${streak.current} day streak`}, best {streak.longest}
          </div>
        </div>
        <Link href={dsaHref} className="btn btn-primary">{data.continue[0] ? "Continue practice" : "Start DSA practice"}</Link>
      </div>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 16 }}>
        <section className="card" style={{ flex: "2 1 560px", minWidth: 0, padding: 24 }}>
          <div style={{ display: "flex", flexWrap: "wrap", alignItems: "flex-end", gap: 16, marginBottom: 16 }}>
            <div style={{ flex: 1 }}>
              <h2 className="ink2" style={{ fontSize: 15, fontWeight: 400 }}>Readiness</h2>
              {r.score === null ? (
                <div className="num muted" style={{ fontSize: 40, fontWeight: 500, lineHeight: 1.1 }}>
                  0<span style={{ fontSize: 18 }}> / 100</span>
                </div>
              ) : (
                <div className="num" style={{ fontSize: 40, fontWeight: 500, lineHeight: 1.1 }}>
                  {r.score}<span className="muted" style={{ fontSize: 18 }}> / 100</span>
                </div>
              )}
            </div>
            {r.change !== null && (
              <div className={`num ${r.change > 0 ? "ok" : r.change < 0 ? "bad" : "muted"}`} style={{ fontSize: 14 }}>
                {r.change > 0 ? "+" : ""}{r.change} vs last week
              </div>
            )}
          </div>
          {r.score === null ? (
            <p className="ink2" style={{ padding: "48px 0", textAlign: "center" }}>
              Solve your first problem to start the score.
            </p>
          ) : (
            <>
              <svg viewBox="0 0 640 200" role="img" aria-label={`Readiness by week, from ${data.trend[0].score} to ${r.score} this week`} style={{ width: "100%", height: "auto" }}>
                <path d="M0 20H640M0 80H640M0 140H640M0 196H640" style={{ stroke: "var(--color-rule)", strokeWidth: 1 }} />
                <polyline points={pts.map((p) => p.join(",")).join(" ")} style={{ fill: "none", stroke: "var(--color-ink-2)", strokeWidth: 2, strokeLinejoin: "round" }} />
                <circle cx={last[0]} cy={last[1]} r="5" style={{ fill: "var(--color-accent)" }} />
              </svg>
              <div className="mono muted num" style={{ display: "flex", justifyContent: "space-between", fontSize: 12, marginTop: 8 }}>
                {data.trend.map((t) => <span key={t.week}>{shortDate(t.week)}</span>)}
              </div>
            </>
          )}
          <p className="muted" style={{ fontSize: 13, marginTop: 12 }}>
            {r.basis.length ? `Based on ${r.basis.join(", ")} so far. Other modules join the score as you use them.` : "Every module you use adds to this score."}
          </p>
        </section>

        <section className="card" style={{ flex: "1 1 320px", padding: 24 }}>
          <h2 style={{ fontSize: 17 }}>Fix next</h2>
          <p className="muted" style={{ fontSize: 14, marginBottom: 12 }}>Lowest acceptance across your topics</p>
          {data.weak_areas.length === 0 ? (
            <p className="ink2" style={{ fontSize: 14 }}>Nothing to fix yet. A topic shows up here after two or more submissions in it.</p>
          ) : (
            data.weak_areas.map((w) => (
              <Link key={w.href} href={w.href} className="row" style={{ display: "block", padding: "12px 8px" }}>
                <div style={{ display: "flex", justifyContent: "space-between", gap: 8 }}>
                  <span style={{ fontWeight: 500 }}>{w.topic}</span>
                  <span className="num">{w.display}</span>
                </div>
                <div className="bar" style={{ margin: "8px 0 4px" }}><div style={{ width: `${w.pct}%` }} /></div>
                <div className="muted" style={{ fontSize: 13 }}>{w.meta}</div>
              </Link>
            ))
          )}
        </section>
      </div>

      <section className="card" aria-label="Module scores" style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(170px, 1fr))", overflow: "hidden" }}>
        {data.modules.map((m) => {
          const body = (
            <>
              <div className="ink2" style={{ fontSize: 14 }}>{m.label}</div>
              <div className={`num ${m.status === "active" ? "" : "muted"}`} style={{ fontSize: m.status === "active" ? 28 : 20, fontWeight: 500, margin: "4px 0", minHeight: 42, display: "flex", alignItems: "center" }}>
                {m.status === "active" ? m.value : "Not started"}
              </div>
              <div className="muted" style={{ fontSize: 13 }}>{m.status === "active" ? m.sub : m.key === "arena" ? "Opens in a later release" : "Nothing yet"}</div>
            </>
          );
          const style = { display: "block", padding: 20, borderRight: "1px solid var(--color-rule)" } as const;
          return m.status === "active" ? (
            <Link key={m.key} href={m.href} className="row row-flat" style={style}>{body}</Link>
          ) : (
            <div key={m.key} style={style}>{body}</div>
          );
        })}
      </section>

      <div style={{ display: "flex", flexWrap: "wrap", gap: 16 }}>
        <section className="card" style={{ flex: "1 1 320px", padding: 24 }}>
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>Continue</h2>
          {data.continue.length === 0 ? (
            <p className="ink2" style={{ fontSize: 14 }}>
              Problems you start show up here. <Link href="/dsa" className="tlink" style={{ textDecoration: "underline" }}>Open the roadmap</Link>
            </p>
          ) : (
            data.continue.map((c) => (
              <Link key={c.slug} href={`/problems/${c.slug}`} className="row" style={{ display: "flex", alignItems: "center", gap: 12, padding: "12px 8px" }}>
                <div style={{ flex: 1 }}>
                  <div style={{ fontWeight: 500 }}>{c.title}</div>
                  <div className="muted" style={{ fontSize: 13 }}>DSA, {c.topic_name.toLowerCase()}. {c.has_draft ? "Draft saved" : "Started"}</div>
                </div>
                <span className="ink2" style={{ fontSize: 14 }}>Resume</span>
              </Link>
            ))
          )}
        </section>
        <section className="card" style={{ flex: "1.4 1 420px", padding: 24, minWidth: 0 }}>
          <h2 style={{ fontSize: 17, marginBottom: 12 }}>Recent</h2>
          {data.recent.length === 0 ? (
            <p className="ink2" style={{ fontSize: 14 }}>Your submissions show up here.</p>
          ) : (
            <div style={{ overflowX: "auto" }}>
              <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 14 }}>
                <thead>
                  <tr className="muted" style={{ textAlign: "left" }}>
                    <th style={{ fontWeight: 400, padding: 8 }}>Activity</th>
                    <th style={{ fontWeight: 400, padding: 8 }}>Result</th>
                    <th style={{ fontWeight: 400, padding: 8, textAlign: "right" }}>When</th>
                  </tr>
                </thead>
                <tbody>
                  {data.recent.map((a) => (
                    <tr key={a.id} style={{ borderTop: "1px solid var(--color-rule)" }}>
                      <td style={{ padding: "10px 8px" }}>
                        <Link href={`/problems/${a.slug}`} className="tlink" style={{ color: "var(--color-ink)" }}>{a.title}</Link>
                      </td>
                      <td className={a.status === "accepted" ? "ok" : "bad"} style={{ padding: "10px 8px" }}>
                        {verdictLabel[a.status] ?? a.status}, {a.passed} of {a.total}
                      </td>
                      <td className="muted num" style={{ padding: "10px 8px", textAlign: "right" }}>{ago(a.created_at)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>

      <section className="card" style={{ padding: 24, minWidth: 0 }}>
        <div style={{ display: "flex", flexWrap: "wrap", justifyContent: "space-between", gap: 8, marginBottom: 16 }}>
          <h2 style={{ fontSize: 17 }}>Activity</h2>
          <span className="muted num" style={{ fontSize: 14 }}>
            {data.active_days === 1 ? "1 active day" : `${data.active_days} active days`} in the last 26 weeks
          </span>
        </div>
        <div style={{ overflowX: "auto" }}>
          <div role="img" aria-label="Active days over the last 26 weeks, one bubble per day, filled when you practised" style={{ display: "grid", gridAutoFlow: "column", gridTemplateRows: "repeat(7, 12px)", gridAutoColumns: "12px", gap: 6 }}>
            {data.activity.map((d) => (
              <span key={d.date} className={bubFor(d)} title={d.future ? undefined : `${d.date}: ${d.count} ${d.count === 1 ? "action" : "actions"}`} style={d.future ? { opacity: 0.35 } : undefined} />
            ))}
          </div>
        </div>
      </section>
    </Wrap>
  );
}

function Wrap({ children }: { children: React.ReactNode }) {
  return <div style={{ maxWidth: 1200, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>{children}</div>;
}
