"use client";

import { ApiError, token } from "./api";

/** Calls the speech service through the same origin (/voice), with the same signed token as the API. */
async function voiceFetch(path: string, init: RequestInit, signal?: AbortSignal): Promise<Response> {
  const t = await token();
  return fetch(`/voice${path}`, { ...init, signal, headers: { ...init.headers, Authorization: `Bearer ${t}` }, cache: "no-store" });
}

export async function speechToText(wav: Blob, signal?: AbortSignal): Promise<string> {
  const fd = new FormData();
  fd.append("file", wav, "answer.wav");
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

function downsample(x: Float32Array, from: number, to = 16000): Float32Array {
  if (from === to) return x;
  const ratio = from / to;
  const out = new Float32Array(Math.floor(x.length / ratio));
  for (let i = 0; i < out.length; i++) {
    const a = Math.floor(i * ratio), z = Math.min(x.length, Math.floor((i + 1) * ratio));
    let sum = 0;
    for (let j = a; j < z; j++) sum += x[j];
    out[i] = sum / Math.max(1, z - a);
  }
  return out;
}

export type ListenerEvents = {
  onLevel?: (level: number, speaking: boolean) => void;
  onSpeechStart: () => void;
  /** a pause inside the answer: this piece can be turned into text now, while the person keeps talking */
  onSegment: (wav: Blob) => void;
  /** a long silence after speech: the turn is over */
  onEnd: () => void;
  /** speech while the interviewer is talking */
  onBargeIn: () => void;
};

/**
 * Microphone with a simple voice detector (energy over an adaptive noise floor).
 * Speech is cut into pieces at short pauses, so most of the answer is already text when the person stops.
 */
export class Listener {
  private ctx?: AudioContext;
  private stream?: MediaStream;
  private node?: AudioWorkletNode;
  private noise = 0.004;
  private pre: Float32Array[] = [];
  private seg: Float32Array[] = [];
  private inTurn = false;
  private silentMs = 0;
  private speechMs = 0;
  private loudMs = 0;
  private segSpeechMs = 0;
  private playing = false;
  private paused = true;
  private turnMs = 0;
  constructor(private ev: ListenerEvents, private pauseMs = 500, private endMs = 1100) {}

  async start(): Promise<void> {
    this.stream = await navigator.mediaDevices.getUserMedia({ audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
    this.ctx = new AudioContext();
    await this.ctx.audioWorklet.addModule("/voice-worklet.js");
    const src = this.ctx.createMediaStreamSource(this.stream);
    this.node = new AudioWorkletNode(this.ctx, "collector");
    this.node.port.onmessage = (m: MessageEvent<Float32Array>) => this.chunk(m.data);
    src.connect(this.node);
    this.paused = false;
  }
  get audio(): AudioContext | undefined { return this.ctx; }
  /** hear nothing while paused, for example while the answer is being sent */
  setPaused(p: boolean) { this.paused = p; if (p) this.reset(); }
  setPlaying(p: boolean) { this.playing = p; this.loudMs = 0; }
  /** the person pressed "I am done" */
  endNow() { if (this.inTurn) this.finishTurn(); }
  stop() {
    this.paused = true;
    this.stream?.getTracks().forEach((t) => t.stop());
    void this.ctx?.close();
  }

  private reset() { this.inTurn = false; this.seg = []; this.pre = []; this.silentMs = this.speechMs = this.segSpeechMs = this.turnMs = this.loudMs = 0; }

  private chunk(data: Float32Array) {
    if (this.paused || !this.ctx) return;
    const rate = this.ctx.sampleRate;
    const ms = (data.length / rate) * 1000;
    let sum = 0;
    for (let i = 0; i < data.length; i++) sum += data[i] * data[i];
    const rms = Math.sqrt(sum / data.length);
    // the interviewer's own voice leaks into the microphone, so the bar is higher while it talks
    const bar = Math.max(this.playing ? 0.05 : 0.012, this.noise * (this.playing ? 6 : 3));
    const loud = rms > bar;
    if (!loud && !this.inTurn) this.noise = this.noise * 0.98 + rms * 0.02;
    this.ev.onLevel?.(rms, loud);

    if (this.playing) {
      this.loudMs = loud ? this.loudMs + ms : 0;
      if (this.loudMs >= 350) { this.loudMs = 0; this.ev.onBargeIn(); }
      return;
    }
    this.pre.push(data);
    if (this.pre.length > 10) this.pre.shift();
    if (loud) {
      if (!this.inTurn) {
        this.inTurn = true;
        this.seg = [...this.pre];
        this.ev.onSpeechStart();
      }
      this.silentMs = 0;
      this.speechMs += ms;
      this.segSpeechMs += ms;
    } else if (this.inTurn) {
      this.silentMs += ms;
    }
    if (this.inTurn) {
      this.seg.push(data);
      this.turnMs += ms;
      if (this.silentMs >= this.pauseMs && this.segSpeechMs >= 300) this.cut();
      if (this.silentMs >= this.endMs || this.turnMs > 150_000) this.finishTurn();
    }
  }

  /** emit what has been said so far as one piece, and keep listening */
  private cut() {
    const rate = this.ctx!.sampleRate;
    const n = this.seg.reduce((a, c) => a + c.length, 0);
    const all = new Float32Array(n);
    let o = 0;
    for (const c of this.seg) { all.set(c, o); o += c.length; }
    this.seg = [];
    this.segSpeechMs = 0;
    this.ev.onSegment(toWav(downsample(all, rate), 16000));
  }

  private finishTurn() {
    if (this.segSpeechMs >= 200 || this.seg.length) this.cut();
    this.reset();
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
