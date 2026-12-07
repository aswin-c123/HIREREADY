"""Turns the text of a resume into sections, without a model, and without losing a line.

The download rebuilds the whole resume from this structure, so the first rule is that nothing is dropped: text that
fits no known place still lands in the section where it stood. ``lost_words`` checks that, and the page warns if the
check ever fails.

Document shape:
    {"name": str, "contact": [str],
     "sections": [{"key": "summary", "title": str, "text": str}
                  {"key": "skills", "title": str, "groups": [{"id", "label", "items": [str]}]}
                  {"key": "experience"|"projects"|"education"|"other", "title": str,
                   "entries": [{"id", "head": [str], "bullets": [{"id", "text"}]}]}]}
"""
from __future__ import annotations

import re

from .verbs import STRONG_VERBS, WEAK

HEADINGS = {
    "summary": r"(professional |career |profile )?summary|(career )?objective|profile|about( me)?",
    "skills": r"(technical |core |key )?skills?( and tools| & tools| summary)?|technologies|tech stack|core competencies",
    "experience": r"(work |professional |relevant )?experience|employment( history)?|work history|internships?( experience)?",
    "projects": r"(academic |personal |key |selected )?projects?( work| experience)?",
    "education": r"education(al)?( qualifications?| background)?|academics?|academic qualifications?",
    "other": r"(.{0,30})(certifications?|certificates?|achievements?|awards?|honou?rs|publications?|activities|leadership|volunteering|languages|interests|hobbies|coursework|positions? of responsibility|extra.?curriculars?|problem solving)(.{0,30})",
}
# a bullet is a marker at the start of a line; Word and PDF exports often use private-use symbols (U+F0B7 and friends)
BULLET = re.compile(r"^\s*(?:[•●▪■□◦‣⁃∙·➢➤►▶✓✔❖◆◇→»*]|[\ue000-\uf8ff]|[-–—](?=\s)|o(?=\s+[A-Z])|\(?\d{1,2}[.)](?=\s))\s*")
DATE = re.compile(r"(?i)\b(?:(?:jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\s+)?(?:19|20)\d{2}\b(?:\s*(?:-|–|—|to)\s*(?:present|current|now|(?:(?:jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\s+)?(?:19|20)\d{2}))?")
EMAIL = re.compile(r"[\w.+-]+@[\w-]+\.[\w.-]+")
PHONE = re.compile(r"(?<!\d)\+?\d[\d\s().-]{8,15}\d(?!\d)")
_JOINERS = re.compile(r"(?i)(?:,|&|\band\b|\bof\b|\bfor\b|\bthe\b|\bwith\b|\bin\b|\bto\b|\busing\b|\ba\b|\ban\b|-|/|\|)$")


def heading_of(line: str) -> str | None:
    t = line.strip().rstrip(":").strip()
    if not t or len(t.split()) > 5 or BULLET.match(line) or t.endswith("."):
        return None
    for key, pat in HEADINGS.items():
        if re.fullmatch(pat, t, re.IGNORECASE):
            # a loose "other" match only counts when the line looks like a heading
            if key == "other" and not (t.isupper() or t.istitle() or len(t.split()) <= 2):
                continue
            return key
    if t.isupper() and 1 <= len(t.split()) <= 4 and len(t) >= 4 and not re.search(r"\d|[|,@]", t):
        return "other"
    return None


def split_top(text: str) -> list[str]:
    """Splits a skills list on commas and semicolons that are not inside brackets."""
    out, depth, cur = [], 0, ""
    for ch in text:
        depth += ch == "("
        depth -= ch == ")"
        if ch in ",;" and depth <= 0:
            out.append(cur)
            cur = ""
        else:
            cur += ch
    out.append(cur)
    return [x.strip().rstrip(".") for x in out if x.strip().rstrip(".")]


def _header(lines: list[str]) -> tuple[str, list[str]]:
    """The name, and the contact lines under it."""
    if not lines:
        return "", []
    first, rest = lines[0].strip(), [x.strip() for x in lines[1:] if x.strip()]
    parts = [p.strip() for p in re.split(r"\s*\|\s*|\s{3,}|\t", first) if p.strip()]
    name, extra = parts[0] if parts else first, parts[1:]
    # PDFs sometimes fuse the name and the city: "ASHA RKochi, Kerala"
    m = re.match(r"^([A-Z][A-Z .'-]*[A-Z.])(?=[A-Z][a-z])(.*)$", name)
    if m:
        name, extra = m.group(1).strip(), [m.group(2).strip(), *extra]
    email = EMAIL.search(name)
    if email:
        extra = [email.group(0), *extra]
        name = name.replace(email.group(0), "").strip(" ,")
    contact = ([" | ".join(extra)] if extra else []) + rest
    return name, contact


def parse(text: str) -> dict:
    lines = [ln.rstrip() for ln in text.replace("\r", "").split("\n")]
    # some copies lose the bullet symbol and keep only the space after it: that space then marks the bullet
    if not any(BULLET.match(ln) for ln in lines) and sum(ln[:1].isspace() and bool(ln.strip()) for ln in lines) >= 2:
        lines = [("• " + ln.strip()) if ln[:1].isspace() and ln.strip() else ln for ln in lines]
    # a marker left alone on its line belongs to the next one
    joined: list[str] = []
    pending = ""
    for ln in lines:
        if not ln.strip():
            continue
        if BULLET.match(ln) and not BULLET.sub("", ln).strip():
            pending = "• "
            continue
        joined.append(pending + ln.strip() if pending else ln.strip())
        pending = ""

    head: list[str] = []
    blocks: list[tuple[str, str, list[str]]] = []  # key, title, lines
    for ln in joined:
        key = heading_of(ln)
        if key and (head or blocks):  # the very first line is the name, never a heading
            blocks.append((key, ln.strip().rstrip(":"), []))
        elif blocks:
            blocks[-1][2].append(ln)
        else:
            head.append(ln)
    if not blocks and len(head) > 4:  # no headings at all: keep everything under one section
        blocks, head = [("other", "Details", head[3:])], head[:3]
    # text between the contact lines and the first heading, if long, is a summary without a heading
    intro = []
    for i, ln in enumerate(head[1:], 1):
        if len(ln.split()) >= 12 and not EMAIL.search(ln) and not PHONE.search(ln):
            head, intro = head[:i], head[i:]
            break
    name, contact = _header(head)
    sections: list[dict] = []
    if intro:
        sections.append({"key": "summary", "title": "Summary", "text": " ".join(intro)})
    n = {"b": 0, "e": 0, "g": 0}

    def nid(kind: str) -> str:
        n[kind] += 1
        return f"{kind}{n[kind]}"

    for key, title, body in blocks:
        title = title.title() if title.isupper() else title
        if key == "summary":
            sections.append({"key": key, "title": title, "text": " ".join(BULLET.sub("", x) for x in body).strip()})
        elif key == "skills":
            raw: list[list[str]] = []  # [label, text]
            for ln in body:
                clean = BULLET.sub("", ln).strip()
                m = re.match(r"^([A-Za-z][^:,()]{0,40}):\s*(.*)$", clean)
                if m:
                    raw.append([m.group(1).strip(), m.group(2)])
                elif raw and (_JOINERS.search(raw[-1][1]) or raw[-1][1].count("(") > raw[-1][1].count(")") or not BULLET.match(ln) and raw[-1][0]):
                    raw[-1][1] = f"{raw[-1][1]} {clean}".strip()
                else:
                    raw.append(["", clean])
            sections.append({"key": key, "title": title, "groups": [{"id": nid("g"), "label": a, "items": split_top(b)} for a, b in raw if a or b]})
        else:
            sections.append({"key": key, "title": title, "entries": _entries(body, nid)})
    return {"name": name, "contact": contact, "sections": sections}


def _entries(body: list[str], nid) -> list[dict]:
    entries: list[dict] = []
    has_marks = any(BULLET.match(x) for x in body)
    in_bullet = False
    for ln in body:
        marked = bool(BULLET.match(ln))
        clean = BULLET.sub("", ln).strip()
        if not has_marks:  # markers were lost: a line opening with an action is a bullet, a short or dated line is a heading
            first = clean.split()[0].lower().strip(",.:") if clean else ""
            marked = (len(clean.split()) >= 5 and "|" not in clean and clean[:1].isupper() and not DATE.search(clean)
                      and (first in STRONG_VERBS or bool(WEAK.match(clean)) or (len(clean.split()) >= 8 and clean.endswith("."))))
        if marked:
            if not entries:
                entries.append({"id": nid("e"), "head": [], "bullets": []})
            entries[-1]["bullets"].append({"id": nid("b"), "text": clean})
            in_bullet = True
            continue
        if in_bullet and entries[-1]["bullets"]:
            last = entries[-1]["bullets"][-1]
            new_entry = last["text"].rstrip().endswith((".", "!", "?")) and not clean[:1].islower()
            new_entry = new_entry or ("|" in clean and clean[:1].isupper()) or (bool(DATE.search(clean)) and len(clean.split()) >= 4 and not _JOINERS.search(last["text"]))
            if not new_entry:
                last["text"] = f"{last['text']} {clean}"
                continue
        if entries and not entries[-1]["bullets"]:
            h = entries[-1]["head"]
            wrapped = h and len(h[-1]) >= 85 and not h[-1].endswith(".") and ":" not in clean and not DATE.search(clean)
            if h and (_JOINERS.search(h[-1]) or clean[:1].islower() or wrapped):
                h[-1] = f"{h[-1]} {clean}"
            else:
                h.append(clean)
        else:
            entries.append({"id": nid("e"), "head": [clean], "bullets": []})
        in_bullet = False
    return entries


def doc_lines(doc: dict) -> list[str]:
    """Every piece of text in the document, in reading order."""
    out = [doc.get("name", ""), *doc.get("contact", [])]
    for s in doc.get("sections", []):
        out.append(s.get("title", ""))
        if s.get("text"):
            out.append(s["text"])
        for g in s.get("groups", []):
            out.append((f"{g['label']}: " if g["label"] else "") + ", ".join(g["items"]))
        for e in s.get("entries", []):
            out.extend(e["head"])
            out.extend(b["text"] for b in e["bullets"])
    return [x for x in out if x]


def lost_words(text: str, doc: dict) -> list[str]:
    """Words of the original that appear nowhere in the structure. Empty when nothing was lost."""
    def words(s: str) -> list[str]:
        return re.findall(r"[a-z0-9]+", s.lower())

    have: dict[str, int] = {}
    for w in words("\n".join(doc_lines(doc))):
        have[w] = have.get(w, 0) + 1
    lost = []
    for ln in text.split("\n"):
        for w in words(BULLET.sub("", ln)):
            if have.get(w, 0) > 0:
                have[w] -= 1
            else:
                lost.append(w)
    # splitting a fused name and city turns one word into two
    fused = {a + b for a in words(doc.get("name", "")) for c in doc.get("contact", [])[:1] for b in words(c)[:1]}
    return [w for w in lost if w not in fused]
