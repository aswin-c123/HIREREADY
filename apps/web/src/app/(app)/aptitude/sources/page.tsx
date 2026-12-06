import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = { title: "Question sources" };

export default function SourcesPage() {
  return (
    <div style={{ maxWidth: 720, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div>
        <Link href="/aptitude" className="ink2" style={{ fontSize: 14 }}>Aptitude</Link>
        <h1 style={{ fontSize: 28 }}>Question sources</h1>
      </div>
      <section className="card" style={{ padding: 24, display: "flex", flexDirection: "column", gap: 12, lineHeight: 1.6 }}>
        <p>The quantitative questions come from two open research datasets of exam-style word problems. We did not write them.</p>
        <p><strong>MathQA</strong> (Amini et al., 2019) supplies a step-by-step formula for each problem. We run that formula and keep a question only when it reproduces the marked answer and exactly one option matches.</p>
        <p><strong>AQuA-RAT</strong> (Ling et al., 2017, DeepMind, Apache License 2.0) supplies the clean question text, the options and the written solution you see after answering.</p>
        <p>A question is kept only when both datasets agree on the numbers, the options and the answer. We sort questions into topics automatically, so a few can sit in a neighbouring topic.</p>
        <p>Found a mistake? Use <em>Report a problem</em> on any question. After several independent reports a question is hidden until someone reviews it.</p>
      </section>
    </div>
  );
}
