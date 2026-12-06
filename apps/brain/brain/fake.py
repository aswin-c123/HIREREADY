"""A stand-in for the model, used by the tests and by the end to end browser tests (BRAIN_FAKE=1).

It follows the same rules as the real calls (same schemas, same checks) but answers from simple code, so every run
is the same and nothing needs a GPU. It is NOT used in normal running.
"""
from __future__ import annotations

import asyncio
import re
from typing import Any, AsyncIterator, Callable

from .llm import LLMError, Trace
from .textutil import content_words, overlap, words


def _after(label: str, text: str) -> str:
    m = re.search(rf"{label}:\s*(.*)", text)
    return m.group(1).strip() if m else ""


def respond(name: str, messages: list[dict], schema: dict) -> dict[str, Any]:
    user = messages[-1]["content"]
    if name == "intake_jd":
        text = user.split("JOB DESCRIPTION:\n", 1)[-1]
        lines = [ln.strip() for ln in text.splitlines() if ln.strip()]
        reqs = [ln[1:].strip() for ln in lines if ln.startswith("-")][:8] or ["Python", "SQL"]
        return {"role": lines[0] if lines else "Software Engineer", "level": "fresher", "requirements": [{"name": r, "must_have": True} for r in reqs]}
    if name == "intake_resume":
        text = user.split("RESUME:\n", 1)[-1]
        bullets = [ln.strip(" -*•") for ln in text.splitlines() if ln.strip().startswith(("-", "*", "•"))]
        known = [s for s in ["Java", "Python", "SQL", "MySQL", "Spring Boot", "Docker", "Git", "React", "HTML", "CSS"] if s.lower() in text.lower()]
        return {"skills": known, "projects": [{"name": b.split(":")[0][:40], "quote": b} for b in bullets[:2]], "claims": [{"quote": b} for b in bullets[2:4]]}
    if name.startswith("q_"):
        if name.startswith("q_cs"):
            stem = _after("EXAM QUESTION", user)
            return {"question": f"Can you explain this in your own words: {stem.rstrip('?.')}?", "key_points": ["Explains the main idea correctly", "Gives a short example", "Mentions the trade-off or edge case"]}
        material = _after("SKILL", user) or _after("RESUME LINE", user) or _after("TOPIC", user)
        return {"question": f"Can you tell me about {material}, and how you have used it?", "key_points": ["Explains the idea clearly", "Gives a concrete example", "Mentions a problem and a solution"]}
    if name == "interviewer":
        allowed = schema["properties"]["action"]["enum"]
        a = "follow_up" if "follow_up" in allowed else allowed[0]
        say = {"follow_up": "Could you tell me more about the specific tools or steps you used?", "next_topic": "Thanks, that makes sense.",
               "clarify": "Sorry, I did not follow that. Could you say it more simply?"}.get(a, "Thank you.")
        return {"action": a, "say": say}
    if name == "evaluate":
        q = user
        kps = re.findall(r"^\d+\. (.+)$", q, re.M)
        answer = (re.search(r"<answer>(.*)</answer>", q, re.S) or [None, ""])[1]
        sents = [s.strip() for s in re.split(r"(?<=[.!?])\s+", answer) if s.strip()]
        points = []
        for kp in kps:
            best = max(sents, key=lambda s: overlap(kp, s), default="")
            ov = overlap(kp, best)
            points.append({"covered": "yes" if ov >= 0.3 else ("partial" if ov >= 0.15 else "no"), "quote": best[:120] if ov >= 0.15 else ""})
        return {"points": points, "clarity": "clear" if len(words(answer)) > 25 else "ok", "comment": "You gave a clear answer with some detail.", "better": "A strong answer would cover each key point with one short example."}
    return {"ok": True}


class FakeLLM:
    level = 0
    degraded = False
    last_error = ""

    async def chat_json(self, name: str, messages: list[dict], schema: dict, *, check: Callable[[dict], str | None] | None = None, **_: Any) -> tuple[dict, Trace]:
        d = respond(name, messages, schema)
        problem = check(d) if check else None
        if problem:
            raise LLMError(f"{name} failed: {problem}")
        return d, Trace(name, 5, "fake", 0, True, 0, "")

    async def stream_json(self, name: str, messages: list[dict], schema: dict, **_: Any) -> AsyncIterator[tuple[str, Any]]:
        d = respond(name, messages, schema)
        ws = d["say"].split()
        for i in range(1, len(ws) + 1):
            await asyncio.sleep(0.01)
            yield ("say", " ".join(ws[:i]))
        yield ("final", d, Trace(name, 30, "fake", 0, True, len(ws), ""))

    async def warm(self) -> bool:
        return True

    async def ping(self) -> bool:
        return True

    async def aclose(self) -> None:
        return None
