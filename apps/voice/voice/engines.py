"""The two speech engines, loaded once. Both run on the CPU so the GPU stays free for the language model."""
from __future__ import annotations

import io
import struct
import time

import numpy as np
import soundfile as sf

from .config import CFG
from .transcript import clean_text, keep_segment


def silent_wav(seconds: float = 0.3, sr: int = 24000) -> bytes:
    n = int(sr * seconds)
    data = b"\x00\x00" * n
    hdr = b"RIFF" + struct.pack("<I", 36 + len(data)) + b"WAVEfmt " + struct.pack("<IHHIIHH", 16, 1, 1, sr, sr * 2, 2, 16) + b"data" + struct.pack("<I", len(data))
    return hdr + data


class FakeEngines:
    ready = True
    fake = True

    def transcribe(self, raw: bytes, hint: str = "") -> tuple[str, float]:
        return "I used a hash map because lookups are constant time on average.", 0.0

    def speak(self, text: str) -> bytes:
        return silent_wav(0.3)

    def duration(self, raw: bytes) -> float:
        return 1.0


class Engines:
    fake = False

    def __init__(self) -> None:
        from faster_whisper import WhisperModel
        from kokoro_onnx import Kokoro

        self.stt = WhisperModel(CFG.stt_model, device="cpu", compute_type="int8", cpu_threads=4)
        self.tts = Kokoro(CFG.tts_model, CFG.tts_voices)
        self.tts.create("Ready.", voice=CFG.voice, speed=1.0, lang="en-us")  # warm up the first call
        self.ready = True

    def duration(self, raw: bytes) -> float:
        import av

        with av.open(io.BytesIO(raw)) as c:
            if c.duration:
                return c.duration / 1_000_000
            return 0.0

    def transcribe(self, raw: bytes, hint: str = "") -> tuple[str, float]:
        t = time.perf_counter()
        # The engine's own voice detector drops the silence. If a piece still decodes badly it is tried again with a
        # little randomness, and a piece it is unsure about is dropped, so noise does not turn into words.
        segs, _ = self.stt.transcribe(
            io.BytesIO(raw), language="en", beam_size=1, vad_filter=True,
            vad_parameters={"threshold": 0.5, "min_speech_duration_ms": 200, "min_silence_duration_ms": 500, "speech_pad_ms": 250},
            condition_on_previous_text=False, temperature=[0.0, 0.2, 0.4],
            compression_ratio_threshold=2.0, log_prob_threshold=-1.0, no_speech_threshold=0.6,
            hotwords=hint or None,
        )
        kept = [s.text.strip() for s in segs if keep_segment(s.no_speech_prob, s.avg_logprob, s.compression_ratio)]
        text = clean_text(" ".join(x for x in kept if x), hint)
        return text, time.perf_counter() - t

    def speak(self, text: str) -> bytes:
        audio, sr = self.tts.create(text, voice=CFG.voice, speed=1.0, lang="en-us")
        buf = io.BytesIO()
        sf.write(buf, np.asarray(audio, dtype=np.float32), sr, format="WAV", subtype="PCM_16")
        return buf.getvalue()
