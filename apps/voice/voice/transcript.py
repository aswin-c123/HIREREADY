"""What to do with the words the speech engine returns.

Whisper-style engines invent text when they are given noise, a keyboard or an echo: a famous "Thank you." or "Okay."
repeated over and over. These rules throw such text away, so it never reaches the interviewer as an answer.
Plain functions, tested without the model.
"""
from __future__ import annotations

import re

# What the engine says when it was handed nothing. Never a real answer on its own.
NOISE_PHRASES = {
    "thank you", "thanks", "thank you very much", "thanks for watching", "thank you for watching",
    "thank you so much for watching", "please subscribe", "subtitles by", "bye", "bye bye", "goodbye",
    "you", "okay", "ok", "oh", "uh", "um", "hmm", "mm", "mhm", "huh", "ah", "so", "the", "i", "yeah",
}

# A segment the engine itself is unsure about: probably no speech, and a poor guess at words.
MAX_NO_SPEECH = 0.6
MIN_AVG_LOGPROB = -1.0
MAX_COMPRESSION = 2.4  # text that compresses this well is a loop


def keep_segment(no_speech_prob: float, avg_logprob: float, compression_ratio: float) -> bool:
    if compression_ratio > MAX_COMPRESSION:
        return False
    if no_speech_prob > MAX_NO_SPEECH and avg_logprob < MIN_AVG_LOGPROB:
        return False
    return True


def _words(text: str) -> list[str]:
    return re.findall(r"[a-z0-9']+", text.lower())


def clean_text(text: str, hint: str = "") -> str:
    """The text, or an empty string if it is only noise, a loop, or the vocabulary hint read back."""
    t = re.sub(r"\s+", " ", text).strip()
    if not t:
        return ""
    # the same sentence said again and again: keep one copy, and drop it if that was all there was
    sentences = [s.strip() for s in re.split(r"(?<=[.!?])\s+", t) if s.strip()]
    kept: list[str] = []
    for s in sentences:
        if kept and _words(s) == _words(kept[-1]):
            continue
        kept.append(s)
    if len(sentences) >= 3 and len(kept) == 1:
        return ""
    t = " ".join(kept)
    # a word said four or more times in a row ("the the the the") is a stutter of the engine
    t = re.sub(r"\b([A-Za-z']+)(?:[ ,.]+\1\b){3,}", r"\1", t, flags=re.IGNORECASE)
    w = _words(t)
    if not w:
        return ""
    if " ".join(w) in NOISE_PHRASES:
        return ""
    # an engine given a vocabulary list can read it out when it hears nothing
    if hint and len(w) <= 8 and set(w) <= set(_words(hint)):
        return ""
    return t
