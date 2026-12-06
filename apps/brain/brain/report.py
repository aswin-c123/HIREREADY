"""The final report. Built from the graded answers with plain arithmetic, no model call, so it is always produced."""
from __future__ import annotations

from statistics import mean
from typing import Any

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

    fit = []
    for r in requirements:
        mine = [t["eval"]["score"] for t in graded if by_id.get(t["topic_id"], {}).get("requirement") == r["name"]]
        if r["state"] == "soft":
            soft = [t["eval"]["score"] for t in graded if by_id.get(t["topic_id"], {}).get("kind") == "hr"]
            mine = soft
            note = "Judged from your teamwork and behaviour answers" if soft else "Not asked in this interview"
        elif mine:
            note = r["note"]
        else:
            note = r["note"] + ". Not asked in this interview"
        if mine:
            s = mean(mine)
            state = "strong" if s >= 7 else ("partial" if s >= 4.5 else "weak")
        else:
            state = "not_asked" if r["state"] != "not_found" else "not_shown"
        fit.append({"name": r["name"], "state": state, "note": note, "resume": r["state"]})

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
