"""The match estimate. Plain arithmetic over the parsed resume: the same input always gives the same number.

Weights (agreed in the project plan): job keywords 45, fit for the role 20, sections and layout 20,
strong verbs and numbers 15. A keyword counts once however often it is repeated, and counts for more when it
appears in a line about real work than when it is only listed.
"""
from __future__ import annotations

import re

from . import keywords
from .parse import EMAIL, PHONE, doc_lines
from .verbs import STRONG_VERBS, WEAK

NUMBER = re.compile(r"(?<![A-Za-z.\d])(?!(?:19|20)\d{2}\b)\d+(?:[.,]\d+)*(?![\d.]*[A-Za-z]{3})")
_ROLE_NOISE = set("senior sr junior jr lead staff principal intern internship trainee fresher the a an i ii iii remote and or of for".split())
_ROLE_SAME = {"engineer": {"engineer", "developer", "engineering", "development"}, "developer": {"engineer", "developer", "engineering", "development"},
              "backend": {"backend", "back-end", "back end", "server"}, "frontend": {"frontend", "front-end", "front end", "ui"}, "fullstack": {"fullstack", "full-stack", "full stack"}}


def work_sections(doc: dict) -> list[dict]:
    return [s for s in doc["sections"] if s["key"] in ("experience", "projects")]


def bullets(doc: dict) -> list[dict]:
    return [b for s in work_sections(doc) for e in s["entries"] for b in e["bullets"]]


def first_word(text: str) -> str:
    m = re.match(r"\W*([A-Za-z-]+)", text)
    return m.group(1).lower() if m else ""


def strong_opening(text: str) -> bool:
    return not WEAK.match(text.strip()) and first_word(text) in STRONG_VERBS


def evidence_text(doc: dict) -> str:
    """Lines that describe real work: entry headings and bullets of every section except education and skills."""
    out = []
    for s in doc["sections"]:
        if s["key"] in ("experience", "projects", "other"):
            for e in s["entries"]:
                out.extend(e["head"])
                out.extend(b["text"] for b in e["bullets"])
    return "\n".join(out)


def keyword_states(doc: dict, wanted: list[dict]) -> list[dict]:
    # the name and contact line are not skills (an initial "C" is not the language)
    body = doc_lines({**doc, "name": "", "contact": []})
    strong, everywhere = keywords.find(evidence_text(doc)), keywords.find("\n".join(body))
    out = []
    for k in wanted:
        n = k["name"]
        state = "found" if n in strong else "listed" if n in everywhere else "missing"
        out.append({**k, "state": state})
    # "Java or Python": one is enough, so the others are not missing
    for k in out:
        if k["group"] and k["state"] == "missing" and any(o["group"] == k["group"] and o["state"] != "missing" for o in out):
            k["state"] = "covered"
    return out


def _keyword_part(states: list[dict]) -> tuple[float, str]:
    units: dict = {}
    for i, k in enumerate(states):
        key = ("g", k["group"]) if k["group"] else ("k", i)
        credit = {"found": 1.0, "listed": 0.7}.get(k["state"], 0.0)
        w, c = units.get(key, (0.0, 0.0))
        units[key] = (max(w, k["weight"]), max(c, credit))
    total = sum(w for w, _ in units.values())
    if not total:
        return 0.0, "We found no skills in the job description that we can match"
    have = sum(1 for _, c in units.values() if c > 0)
    return 45 * sum(w * c for w, c in units.values()) / total, f"{have} of {len(units)} things the job asks for appear in your resume"


def _role_part(doc: dict, wanted: list[dict], role: str) -> tuple[float, str]:
    words = [w for w in re.findall(r"[a-z-]+", role.lower().replace("full stack", "fullstack").replace("back end", "backend").replace("front end", "frontend")) if w not in _ROLE_NOISE]
    top = " ".join([s.get("text", "") for s in doc["sections"] if s["key"] == "summary"] +
                   [h for s in work_sections(doc) for e in s["entries"] for h in e["head"]] + doc.get("contact", [])).lower()
    hit = [w for w in words if any(v in top for v in _ROLE_SAME.get(w, {w}))]
    title = 6 * (len(hit) / len(words)) if words else 6.0
    bs = bullets(doc)
    names = {k["name"] for k in wanted}
    share = sum(1 for b in bs if names & set(keywords.find(b["text"]))) / len(bs) if bs else 0.0
    proof = 10 * min(1.0, share / 0.6)
    kinds = {s["key"] for s in work_sections(doc) if any(e["bullets"] for e in s["entries"])}
    have = 4.0 if "experience" in kinds else 3.0 if "projects" in kinds else 0.0
    note = f"{round(share * 100)}% of your work lines mention something this job asks for" if bs else "No lines describe work or projects"
    if words and len(hit) < len(words):
        note += "; the job title is not echoed in your summary"
    return title + proof + have, note


def _without_repeats(doc: dict) -> dict:
    seen: set[str] = set()

    def new(item: str) -> bool:
        key = item.strip().lower()
        if key in seen:
            return False
        seen.add(key)
        return True

    return {**doc, "sections": [{**s, "groups": [{**g, "items": [i for i in g["items"] if new(i)]} for g in s["groups"]]} if s["key"] == "skills" else s for s in doc["sections"]]}


def _checks(doc: dict) -> list[tuple[str, bool, int, str]]:
    text = "\n".join(doc_lines(doc))
    keys = {s["key"] for s in doc["sections"]}
    n = len("\n".join(doc_lines(_without_repeats(doc))).split())  # padding the skills list must not lengthen the page
    return [
        ("Email found", bool(EMAIL.search(text)), 3, "Add your email at the top"),
        ("Phone number found", bool(PHONE.search(text)), 2, "Add your phone number at the top"),
        ("Summary at the top", "summary" in keys, 4, "Add two or three lines saying who you are and what you build"),
        ("Education section", "education" in keys, 3, "Add an Education heading"),
        ("Skills section", "skills" in keys, 3, "Add a Skills heading with your tools"),
        ("Experience or projects", bool(bullets(doc)), 3, "Add Experience or Projects with bullet points"),
        ("A sensible length", 200 <= n <= 900, 2, "Aim for one page, or two with several years of work" if n > 900 else "Say more about your work: the page is nearly empty"),
    ]


def _writing_part(doc: dict) -> tuple[float, str]:
    bs = bullets(doc)
    if not bs:
        return 0.0, "No bullet points to read"
    verbs = sum(strong_opening(b["text"]) for b in bs) / len(bs)
    numbers = sum(bool(NUMBER.search(b["text"])) for b in bs)
    pts = 8 * min(1.0, verbs / 0.9) + 7 * min(1.0, numbers / len(bs) / 0.4)
    return pts, f"{numbers} of {len(bs)} lines have a number; {round(verbs * 100)}% open with a strong verb"


def score(doc: dict, wanted: list[dict], role: str) -> dict:
    states = keyword_states(doc, wanted)
    kw, kw_note = _keyword_part(states)
    fit, fit_note = _role_part(doc, wanted, role)
    checks = _checks(doc)
    layout = float(sum(p for _, ok, p, _ in checks if ok))
    failed = [name for name, ok, _, _ in checks if not ok]
    writing, writing_note = _writing_part(doc)
    parts = [
        {"name": "Job keywords", "got": round(kw), "of": 45, "note": kw_note},
        {"name": "Fit for the role", "got": round(fit), "of": 20, "note": fit_note},
        {"name": "Sections and layout", "got": round(layout), "of": 20, "note": "Missing: " + ", ".join(failed).lower() if failed else "Everything expected is there"},
        {"name": "Strong verbs and numbers", "got": round(writing), "of": 15, "note": writing_note},
    ]
    return {"total": sum(p["got"] for p in parts), "parts": parts, "keywords": states,
            "checks": [{"name": name, "ok": ok, "fix": "" if ok else fix} for name, ok, _, fix in checks]}


def advice(doc: dict, result: dict) -> list[dict]:
    """What to do next, most valuable first."""
    out: list[dict] = []
    missing = [k["name"] for k in result["keywords"] if k["state"] == "missing" and k["category"] != keywords.SOFT]
    if missing:
        out.append({"title": "Cover what the job asks for", "text": f"Not in your resume: {', '.join(missing[:6])}. Add the ones you have used."})
    listed = [k["name"] for k in result["keywords"] if k["state"] == "listed" and k["category"] != keywords.SOFT]
    if listed:
        out.append({"title": "Show your listed skills at work", "text": f"Only listed, never used in a line: {', '.join(listed[:5])}."})
    weak = [b["text"] for b in bullets(doc) if not strong_opening(b["text"])]
    if weak:
        out.append({"title": f"Open {len(weak)} line{'s' if len(weak) > 1 else ''} with a stronger verb", "text": f"For example: “{weak[0][:90]}”"})
    bs = bullets(doc)
    if bs and sum(bool(NUMBER.search(b['text'])) for b in bs) / len(bs) < 0.4:
        out.append({"title": "Put numbers in your lines", "text": "How many users, how much faster, how many records or tests."})
    for c in result["checks"]:
        if not c["ok"]:
            out.append({"title": c["fix"], "text": c["name"] + " was not found."})
    return out[:8]
