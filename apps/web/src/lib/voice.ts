"use client";

import { ApiError, token } from "./api";

/** Calls the speech service through the same origin (/voice), with the same signed token as the API. */
async function voiceFetch(path: string, init: RequestInit, signal?: AbortSignal): Promise<Response> {
  const t = await token();
  return fetch(`/voice${path}`, { ...init, signal, headers: { ...init.headers, Authorization: `Bearer ${t}` }, cache: "no-store" });
}

/** hint: words from the job and the resume (Postgres, Kubernetes), so the engine hears names right */
export async function speechToText(wav: Blob, hint = "", signal?: AbortSignal): Promise<string> {
  const fd = new FormData();
  fd.append("file", wav, "answer.wav");
  if (hint) fd.append("hint", hint);
  const res = await voiceFetch("/stt", { method: "POST", body: fd }, signal);
  if (!res.ok) throw new ApiError(res.status, "stt", "Could not turn your voice into text");
  return ((await res.json()) as { text: string }).text.trim();
}

export async function textToSpeech(text: string, signal?: AbortSignal): Promise<ArrayBuffer> {
  const res = await voiceFetch("/tts", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ text }) }, signal);
  if (!res.ok) throw new ApiError(res.status, "tts", "Could not make the speech");
  return res.arrayBuffer();
}

/**
 * Splits text into short spoken pieces. Every sentence is its own piece, so a short first sentence is heard at once.
 * A long sentence is cut at its commas, never leaving a piece of fewer than four words.
 */
export function clauses(text: string): string[] {
  const out: string[] = [];
  for (const sentence of text.split(/(?<=[.!?])\s+/).filter(Boolean)) {
    if (sentence.split(/\s+/).length <= 12) {
      out.push(sentence);
      continue;
    }
    let carry = "";
    for (const p of sentence.split(/(?<=[,;:—–])\s+/).filter(Boolean)) {
      const t = (carry + " " + p).trim();
      if (t.split(/\s+/).length < 4) carry = t;
      else {
        out.push(t);
        carry = "";
      }
    }
    if (carry) {
      if (out.length) out[out.length - 1] += " " + carry;
      else out.push(carry);
    }
  }
  return out;
}

function toWav(samples: Float32Array, rate: number): Blob {
  const b = new ArrayBuffer(44 + samples.length * 2);
  const v = new DataView(b);
  const s = (o: number, t: string) => [...t].forEach((c, i) => v.setUint8(o + i, c.charCodeAt(0)));
  s(0, "RIFF"); v.setUint32(4, 36 + samples.length * 2, true); s(8, "WAVEfmt ");
  v.setUint32(16, 16, true); v.setUint16(20, 1, true); v.setUint16(22, 1, true); v.setUint32(24, rate, true); v.setUint32(28, rate * 2, true);
  v.setUint16(32, 2, true); v.setUint16(34, 16, true); s(36, "data"); v.setUint32(40, samples.length * 2, true);
  for (let i = 0; i < samples.length; i++) v.setInt16(44 + i * 2, Math.max(-1, Math.min(1, samples[i])) * 32767, true);
  return new Blob([b], { type: "audio/wav" });
}

export type ListenerEvents = {
  /** the voice detector's confidence (0 to 1) for each 32 ms of sound, and whether it counts as speech */
  onLevel?: (level: number, speaking: boolean) => void;
  onSpeechStart: () => void;
  /** a pause inside the answer: this piece can be turned into text now, while the person keeps talking */
  onSegment: (wav: Blob) => void;
  /** a long silence after speech: the turn is over */
  onEnd: () => void;
};

type VadFrame = { isSpeech: number; notSpeech: number };
interface VadHandle {
  start(): Promise<void>;
  pause(): Promise<void>;
  destroy(): Promise<void>;
}
type VadNew = (options: Record<string, unknown>) => Promise<VadHandle>;
declare global {
  interface Window {
    vad?: { MicVAD: { new: VadNew } };
  }
}

const VAD_BASE = "/vad/";
let vadScripts: Promise<void> | null = null;
function loadScript(src: string): Promise<void> {
  return new Promise((ok, fail) => {
    const el = document.createElement("script");
    el.src = src;
    el.onload = () => ok();
    el.onerror = () => fail(new Error(`could not load ${src}`));
    document.head.appendChild(el);
  });
}
/** The ONNX runtime, then the voice detector. Loaded once, from our own origin. */
function loadVad(): Promise<void> {
  vadScripts ??= loadScript(VAD_BASE + "ort.wasm.min.js")
    .then(() => loadScript(VAD_BASE + "bundle.min.js"))
    .catch((e) => {
      vadScripts = null;
      throw e;
    });
  return vadScripts;
}

/**
 * Microphone with a trained voice detector (Silero VAD). It tells a human voice from keyboard clicks, fans and room
 * hum, which a plain volume gate cannot.
 *
 * The detector listens only when it should: not while a reply is being sent, not while the interviewer is talking
 * (its own voice leaks into the microphone) and for a moment after, and not while the person is typing.
 * Speech is cut into pieces at short pauses, so most of the answer is already text when the person stops.
 */
export class Listener {
  private ctx?: AudioContext;
  private stream?: MediaStream;
  private vad?: VadHandle;
  private running = false;
  private paused = true; // the room is busy (a reply is on its way)
  private muted = false; // the person is typing
  private playing = false; // the interviewer is talking
  private tail = false; // a moment after the interviewer stops, while the room still rings
  private tailTimer: ReturnType<typeof setTimeout> | null = null;
  private endTimer: ReturnType<typeof setTimeout> | null = null;
  private turnTimer: ReturnType<typeof setTimeout> | null = null;
  private inTurn = false;
  private flush = false; // the person pressed "I am done"
  private chain: Promise<void> = Promise.resolve();
  constructor(private ev: ListenerEvents, private pauseMs = 500, private endMs = 1100) {}

  async start(): Promise<void> {
    await loadVad();
    this.stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
    this.ctx = new AudioContext();
    await this.ctx.resume().catch(() => {});
    const stream = this.stream;
    this.vad = await window.vad!.MicVAD.new({
      model: "v5",
      audioContext: this.ctx,
      baseAssetPath: VAD_BASE,
      onnxWASMBasePath: VAD_BASE,
      startOnLoad: false,
      processorType: "AudioWorklet",
      // one microphone stream for the whole interview: pausing only disconnects it, it never asks again
      getStream: async () => stream,
      pauseStream: async () => {},
      resumeStream: async () => stream,
      ortConfig: (ort: { env: { wasm: { numThreads: number }; logLevel: string } }) => {
        ort.env.wasm.numThreads = 1;
        ort.env.logLevel = "error";
      },
      // a stricter bar than the default: clicks and hum score low, a voice scores high
      positiveSpeechThreshold: 0.6,
      negativeSpeechThreshold: 0.35,
      redemptionMs: this.pauseMs,
      preSpeechPadMs: 320,
      minSpeechMs: 250,
      submitUserSpeechOnPause: true,
      onFrameProcessed: (p: VadFrame) => this.ev.onLevel?.(p.isSpeech, p.isSpeech >= 0.6),
      onSpeechStart: () => this.clearEnd(),
      onSpeechRealStart: () => {
        this.clearEnd();
        if (!this.inTurn) {
          this.inTurn = true;
          this.turnTimer = setTimeout(() => this.endNow(), 150_000);
          this.ev.onSpeechStart();
        }
      },
      onVADMisfire: () => {
        // a click or a cough: not speech. If we were between pieces of an answer, the wait for the end carries on.
        if (this.inTurn) this.armEnd();
      },
      onSpeechEnd: (audio: Float32Array) => this.onSpeechEnd(audio),
    });
    this.paused = false;
    this.sync();
  }
  get audio(): AudioContext | undefined {
    return this.ctx;
  }
  /** hear nothing while paused, for example while the answer is being sent */
  setPaused(p: boolean) {
    this.paused = p;
    if (p) this.dropTurn();
    this.sync();
  }
  /** hear nothing while the person types: keyboard sounds are not an answer */
  setMuted(m: boolean) {
    this.muted = m;
    if (m) this.dropTurn();
    this.sync();
  }
  /** the interviewer is talking: the microphone stays closed, and for a moment after it stops */
  setPlaying(p: boolean) {
    this.playing = p;
    if (this.tailTimer) clearTimeout(this.tailTimer);
    if (p) {
      this.tail = true;
      this.dropTurn();
    } else this.tailTimer = setTimeout(() => { this.tail = false; this.sync(); }, 450);
    this.sync();
  }
  /** the person pressed "I am done": what was said so far is cut off and sent */
  endNow() {
    if (!this.inTurn || !this.running) return;
    this.flush = true;
    this.chain = this.chain.then(async () => {
      await this.vad?.pause(); // hands over the speech so far through onSpeechEnd
      this.running = false;
      this.endTurn();
      this.sync(); // keep listening unless the room is busy
    });
  }
  stop() {
    this.paused = true;
    this.clearEnd();
    if (this.turnTimer) clearTimeout(this.turnTimer);
    if (this.tailTimer) clearTimeout(this.tailTimer);
    const v = this.vad;
    this.vad = undefined;
    this.chain = this.chain.then(async () => {
      try {
        await v?.pause();
        await v?.destroy();
      } catch { /* already gone */ }
      this.stream?.getTracks().forEach((t) => t.stop());
      await this.ctx?.close().catch(() => {});
    });
  }

  private get want() {
    return !this.paused && !this.muted && !this.playing && !this.tail;
  }
  /** start or pause the detector, one change at a time, to match what the room allows now */
  private sync() {
    this.chain = this.chain.then(async () => {
      const v = this.vad;
      if (!v) return;
      if (this.want && !this.running) {
        this.running = true;
        await v.start();
      } else if (!this.want && this.running) {
        this.running = false;
        await v.pause();
      }
    });
  }
  /** forget a half-heard turn: what was caught while the room was not meant to listen is not an answer */
  private dropTurn() {
    this.clearEnd();
    if (this.turnTimer) clearTimeout(this.turnTimer);
    this.turnTimer = null;
    this.inTurn = false;
  }
  private clearEnd() {
    if (this.endTimer) clearTimeout(this.endTimer);
    this.endTimer = null;
  }
  private armEnd() {
    this.clearEnd();
    this.endTimer = setTimeout(() => this.endTurn(), Math.max(0, this.endMs - this.pauseMs));
  }
  private onSpeechEnd(audio: Float32Array) {
    // speech handed over because the detector was paused is only an answer when the person asked for it
    if (!this.flush && (!this.want || !this.inTurn)) return;
    this.ev.onSegment(toWav(audio, 16000));
    if (!this.flush) this.armEnd();
  }
  private endTurn() {
    this.clearEnd();
    if (this.turnTimer) clearTimeout(this.turnTimer);
    this.turnTimer = null;
    if (!this.inTurn) return;
    this.inTurn = false;
    this.flush = false;
    this.ev.onEnd();
  }
}

/** Plays spoken clips one after another, and can be cut off at once. */
export class Speaker {
  private queue: Promise<AudioBuffer | null>[] = [];
  private running = false;
  private src?: AudioBufferSourceNode;
  private abort = new AbortController();
  private gen = 0;
  onState?: (playing: boolean) => void;
  onFirstSound?: () => void;
  private first = true;
  constructor(private ctx: () => AudioContext | undefined) {}

  /** Starts making the sound now, plays it after the clips already queued. */
  say(text: string) {
    const c = this.ctx();
    if (!c) return;
    const signal = this.abort.signal;
    const t0 = performance.now();
    const trace = (k: string) => ((window.__ivTrace ??= [])).push(`${k} ${Math.round(performance.now() - t0)}ms: ${text.slice(0, 24)}`);
    this.queue.push(textToSpeech(text, signal).then((b) => { trace("tts"); return c.decodeAudioData(b).then((d) => { trace("decoded"); return d; }); }, () => null));
    void this.run();
  }
  /** A short sound that is already decoded: it plays after what is queued and does not count as the reply. */
  playBuffer(buf: AudioBuffer) {
    this.queue.push(Promise.resolve(buf));
    this.muteFirst = true;
    void this.run();
  }
  private muteFirst = false;
  async load(text: string): Promise<AudioBuffer | null> {
    const c = this.ctx();
    if (!c) return null;
    try {
      return await c.decodeAudioData(await textToSpeech(text));
    } catch {
      return null;
    }
  }
  private async run() {
    if (this.running) return;
    this.running = true;
    const g = this.gen;
    this.onState?.(true);
    while (this.queue.length && g === this.gen) {
      const buf = await this.queue.shift()!;
      const c = this.ctx();
      if (!buf || !c || g !== this.gen) continue;
      await new Promise<void>((done) => {
        const s = c.createBufferSource();
        s.buffer = buf;
        s.connect(c.destination);
        s.onended = () => done();
        this.src = s;
        if (this.muteFirst) this.muteFirst = false;
        else if (this.first) { this.first = false; this.onFirstSound?.(); }
        s.start();
      });
    }
    if (g === this.gen) { this.running = false; this.onState?.(false); }
  }
  /** resolves when everything queued has been played */
  async idle() { while (this.running) await new Promise((r) => setTimeout(r, 60)); }
  /** stop talking now, at once, and forget what was queued */
  stop() {
    this.gen++;
    this.abort.abort();
    this.abort = new AbortController();
    this.queue = [];
    try { this.src?.stop(); } catch { /* already stopped */ }
    this.running = false;
    this.first = true;
    this.onState?.(false);
  }
  markFirst() { this.first = true; }
}
