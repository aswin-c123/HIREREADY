"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { LoadError, Loading } from "@/components/States";
import { api, ApiError } from "@/lib/api";
import { type Interview, type Line, streamTurn, type TurnView } from "@/lib/interview";
import { clauses, Listener, Speaker, speechToText } from "@/lib/voice";

/** Names from the role, the job's requirements, the topics and the resume claims: technical words a speech engine mishears. */
function vocabulary(d: Interview): string {
  const words = new Set<string>();
  const add = (t: string, midSentenceOnly = false) =>
    t.split(/[\s,;:()/]+/).forEach((w, i) => {
      const x = w.replace(/^[^A-Za-z0-9+#]+|[^A-Za-z0-9+#]+$/g, "");
      if (x.length < 2 || x.length > 30) return;
      if (midSentenceOnly && (i === 0 || !/^[A-Z]|[0-9+#]/.test(x))) return;
      words.add(x);
    });
  add(d.role ?? "");
  d.analysis?.requirements?.forEach((r) => add(r.name));
  d.topics.filter((t) => t.enabled).forEach((t) => add(t.title));
  d.analysis?.claims?.forEach((c) => add(c, true));
  return [...words].join(" ").slice(0, 300);
}

const mmss = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;


export function Room({ id }: { id: string }) {
  const router = useRouter();
  const [iv, setIv] = useState<Interview | null>(null);
  const [loadErr, setLoadErr] = useState<ApiError | null>(null);
  const [lines, setLines] = useState<Line[]>([]);
  const [cur, setCur] = useState<TurnView | null>(null);
  const [live, setLive] = useState(""); // the interviewer's words while they arrive
  const [thinking, setThinking] = useState(false);
  const [draft, setDraft] = useState("");
  const [err, setErr] = useState("");
  const [canRetry, setCanRetry] = useState(false);
  const [secs, setSecs] = useState(0);
  const [confirmEnd, setConfirmEnd] = useState(false);
  // voice
  const [started, setStarted] = useState(false); // pressing "Start" is what lets the browser use the microphone and play sound
  const [micErr, setMicErr] = useState("");
  const [micOn, setMicOn] = useState(false);
  const [typing, setTyping] = useState(false);
  const [talking, setTalking] = useState(false); // the interviewer is speaking
  const [hearing, setHearing] = useState(false); // the person is speaking
  const [heard, setHeard] = useState(""); // what has been recognised so far
  const [level, setLevel] = useState(0);

  const began = useRef(0); // when the candidate started to answer this question
  const pending = useRef<{ turn_id: string; answer: string; answer_ms: number } | null>(null);
  const ctrl = useRef<AbortController | null>(null);
  const log = useRef<HTMLDivElement>(null);
  const listener = useRef<Listener | null>(null);
  const speaker = useRef<Speaker | null>(null);
  const segs = useRef<Promise<string>[]>([]);
  const spoken = useRef<{ list: string[] }>({ list: [] }); // the clauses already queued to be spoken
  const endedAt = useRef(0);
  const marks = useRef({ firstSay: 0, done: 0 });
  const acks = useRef<AudioBuffer[]>([]);
  const ackTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const curRef = useRef<TurnView | null>(null);
  const hintRef = useRef(""); // the job's own words, so the speech engine hears "Kubernetes" and not "communities"
  const sendRef = useRef<(b: { turn_id: string; answer: string; answer_ms: number }) => Promise<void>>(async () => {});

  const finish = useCallback(() => {
    listener.current?.stop();
    speaker.current?.stop();
    router.replace(`/interview/${id}`);
  }, [router, id]);

  // Say new words as they stream in: complete clauses go to the speaker at once, the last one waits for more words.
  const speakGrowing = useCallback((text: string, final: boolean) => {
    const sp = speaker.current;
    if (!sp) return;
    const parts = clauses(text);
    // a clause that ends a sentence is complete even if it is the latest one
    const lastDone = /[.!?]$/.test(text.trim());
    const take = final || lastDone ? parts : parts.slice(0, -1);
    const done = spoken.current.list;
    if (done.some((c, i) => take[i] !== c)) {
      // the words were replaced (a template line took over): start again from the new words
      sp.stop();
      done.length = 0;
    }
    for (const c of take.slice(done.length)) {
      if (ackTimer.current) {
        clearTimeout(ackTimer.current);
        ackTimer.current = null;
      }
      sp.say(c);
      done.push(c);
    }
  }, []);

  const send = useCallback(
    async (body: { turn_id: string; answer: string; answer_ms: number }) => {
      setErr("");
      setCanRetry(false);
      setThinking(true);
      setLive("");
      listener.current?.setPaused(true);
      pending.current = body;
      ctrl.current = new AbortController();
      spoken.current = { list: [] };
      speaker.current?.markFirst();
      try {
        const next = await streamTurn(
          id,
          body,
          (t) => {
            if (!marks.current.firstSay && endedAt.current) marks.current.firstSay = Math.round(performance.now() - endedAt.current);
            setLive(t);
            speakGrowing(t, false);
          },
          ctrl.current.signal,
        );
        if (endedAt.current) marks.current.done = Math.round(performance.now() - endedAt.current);
        speakGrowing(next.question, true);
        pending.current = null;
        setLines((l) => [...l, { role: "interviewer", text: next.question }]);
        setLive("");
        setThinking(false);
        if (next.finished) {
          await speaker.current?.idle();
          return finish();
        }
        setCur(next);
        curRef.current = next;
        setDraft("");
        setHeard("");
        began.current = 0;
        listener.current?.setPaused(false);
      } catch (e) {
        if ((e as Error).name === "AbortError") return;
        setThinking(false);
        setLive("");
        listener.current?.setPaused(false);
        if (e instanceof ApiError && (e.code === "not_active" || e.code === "stale")) return finish();
        setErr(e instanceof Error ? e.message : "The interviewer had a problem.");
        setCanRetry(true);
      }
    },
    [id, finish, speakGrowing],
  );
  useEffect(() => {
    sendRef.current = send;
  }, [send]);

  useEffect(() => {
    let alive = true;
    api<Interview>(`/interviews/${id}`)
      .then((d) => {
        if (!alive) return;
        if (d.status !== "active") return finish();
        setIv(d);
        hintRef.current = vocabulary(d);
        setLines(d.transcript);
        setCur(d.current);
        curRef.current = d.current;
        setSecs(d.elapsed_seconds ?? 0);
        // the answer was saved but the next question was not (a refresh or a crash): ask again with the same turn
        if (d.awaiting === "question" && d.current) void sendRef.current({ turn_id: d.current.turn_id, answer: "", answer_ms: 0 });
      })
      .catch((e) => alive && setLoadErr(e instanceof ApiError ? e : new ApiError(0, "network", "Could not reach the server")));
    return () => {
      alive = false;
      ctrl.current?.abort();
      listener.current?.stop();
      speaker.current?.stop();
    };
  }, [id, finish]);

  useEffect(() => {
    const t = setInterval(() => setSecs((s) => s + 1), 1000);
    return () => clearInterval(t);
  }, []);
  useEffect(() => {
    log.current?.scrollTo({ top: log.current.scrollHeight });
  }, [lines, live]);

  const isVoice = iv?.mode === "voice";

  // keyboard sounds are not an answer: while the person types, the microphone is closed
  useEffect(() => {
    listener.current?.setMuted(typing);
  }, [typing, started]);

  async function begin() {
    setMicErr("");
    const c = curRef.current;
    if (!c) return;
    const sp = new Speaker(() => listener.current?.audio);
    const l = new Listener({
      onLevel: (p, loud) => setLevel(loud ? p : 0),
      onSpeechStart: () => {
        setHearing(true);
        began.current = Date.now();
        setErr("");
      },
      onSegment: (wav) => {
        segs.current.push(
          speechToText(wav, hintRef.current).then((t) => {
            if (t) setHeard((h) => (h ? h + " " + t : t));
            return t;
          }, () => ""),
        );
      },
      onEnd: () => void endOfAnswer(),
    });
    sp.onState = (p) => {
      setTalking(p);
      l.setPlaying(p);
    };
    sp.onFirstSound = () => {
      if (endedAt.current) {
        const t = performance.now() - endedAt.current;
        (window.__ivTimings ??= []).push({ endOfSpeechToFirstSoundMs: Math.round(t), sttWaitMs: 0, firstSayMs: marks.current.firstSay, doneMs: marks.current.done });
        marks.current = { firstSay: 0, done: 0 };
        endedAt.current = 0;
      }
    };
    let micOk = true;
    try {
      await l.start();
    } catch {
      micOk = false;
      // no microphone, or permission refused: the interview carries on by typing
      setMicErr("The microphone is not available. Allow it in your browser, or type your answers instead.");
      setTyping(true);
    }
    listener.current = l;
    speaker.current = sp;
    setStarted(true);
    setMicOn(micOk);
    if (micOk) {
      speakGrowing(c.question, true);
      void Promise.all(["Mm-hm.", "Okay.", "I see."].map((t) => sp.load(t))).then((b) => {
        acks.current = b.filter((x): x is AudioBuffer => x !== null);
      });
    }
  }

  async function endOfAnswer() {
    const c = curRef.current;
    if (!c) return;
    setHearing(false);
    endedAt.current = performance.now();
    const waitFrom = performance.now();
    const text = (await Promise.all(segs.current)).join(" ").replace(/\s+/g, " ").trim();
    segs.current = [];
    const waited = Math.round(performance.now() - waitFrom);
    if (!text || text.split(" ").length < 2) {
      endedAt.current = 0;
      setErr("I did not catch that. Say it again, or type your answer.");
      return;
    }
    const ms = began.current ? Date.now() - began.current : 0;
    setHeard(text);
    setLines((l) => [...l, { role: "candidate", text }]);
    if (window.__ivTimings) window.__ivTimings.push({ endOfSpeechToFirstSoundMs: -1, sttWaitMs: waited });
    else window.__ivTimings = [{ endOfSpeechToFirstSoundMs: -1, sttWaitMs: waited }];
    // if the reply is not ready quickly, a short "mm-hm" fills the pause, as a person would
    if (acks.current.length) {
      ackTimer.current = setTimeout(() => {
        ackTimer.current = null;
        speaker.current?.playBuffer(acks.current[Math.floor(Math.random() * acks.current.length)]);
      }, 700);
    }
    void sendRef.current({ turn_id: c.turn_id, answer: text, answer_ms: ms });
  }

  if (loadErr)
    return (
      <div style={{ padding: 32 }}>
        <LoadError message={loadErr.message} onRetry={() => location.reload()} />
      </div>
    );
  if (!iv || !cur)
    return (
      <div style={{ padding: 32 }}>
        <Loading label="Opening your interview" />
      </div>
    );

  function submit(e?: React.FormEvent) {
    e?.preventDefault();
    const text = draft.trim();
    if (!cur || thinking || !text) return;
    speaker.current?.stop();
    const ms = began.current ? Date.now() - began.current : 0;
    setLines((l) => [...l, { role: "candidate", text }]);
    void send({ turn_id: cur.turn_id, answer: text, answer_ms: ms });
  }

  async function end() {
    ctrl.current?.abort();
    try {
      await api(`/interviews/${id}/end`, { method: "POST" });
    } catch {
      /* the report page shows the state */
    }
    finish();
  }

  const planned = iv.planned_seconds;
  const total = cur.progress.total;
  const needStart = isVoice && !started;
  const showType = !isVoice || typing;
  const state = thinking ? "Thinking" : talking ? "Speaking" : hearing ? "Listening to you" : "Your turn";

  return (
    <div style={{ minHeight: "100vh", display: "flex", flexDirection: "column", background: "var(--color-paper)" }}>
      <header style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: "8px 24px", padding: "12px 24px", borderBottom: "1px solid var(--color-rule)" }}>
        <Link href="/interview" className="tlink" style={{ fontWeight: 600 }}>
          HireReady
        </Link>
        <span className="ink2" style={{ flex: 1, minWidth: 0, overflowWrap: "anywhere" }}>
          {iv.role}
        </span>
        <span className="num mono ink2" aria-label="Time used">
          {mmss(secs)}
          {planned ? ` of about ${Math.round(planned / 60)} min` : ""}
        </span>
        <span style={{ display: "flex", gap: 6, alignItems: "center" }} role="img" aria-label={`Question ${cur.progress.index} of ${total}`}>
          {Array.from({ length: total }, (_, i) => (
            <span key={i} className={`bub ${i + 1 < cur.progress.index ? "on" : i + 1 === cur.progress.index ? "now" : ""}`} />
          ))}
        </span>
        {confirmEnd ? (
          <span style={{ display: "flex", gap: 8, alignItems: "center" }}>
            <span className="ink2">End now and get your report?</span>
            <button type="button" className="btn" onClick={end}>
              Yes, end
            </button>
            <button type="button" className="btn" onClick={() => setConfirmEnd(false)}>
              Keep going
            </button>
          </span>
        ) : (
          <button type="button" className="btn" onClick={() => setConfirmEnd(true)}>
            End interview
          </button>
        )}
      </header>

      <main style={{ flex: 1, display: "flex", flexDirection: "column", alignItems: "center", gap: 16, padding: 24, minHeight: 0 }}>
        {needStart ? (
          <section className="card card-lg" style={{ width: "100%", maxWidth: 860, padding: 32, display: "flex", flexDirection: "column", gap: 16, alignItems: "flex-start" }}>
            <h1 style={{ fontSize: 24 }}>Ready when you are</h1>
            <p className="ink2">The interviewer will speak and listen. Your browser will ask to use the microphone. Find a quiet spot, and speak as you would in a real interview.</p>
            <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
              <button type="button" className="btn btn-primary btn-lg" onClick={begin}>
                Start with voice
              </button>
              <button
                type="button"
                className="btn btn-lg"
                onClick={() => {
                  setStarted(true);
                  setTyping(true);
                }}
              >
                Type my answers
              </button>
            </div>
          </section>
        ) : (
          <>
            <section className="card card-lg" aria-live="polite" aria-label="The interviewer" style={{ width: "100%", maxWidth: 860, padding: 24 }}>
              <div style={{ display: "flex", alignItems: "center", gap: 12, marginBottom: 8 }}>
                <span
                  aria-hidden="true"
                  style={{
                    width: 14,
                    height: 14,
                    borderRadius: "50%",
                    border: "2px solid var(--color-accent)",
                    background: talking ? "var(--color-accent)" : "transparent",
                    transform: `scale(${1 + (hearing ? level * 0.6 : 0)})`,
                    transition: "transform 80ms linear",
                    flex: "none",
                  }}
                />
                <p className="muted" style={{ fontSize: 14 }}>
                  {cur.kind === "follow_up" ? "Follow-up" : cur.kind === "clarify" ? "One more try" : cur.topic_title}
                  {isVoice ? `, ${state.toLowerCase()}` : ""}
                </p>
              </div>
              <p style={{ fontSize: 20, lineHeight: 1.45 }}>{thinking ? live || "Thinking" : cur.question}</p>
              {thinking && !live && <span className="spinner" aria-hidden="true" style={{ marginTop: 12, display: "inline-block" }} />}
            </section>

            {isVoice && !typing && (
              <section className="card" style={{ width: "100%", maxWidth: 860, padding: 16, display: "flex", flexDirection: "column", gap: 8 }} aria-label="What I heard" aria-live="polite">
                <p className="muted" style={{ fontSize: 14 }}>
                  {hearing ? "Listening. Pause when you are done." : "What I heard"}
                </p>
                <p className="ink2" style={{ minHeight: 24, overflowWrap: "anywhere" }}>{heard || (thinking ? "" : "Start speaking when you are ready.")}</p>
                <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
                  <button type="button" className="btn" disabled={!hearing || thinking} onClick={() => listener.current?.endNow()}>
                    I am done
                  </button>
                  <button type="button" className="btn" onClick={() => setTyping(true)}>
                    Type instead
                  </button>
                  {talking && (
                    <button type="button" className="btn" onClick={() => speaker.current?.stop()}>
                      Stop the voice
                    </button>
                  )}
                </div>
              </section>
            )}

            <div ref={log} className="card" tabIndex={0} aria-label="Conversation so far" style={{ width: "100%", maxWidth: 860, flex: "1 1 120px", minHeight: 120, maxHeight: "34vh", overflowY: "auto", padding: 16, display: "flex", flexDirection: "column", gap: 12 }}>
              {lines.slice(0, thinking ? undefined : -1).map((l, i) => (
                <p key={i} className={l.role === "interviewer" ? "ink2" : ""} style={{ overflowWrap: "anywhere" }}>
                  <span className="muted">{l.role === "interviewer" ? "Interviewer: " : "You: "}</span>
                  {l.text}
                </p>
              ))}
            </div>

            {showType && (
              <form onSubmit={submit} style={{ width: "100%", maxWidth: 860, display: "flex", flexDirection: "column", gap: 8 }}>
                <label htmlFor="ans" className="ink2" style={{ fontSize: 14 }}>
                  Your answer
                </label>
                <textarea
                  id="ans"
                  className="input"
                  style={{ minHeight: 120 }}
                  value={draft}
                  disabled={thinking}
                  onChange={(e) => {
                    if (!began.current) began.current = Date.now();
                    setDraft(e.target.value);
                  }}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) submit();
                  }}
                  placeholder="Type your answer as you would say it"
                  maxLength={6000}
                />
                <div style={{ display: "flex", gap: 12, alignItems: "center", flexWrap: "wrap" }}>
                  <button type="submit" className="btn btn-primary btn-lg" disabled={thinking || !draft.trim()}>
                    {thinking ? "Waiting for the interviewer" : "Send answer"}
                  </button>
                  <span className="muted" style={{ fontSize: 14 }}>
                    Ctrl and Enter also sends.
                  </span>
                  {isVoice && micOn && (
                    <button type="button" className="btn" onClick={() => setTyping(false)}>
                      Use voice again
                    </button>
                  )}
                </div>
              </form>
            )}
            {micErr && (
              <p role="alert" className="bad" style={{ width: "100%", maxWidth: 860 }}>
                {micErr}
              </p>
            )}
            {err && (
              <div role="alert" className="bad" style={{ width: "100%", maxWidth: 860, display: "flex", flexWrap: "wrap", gap: 12, alignItems: "center" }}>
                <span>{err}</span>
                {canRetry && (
                  <button type="button" className="btn" onClick={() => pending.current && void send(pending.current)}>
                    Try again
                  </button>
                )}
              </div>
            )}
          </>
        )}
      </main>
    </div>
  );
}
