"""The final report. Built from the graded answers with plain arithmetic, no model call, so it is always produced."""
from __future__ import annotations

from statistics import mean
from typing import Any

from . import skills
from .textutil import trim_words

TECH = {"resume", "jd", "dsa", "corecs"}
PRACTICE = {"corecs": ("Practise Core CS", "/core-cs"), "dsa": ("Practise DSA", "/dsa"), "hr": ("Practise the STAR method", "/interview"),
            "resume": ("Practise explaining your projects", "/interview"), "jd": ("Practise this skill", "/interview")}


def build_report(*, topics: list[dict], turns: list[dict], requirements: list[dict], claims: list[str], minutes: float, planned_minutes: float) -> dict[str, Any]:
    """turns: one per asked main question, {topic_id, kind, eval: {...}|None}. Follow-ups are folded into their topic by the caller."""
    graded = [t for t in turns if t.get("eval") and t["eval"].get("score") is not None]
    by_id = {t["id"]: t for t in topics}
    scores = [t["eval"]["score"] for t in graded]
    acc = [t["eval"]["accuracy"] for t in graded if t["eval"].get("accuracy") is not None and by_id.get(t["topic_id"], {}).get("kind") in TECH | {"hr"}]
    comm = [t["eval"]["communication"] for t in graded if t["eval"].get("communication") is not None]
    wpms = [t["eval"]["stats"]["wpm"] for t in graded if t["eval"].get("stats", {}).get("wpm")]
    fillers = sum(t["eval"].get("stats", {}).get("fillers", 0) for t in graded)
    ungraded = [t for t in turns if t.get("answered") and not (t.get("eval") and t["eval"].get("score") is not None)]

    by_topic = []
    for t in graded:
        tp = by_id.get(t["topic_id"], {})
        by_topic.append({"name": tp.get("title", "Question"), "score": t["eval"]["score"], "kind": tp.get("kind", "")})

    # a question counts for a requirement when it carries its name or is about the same bank skill ("Database
    # internals" answers "storage internals"). Whether the resume mentions it plays no part.
    skill_ids = {s.name.lower(): s.id for s in skills.bank().values()}

    def about(t: dict, name: str, wanted: set[str]) -> bool:
        mine = str(by_id.get(t["topic_id"], {}).get("requirement") or "").lower()
        return bool(mine) and (mine == name.lower() or skill_ids.get(mine) in wanted)

    has_main_language = any(sid in skills.LANGUAGES for r in requirements for sid in skills.skill_of(r["name"]))
    fit = []
    for r in requirements:
        wanted = set(skills.skill_of(r["name"]))
        if r["state"] == "soft":
            asked = [t for t in turns if by_id.get(t["topic_id"], {}).get("kind") == "hr"]
        else:
            asked = [t for t in turns if about(t, r["name"], wanted)]
        mine = [t["eval"]["score"] for t in asked if t in graded]
        if mine:
            s = mean(mine)
            state = "strong" if s >= 7 else ("partial" if s >= 4.5 else "weak")
            note = "Judged from your teamwork and behaviour answers" if r["state"] == "soft" else f"{len(mine)} question{'s' if len(mine) > 1 else ''}"
        else:
            if not asked and has_main_language and r["name"].lower() in skills.OTHER_LANGUAGES:
                continue  # "Go, or else C or Rust": the stand-ins are not a gap
            state, note = "not_asked", ("Asked, not graded" if asked else "Not covered in this interview")
        fit.append({"name": r["name"], "state": state, "note": note, "resume": r["state"]})
    fit.sort(key=lambda f: f["state"] == "not_asked")

    steps: list[dict] = []
    for t in sorted(graded, key=lambda x: x["eval"]["score"])[:2]:
        tp = by_id.get(t["topic_id"], {})
        if t["eval"]["score"] < 7:
            label, href = PRACTICE.get(tp.get("kind", ""), ("Practise", "/interview"))
            miss = t["eval"].get("missing", [])[:1]
            steps.append({"text": f"{tp.get('title', 'A topic')}: {t['eval']['score']} out of 10." + (f" Work on: {miss[0].lower()}." if miss else ""), "label": label, "href": href})
    for c in claims:
        if not any(ch.isdigit() for ch in c):
            steps.append({"text": "Add a number or a result to this resume line so it is easier to talk about: " + trim_words(c, 18), "label": "", "href": ""})
            break
    for r in requirements:
        if r["state"] == "not_found":
            steps.append({"text": f"The job asks for {r['name']}, and it is not on your resume. If you have used it, add it; if not, it is worth learning.", "label": "", "href": ""})
            break

    left = [f["name"] for f in fit if f["note"] == "Not covered in this interview"]
    if left and len(topics) < 20:
        steps.append({"text": f"Not reached this time: {', '.join(left[:6])}. A 15 or 20 question interview covers more of the job.", "label": "", "href": ""})

    return {
        "overall": round(mean(scores), 1) if scores else None,
        "accuracy": round(mean(acc), 1) if acc else None,
        "communication": round(mean(comm), 1) if comm else None,
        "pace_wpm": round(mean(wpms)) if wpms else None,
        "fillers": fillers,
        "questions_asked": len(turns),
        "questions_graded": len(graded),
        "questions_ungraded": len(ungraded),
        "minutes": round(minutes, 1),
        "planned_minutes": planned_minutes,
        "by_topic": by_topic,
        "fit": fit,
        "next_steps": steps,
    }
