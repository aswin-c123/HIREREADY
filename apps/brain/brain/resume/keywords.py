"""Which words a job asks for, and where a resume has them. A curated list, so the result never varies."""
from __future__ import annotations

import re
from dataclasses import dataclass
from functools import lru_cache
from pathlib import Path

import yaml

from ..skills import _pattern

SOFT = "Soft skills"
_OPTIONAL = re.compile(r"(?i)\b(nice[ -]to[ -]have|good[ -]to[ -]have|bonus|preferred|is a plus|are a plus|a plus|desirable)\b")
_HEADING = re.compile(r"(?i)^\W*(requirements?|what (you|we)|responsibilit|about|we offer|benefits|perks|must[ -]have|you will|qualifications|how we)")
_STRONG = re.compile(r"(?i)\b(strong|must|required|expert|proficien|solid|deep|hands[ -]on|real knowledge)")
# sections of a posting that describe the company, not the job
_NOISE = re.compile(r"(?i)^\W*(perks|benefits|what we offer|we offer|not required)\b")


@dataclass(frozen=True)
class Term:
    name: str
    category: str
    patterns: tuple[re.Pattern, ...]


# the letter C counts only where it is plainly the language: in a list, or before "programming"
_C = re.compile(r"(?<![A-Za-z0-9.&'-])C(?=\s*(?:,|/|;|\))|\s+(?:programming|language|and\s+C\+\+|or\s+C\+\+))")


@lru_cache(maxsize=1)
def terms() -> dict[str, Term]:
    data = yaml.safe_load((Path(__file__).parent / "keywords.yaml").read_text(encoding="utf-8"))
    out: dict[str, Term] = {}
    for category, rows in data.items():
        for row in rows:
            spellings = [x.strip() for x in row.split("|") if x.strip()]
            name = spellings[0].lstrip("=")
            out[name] = Term(name, category, tuple(_C if s == "=C" else _pattern(s.lstrip("="), s.startswith("=")) for s in spellings))
    return out


def spans(text: str) -> list[tuple[int, int, str]]:
    """Every keyword occurrence. A longer match wins over one inside it ("Django REST Framework" is not "REST")."""
    found = [(m.start(), m.end(), t.name) for t in terms().values() for p in t.patterns for m in p.finditer(text)]
    found.sort(key=lambda x: (x[0], -(x[1] - x[0])))
    kept: list[tuple[int, int, str]] = []
    for s, e, name in found:
        if any(s >= ks and e <= ke for ks, ke, _ in kept):
            continue
        kept.append((s, e, name))
    return kept


def find(text: str) -> dict[str, int]:
    out: dict[str, int] = {}
    for _, _, name in spans(text):
        out[name] = out.get(name, 0) + 1
    return out


def _alternatives(line: str, hits: list[tuple[int, int, str]]) -> list[list[str]]:
    """Groups of keywords a job offers as a choice: "Java or Python", "C, C++, Rust, or Zig"."""
    groups: list[list[str]] = []
    run: list[tuple[int, int, str]] = []

    def close(has_or: bool) -> None:
        if has_or and len(run) > 1:
            groups.append(list(dict.fromkeys(h[2] for h in run)))

    has_or = False
    for h in hits:
        if run:
            gap = line[run[-1][1]:h[0]].strip().lower()
            if re.fullmatch(r",|/|,?\s*or|,?\s*and/or", gap):
                has_or = has_or or "or" in gap
                run.append(h)
                continue
            close(has_or)
        run, has_or = [h], False
    close(has_or)
    return groups


def job_keywords(jd_text: str, title: str = "") -> list[dict]:
    """[{"name", "category", "required", "weight", "group", "said"}] in order of importance. "said" is how the job wrote it."""
    info: dict[str, dict] = {}
    group_of: dict[str, int] = {}
    optional_block = noise_block = False
    for line in [title, *jd_text.splitlines()]:
        if not line.strip():
            continue
        head = bool(_OPTIONAL.search(line)) and len(line.split()) <= 6
        if _NOISE.search(line) and len(line.split()) <= 4:
            noise_block = True
            continue
        if head:
            optional_block, noise_block = True, False
        elif _HEADING.search(line):
            optional_block = noise_block = False
        if noise_block or _NOISE.search(line):
            continue
        optional = optional_block or bool(_OPTIONAL.search(line))
        strong = bool(_STRONG.search(line))
        hits = spans(line)
        for group in _alternatives(line, hits):
            gid = len(set(group_of.values())) + 1
            for name in group:
                group_of.setdefault(name, gid)
        for start, end, name in hits:
            e = info.setdefault(name, {"count": 0, "required": False, "strong": False, "title": False, "said": set()})
            e["said"].add(line[start:end])
            e["count"] += 1
            e["required"] = e["required"] or not optional
            e["strong"] = e["strong"] or (strong and not optional)
            e["title"] = e["title"] or line is title
    out = []
    for name, e in info.items():
        t = terms()[name]
        if t.category == SOFT:
            weight = 0.5
        elif not e["required"]:
            weight = 1.0
        else:
            weight = 2.0 + (1.0 if e["strong"] or e["title"] or e["count"] >= 3 else 0.0)
        out.append({"name": name, "category": t.category, "required": e["required"], "weight": weight, "group": group_of.get(name, 0),
                    "said": sorted(e["said"])})
    out.sort(key=lambda k: (k["category"] == SOFT, -k["weight"]))
    return out
