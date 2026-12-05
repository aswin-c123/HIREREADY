import Link from "next/link";
import { auth } from "@/auth";
import { LogoMark } from "@/components/Logo";

const modules = [
  { num: "01", title: "Readiness dashboard", desc: "Every score in one place, with the weak areas to fix first", href: "/dashboard" },
  { num: "02", title: "Aptitude", desc: "Quant, logical and verbal, in topic practice and timed mock tests" },
  { num: "03", title: "Core CS", desc: "OS, DBMS, networks, OOPs and system design: notes, MCQs, mock exams" },
  { num: "04", title: "DSA roadmap", desc: "A topic graph of Python problems, solved only when hidden tests pass", href: "/dsa" },
  { num: "05", title: "1v1 arena", desc: "Live coding battles by rating, or a private room with a friend" },
  { num: "06", title: "ATS resume review", desc: "A match score against a job description, with fixes per section" },
  { num: "07", title: "Voice mock interview", desc: "Talk to an AI interviewer, then read a report for every answer" },
];

const steps = [
  { n: 1, title: "Sign up", desc: "Your dashboard starts at zero in every module" },
  { n: 2, title: "Calibrate your resume", desc: "Upload a resume and a target job description for an ATS score" },
  { n: 3, title: "Build foundations", desc: "Core CS notes, aptitude practice and timed exams" },
  { n: 4, title: "Master DSA", desc: "Climb the roadmap, then test your speed in the arena" },
  { n: 5, title: "Final interview", desc: "A voice mock interview, its report, then back to weak areas" },
];

const wrap = { maxWidth: 1200, margin: "0 auto" } as const;

export default async function Landing() {
  const signedIn = !!(await auth());
  const primary = signedIn ? { href: "/dashboard", label: "Open dashboard" } : { href: "/register", label: "Create account" };

  return (
    <div style={{ minHeight: "100vh", fontSize: 16, lineHeight: 1.55 }}>
      <header style={{ borderBottom: "1px solid var(--color-rule)" }}>
        <nav aria-label="Main" style={{ ...wrap, padding: "16px 32px", display: "flex", flexWrap: "wrap", alignItems: "center", gap: 24 }}>
          <Link href="/" style={{ display: "flex", alignItems: "center", gap: 8, fontSize: 18, fontWeight: 600 }}>
            <LogoMark size={22} />
            HireReady
          </Link>
          <div style={{ display: "flex", gap: 24, flex: 1, flexWrap: "wrap", fontSize: 15 }}>
            <a href="#modules" className="tlink">Modules</a>
            <a href="#flow" className="tlink">How it works</a>
          </div>
          {!signedIn && <Link href="/signin" className="tlink" style={{ fontSize: 15 }}>Sign in</Link>}
          <Link href={primary.href} className="btn btn-primary" style={{ minHeight: 36 }}>{primary.label}</Link>
        </nav>
      </header>

      <section style={{ ...wrap, padding: "96px 32px", display: "flex", flexWrap: "wrap", gap: 64, alignItems: "center" }}>
        <div style={{ flex: "1 1 440px", minWidth: 0 }}>
          <h1 style={{ fontSize: "clamp(40px, 6vw, 60px)", lineHeight: 1.04, letterSpacing: "-0.03em", maxWidth: "12ch" }}>
            Know exactly what to fix before placements
          </h1>
          <p className="ink2" style={{ fontSize: 19, lineHeight: 1.5, margin: "24px 0 32px", maxWidth: "34rem" }}>
            Practice every round, then let one readiness score pick your next session.
          </p>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 12 }}>
            <Link href={primary.href} className="btn btn-primary btn-lg">{primary.label}</Link>
            <Link href="/dsa" className="btn btn-lg">See the DSA roadmap</Link>
          </div>
        </div>

        <div className="card card-lg" role="img" aria-label="Sample readiness panel: a score of 72 out of 100 and an aptitude question answered on an answer sheet" style={{ flex: "1 1 460px", minWidth: 0, padding: 24 }}>
          <div style={{ display: "flex", alignItems: "flex-end", justifyContent: "space-between", gap: 16 }}>
            <div>
              <div className="ink2" style={{ fontSize: 14 }}>Readiness</div>
              <div className="num" style={{ fontSize: 48, fontWeight: 500, lineHeight: 1 }}>72<span className="muted" style={{ fontSize: 20 }}> / 100</span></div>
              <div className="ok" style={{ fontSize: 13, marginTop: 8 }}>+6 vs last week</div>
            </div>
            <svg width="200" height="64" viewBox="0 0 200 64" aria-hidden="true">
              <polyline points="4,52 30,48 56,50 82,38 108,34 134,28 160,22 186,12" style={{ fill: "none", stroke: "var(--color-ink-2)", strokeWidth: 1.5 }} />
              <circle cx="186" cy="12" r="4" style={{ fill: "var(--color-accent)" }} />
            </svg>
          </div>
          <div style={{ borderTop: "1px solid var(--color-rule)", margin: "20px 0 16px", paddingTop: 16 }}>
            <div style={{ fontWeight: 500 }}>Fix next: Time and work</div>
            <div className="muted" style={{ fontSize: 14 }}>52% accurate over your last 40 answers</div>
          </div>
          <div style={{ background: "var(--color-paper-3)", borderRadius: 8, padding: 16 }}>
            <div className="muted" style={{ fontSize: 13, marginBottom: 8 }}>Question 7 of 20</div>
            <p style={{ fontSize: 15, marginBottom: 12 }}>A finishes a job in 12 days, B in 18. Working together, how many days do they need?</p>
            <div style={{ display: "grid", gridTemplateColumns: "repeat(2, minmax(0, 1fr))", gap: 8, fontSize: 15 }}>
              {[["A", "7.2 days", true], ["B", "6.5 days"], ["C", "8 days"], ["D", "15 days"]].map(([k, v, on]) => (
                <div key={k as string} style={{ display: "flex", alignItems: "center", gap: 8 }}>
                  <span className={`bub bub-lg${on ? " on" : ""}`}>{k}</span>
                  <span>{v}</span>
                </div>
              ))}
            </div>
            <div className="ok" style={{ fontSize: 14, marginTop: 12 }}>Correct. Together they do 5/36 of the job a day, so 36/5 days.</div>
          </div>
        </div>
      </section>

      <section id="modules" style={{ ...wrap, padding: "64px 32px" }}>
        <h2 style={{ fontSize: 36, letterSpacing: "-0.02em", marginBottom: 32, maxWidth: "20ch" }}>Every round of a placement drive</h2>
        <ol style={{ listStyle: "none", margin: 0, padding: 0, borderTop: "1px solid var(--color-rule)" }}>
          {modules.map((m) => {
            const body = (
              <>
                <span className="mono muted num" style={{ fontSize: 14, width: 32 }}>{m.num}</span>
                <span style={{ fontSize: 20, fontWeight: 500, flex: "0 1 280px" }}>{m.title}</span>
                <span className="ink2" style={{ flex: "1 1 320px" }}>{m.desc}</span>
              </>
            );
            const style = { display: "flex", flexWrap: "wrap", alignItems: "baseline", gap: "8px 24px", padding: "20px 8px" } as const;
            return (
              <li key={m.num} style={{ borderBottom: "1px solid var(--color-rule)" }}>
                {m.href ? <Link href={m.href} className="row row-flat" style={style}>{body}</Link> : <div style={style}>{body}</div>}
              </li>
            );
          })}
        </ol>
      </section>

      <section id="flow" style={{ ...wrap, padding: "64px 32px" }}>
        <h2 style={{ fontSize: 36, letterSpacing: "-0.02em", marginBottom: 32 }}>From sign-up to the final interview</h2>
        <ol style={{ listStyle: "none", margin: 0, padding: 0, display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(200px, 1fr))", gap: 32 }}>
          {steps.map((s) => (
            <li key={s.n}>
              <span className="bub bub-xl">{s.n}</span>
              <h3 style={{ fontSize: 17, margin: "16px 0 8px" }}>{s.title}</h3>
              <p className="ink2" style={{ fontSize: 15 }}>{s.desc}</p>
            </li>
          ))}
        </ol>
      </section>

      <section style={{ ...wrap, padding: "64px 32px 96px" }}>
        <div style={{ borderTop: "1px solid var(--color-rule)", paddingTop: 48, display: "flex", flexWrap: "wrap", alignItems: "center", gap: 24 }}>
          <div style={{ flex: "1 1 400px" }}>
            <h2 style={{ fontSize: 36, letterSpacing: "-0.02em" }}>Your dashboard starts at zero</h2>
            <p className="ink2" style={{ marginTop: 8 }}>Sign up with your email to start.</p>
          </div>
          <Link href={primary.href} className="btn btn-primary btn-lg">{primary.label}</Link>
        </div>
      </section>

      <footer style={{ borderTop: "1px solid var(--color-rule)" }}>
        <div style={{ ...wrap, padding: "24px 32px", display: "flex", flexWrap: "wrap", alignItems: "center", gap: 24, fontSize: 14 }}>
          <span style={{ fontWeight: 600, flex: 1 }}>HireReady</span>
          <a href="#modules" className="tlink">Modules</a>
          <a href="#flow" className="tlink">How it works</a>
          {!signedIn && <Link href="/signin" className="tlink">Sign in</Link>}
          <span className="muted">© 2026 HireReady</span>
        </div>
      </footer>
    </div>
  );
}
