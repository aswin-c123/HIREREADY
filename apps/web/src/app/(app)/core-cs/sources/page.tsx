import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = { title: "Question sources" };

export default function SourcesPage() {
  return (
    <div style={{ maxWidth: 720, margin: "0 auto", display: "flex", flexDirection: "column", gap: 16 }}>
      <div>
        <Link href="/core-cs" className="ink2" style={{ fontSize: 14 }}>Core CS</Link>
        <h1 style={{ fontSize: 28 }}>Question sources</h1>
      </div>
      <section className="card" style={{ padding: 24, display: "flex", flexDirection: "column", gap: 12, lineHeight: 1.6 }}>
        <p>The questions come from <strong>CS-Bench</strong>, a benchmark of computer science exam questions released for research. We did not write them. We use its English multiple-choice questions in operating systems, computer networks and computer organization.</p>
        <p>CS-Bench is licensed <strong>CC BY-NC 4.0</strong>, which allows non-commercial use only. HireReady uses it on that basis.</p>
        <p>The dataset was translated from Chinese university exams, so some wording is awkward. We cannot check answers automatically here, so we drop questions that refer to option letters (they break when options are shuffled), have damaged text or repeat another question. Only the dataset&apos;s reasoning questions come with an explanation. For the others you see the correct answer only.</p>
        <p>The background notes at the top of a topic are the opening paragraphs of English Wikipedia articles, quoted unchanged and licensed <strong>CC BY-SA 4.0</strong>. Each note links to its article.</p>
        <p>Found a mistake? Use <em>Report a problem</em> on any question. After several independent reports a question is hidden until someone reviews it.</p>
      </section>
    </div>
  );
}
