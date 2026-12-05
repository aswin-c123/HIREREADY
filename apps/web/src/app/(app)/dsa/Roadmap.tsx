"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { difficultyLabel } from "@/lib/format";
import { useApi } from "@/lib/useApi";

type Topic = { slug: string; name: string; x: number; y: number; solved: number; total: number };
type RoadmapData = { topics: Topic[]; edges: { from: string; to: string }[]; solved: number; total: number };
type Problem = { slug: string; title: string; difficulty: string; solved: boolean; attempted: boolean };

const W = 170;
const H = 64;

export function Roadmap({ initialTopic }: { initialTopic?: string }) {
  const { data, error, reload } = useApi<RoadmapData>("/dsa/roadmap");
  const [picked, setPicked] = useState<string | undefined>(initialTopic);

  const view = useMemo(() => {
    if (!data) return null;
    const bySlug = new Map(data.topics.map((t) => [t.slug, t]));
    const fallback = data.topics.find((t) => t.total > 0 && t.solved < t.total) ?? data.topics[0];
    const sel = (picked && bySlug.get(picked)) || fallback;
    const width = Math.max(...data.topics.map((t) => t.x)) + W;
    const height = Math.max(...data.topics.map((t) => t.y)) + H;
    const edges = data.edges.flatMap((e) => {
      const a = bySlug.get(e.from);
      const b = bySlug.get(e.to);
      if (!a || !b) return [];
      const x1 = a.x + W / 2, y1 = a.y + H, x2 = b.x + W / 2, y2 = b.y, my = (y1 + y2) / 2;
      const done = a.total > 0 && a.solved === a.total;
      return [{ key: `${e.from}-${e.to}`, d: `M${x1} ${y1} C${x1} ${my} ${x2} ${my} ${x2} ${y2}`, done }];
    });
    const pre = sel ? data.edges.filter((e) => e.to === sel.slug).map((e) => bySlug.get(e.from)?.name ?? e.from) : [];
    return { sel, width, height, edges, pre };
  }, [data, picked]);

  if (error) return <Wrap><LoadError message={error.message} onRetry={reload} /></Wrap>;
  if (!data || !view) return <Wrap><Loading label="Loading the roadmap" /></Wrap>;
  if (data.topics.length === 0) return <Wrap><p className="ink2">No topics yet. Import content with the seed command.</p></Wrap>;
  const { sel } = view;

  return (
    <Wrap>
      <div style={{ display: "flex", flexWrap: "wrap", alignItems: "flex-end", gap: "16px 24px", marginBottom: 24 }}>
        <div style={{ flex: "1 1 320px" }}>
          <h1 style={{ fontSize: 28 }}>DSA roadmap</h1>
          <p className="muted">Pick a topic to see its problems. A problem is solved when every hidden test passes</p>
        </div>
        <div className="ink2" style={{ fontSize: 14 }}>
          Solved <span className="num" style={{ fontSize: 24, fontWeight: 500, color: "var(--color-ink)" }}>{data.solved}</span> of {data.total}
        </div>
      </div>
      <div style={{ display: "flex", flexWrap: "wrap", gap: 16, alignItems: "flex-start" }}>
        <div className="card" style={{ flex: "3 1 848px", minWidth: 0, overflowX: "auto", padding: 24 }}>
          <div style={{ position: "relative", width: view.width, height: view.height, margin: "0 auto" }}>
            <svg width={view.width} height={view.height} style={{ position: "absolute", inset: 0 }} aria-hidden="true">
              {view.edges.map((e) => <path key={e.key} className={e.done ? "edge done" : "edge"} d={e.d} />)}
            </svg>
            {data.topics.map((t) => {
              const done = t.total > 0 && t.solved === t.total;
              return (
                <button
                  key={t.slug}
                  type="button"
                  className={done ? "node done" : "node"}
                  aria-pressed={t.slug === sel.slug}
                  aria-label={`${t.name}, ${t.solved} of ${t.total} solved`}
                  onClick={() => {
                    setPicked(t.slug);
                    window.history.replaceState(null, "", `/dsa?topic=${t.slug}`);
                  }}
                  style={{ left: t.x, top: t.y }}
                >
                  <span style={{ display: "block", fontWeight: 500, fontSize: 14 }}>{t.name}</span>
                  <span style={{ display: "flex", gap: 3, marginTop: 10 }}>
                    {t.total === 0 ? (
                      <span className="muted" style={{ fontSize: 12, lineHeight: "6px" }}>no problems yet</span>
                    ) : (
                      Array.from({ length: t.total }, (_, i) => <span key={i} className={i < t.solved ? "nb on" : "nb"} />)
                    )}
                  </span>
                </button>
              );
            })}
          </div>
        </div>
        <TopicPanel key={sel.slug} topic={sel} pre={view.pre} />
      </div>
    </Wrap>
  );
}

function TopicPanel({ topic, pre }: { topic: Topic; pre: string[] }) {
  const { data, error, reload } = useApi<{ problems: Problem[] }>(`/dsa/topics/${topic.slug}/problems`);
  return (
    <section className="card" aria-live="polite" style={{ flex: "1 1 320px", padding: 24 }}>
      <h2 style={{ fontSize: 20 }}>{topic.name}</h2>
      <p className="muted" style={{ fontSize: 14, margin: "4px 0 16px" }}>
        {topic.solved} of {topic.total} solved. {pre.length ? `Before this: ${pre.join(" and ")}` : "Start here"}
      </p>
      {error ? (
        <LoadError message={error.message} onRetry={reload} />
      ) : !data ? (
        <Loading label="Loading problems" />
      ) : data.problems.length === 0 ? (
        <p className="ink2" style={{ fontSize: 14 }}>Problems for this topic are on the way.</p>
      ) : (
        <ul style={{ listStyle: "none", margin: 0, padding: 0 }}>
          {data.problems.map((p) => (
            <li key={p.slug} style={{ borderTop: "1px solid var(--color-rule)" }}>
              <Link href={`/problems/${p.slug}`} className="row" style={{ display: "flex", alignItems: "center", gap: 12, padding: "12px 8px" }}>
                <span className={p.solved ? "bub on" : p.attempted ? "bub now" : "bub"} role="img" aria-label={p.solved ? "Solved" : p.attempted ? "Attempted" : "Not started"} />
                <span style={{ flex: 1 }}>{p.title}</span>
                <span className="muted" style={{ fontSize: 13 }}>{difficultyLabel[p.difficulty] ?? p.difficulty}</span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Wrap({ children }: { children: React.ReactNode }) {
  return <div style={{ maxWidth: 1240, margin: "0 auto" }}>{children}</div>;
}
