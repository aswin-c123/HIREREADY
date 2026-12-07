"""The question bank, and the rules that pick questions from it.

Which skills a job asks for, what level it is, and which questions to ask are decided here by plain code, so a job that
says "Strong Go" always gets Go questions, whatever the language model noticed. Questions live in ``qbank/*.yaml``.
"""
from __future__ import annotations

import hashlib
import random
import re
from dataclasses import dataclass, field
from functools import lru_cache
from pathlib import Path

import yaml

LEVELS = ("basic", "intermediate", "advanced")
TIERS = ("fresher", "mid", "senior")
TIER_LABEL = {"fresher": "Fresher", "mid": "1 to 3 years", "senior": "3 years or more"}
LANGUAGES = ("nodejs", "python-web", "python", "java", "spring", "go")
# languages the bank has no questions for
OTHER_LANGUAGES = {"c", "c++", "c#", "rust", "zig", "kotlin", "swift", "php", "ruby", "scala", "dart", "elixir", "perl", "r"}


@dataclass(frozen=True)
class Question:
    id: str
    level: str
    text: str
    points: tuple[str, ...]
    answer: str
    follow_up: str


@dataclass(frozen=True)
class Skill:
    id: str
    name: str
    order: int
    kind: str
    patterns: tuple[re.Pattern, ...]
    questions: dict[str, tuple[Question, ...]] = field(default_factory=dict)


def _pattern(word: str, cased: bool) -> re.Pattern:
    tail = r"(?![A-Za-z0-9+#])"
    head = r"(?<![A-Za-z0-9.])" if word.lower() in ("js", "ts") else r"(?<![A-Za-z0-9])"  # "Node.js" does not ask for "js"
    if word == "Go":  # the language, not the verb
        tail += r"(?![ -](?:to|ahead|live|beyond|through|above|further)\b)"
    if word == "Spring":
        tail += r"(?! ?20\d\d)"
    return re.compile(rf"{head}{re.escape(word)}{tail}", 0 if cased else re.IGNORECASE)


@lru_cache(maxsize=1)
def bank() -> dict[str, Skill]:
    out: dict[str, Skill] = {}
    for f in sorted((Path(__file__).parent / "qbank").glob("*.yaml")):
        for s in yaml.safe_load(f.read_text(encoding="utf-8")):
            qs: dict[str, tuple[Question, ...]] = {}
            for level, rows in s["questions"].items():
                qs[level] = tuple(Question(hashlib.sha1(q.encode()).hexdigest()[:10], level, q, tuple(points), answer, follow)
                                  for q, points, answer, follow in rows)
            pats = [_pattern(a, False) for a in s.get("aliases", [])] + [_pattern(a, True) for a in s.get("cased", [])]
            out[s["id"]] = Skill(s["id"], s["name"], s["order"], s.get("kind", "jd"), tuple(pats), qs)
    return out


# --------------------------------------------------------------------------------------------- reading the job
@dataclass(frozen=True)
class Found:
    id: str
    count: int
    first: int
    optional: bool  # only mentioned under "nice to have"
    strong: bool    # a "strong", "must" or "required" line
    word: str       # as the job wrote it


_OPTIONAL = re.compile(r"(?i)\b(nice[ -]to[ -]have|good[ -]to[ -]have|bonus|preferred|is a plus|are a plus|a plus)\b")
_HEADING = re.compile(r"(?i)^\W*(requirements?|what (you|we)|responsibilit|about|we offer|benefits|must[ -]have|you will|qualifications)")
_STRONG = re.compile(r"(?i)\b(strong|must|required|expert|proficien|solid|deep|hands[ -]on)")


def find_skills(text: str) -> list[Found]:
    """Every bank skill the text names, in the order a reader meets them."""
    lines = text.splitlines() or [text]
    optional_block = False
    seen: dict[str, dict] = {}
    pos = 0
    for line in lines:
        head = bool(_OPTIONAL.search(line)) and len(line.split()) <= 6
        if head:
            optional_block = True
        elif _HEADING.search(line):
            optional_block = False
        optional = optional_block or bool(_OPTIONAL.search(line))
        strong = bool(_STRONG.search(line)) and not re.search(r"(?i)\bnot required\b", line)
        for sid, sk in bank().items():
            hits = [m for p in sk.patterns for m in p.finditer(line)]
            if not hits:
                continue
            m = min(hits, key=lambda h: h.start())
            e = seen.setdefault(sid, {"count": 0, "first": pos + m.start(), "optional": True, "strong": False, "word": m.group(0)})
            e["count"] += len(hits)
            e["optional"] = e["optional"] and optional
            e["strong"] = e["strong"] or (strong and not optional)
        pos += len(line) + 1
    return sorted((Found(k, **v) for k, v in seen.items()), key=lambda f: f.first)


# core skills of a role, most important first. "@lang" is the backend language the job or the resume names.
FAMILIES: list[tuple[str, str, dict[str, list[str]]]] = [
    ("full stack", r"full[ -]?stack|mern|mean stack", {
        "fresher": ["javascript", "react", "@lang", "html", "sql", "css", "rest-api", "git"],
        "mid": ["javascript", "react", "@lang", "sql", "rest-api", "css", "system-design", "security", "html"],
        "senior": ["react", "@lang", "system-design", "sql", "javascript", "rest-api", "security", "caching"]}),
    ("front end", r"front[ -]?end|ui (developer|engineer)|react (developer|engineer)|web developer", {
        "fresher": ["javascript", "react", "html", "css", "typescript", "git", "testing"],
        "mid": ["javascript", "react", "typescript", "css", "html", "testing", "security"],
        "senior": ["react", "javascript", "typescript", "system-design", "testing", "security", "css"]}),
    ("AI and ML", r"machine learning|\bml\b|\bai\b|data scien|\bllm", {
        "fresher": ["python", "machine-learning", "sql", "llm-rag", "dsa", "git"],
        "mid": ["python", "machine-learning", "llm-rag", "sql", "rest-api", "devops"],
        "senior": ["machine-learning", "llm-rag", "python", "system-design", "devops", "sql"]}),
    ("DevOps", r"devops|\bsre\b|site reliability|platform engineer|cloud engineer", {
        "fresher": ["devops", "os", "networking", "git", "cloud", "security"],
        "mid": ["devops", "cloud", "networking", "os", "security", "system-design"],
        "senior": ["devops", "system-design", "cloud", "os", "networking", "distributed-systems"]}),
    ("back end", r"back[ -]?end|api (developer|engineer)|server[ -]side|systems? engineer", {
        "fresher": ["@lang", "sql", "rest-api", "dsa", "oop", "git"],
        "mid": ["@lang", "sql", "rest-api", "system-design", "caching", "concurrency", "security"],
        "senior": ["@lang", "system-design", "sql", "distributed-systems", "concurrency", "caching", "rest-api"]}),
    ("software", r"software|developer|engineer|programmer", {
        "fresher": ["@lang", "dsa", "oop", "sql", "rest-api", "os", "git", "networking"],
        "mid": ["@lang", "dsa", "sql", "rest-api", "system-design", "oop", "testing"],
        "senior": ["@lang", "system-design", "dsa", "sql", "concurrency", "distributed-systems"]}),
]
FUNDAMENTALS = ["dsa", "oop", "sql", "os", "networking", "git"]


def role_family(role: str, jd_text: str) -> tuple[str, dict[str, list[str]]]:
    for source in (role, jd_text[:500]):
        for name, pat, core in FAMILIES:
            if re.search(pat, source, re.IGNORECASE):
                return name, core
    return FAMILIES[-1][0], FAMILIES[-1][2]


def level_tier(chosen: str, role: str, jd_text: str, model_level: str) -> tuple[str, str]:
    """(tier, where it came from). The person's choice wins, then the job's years, then words, then the model."""
    if chosen in TIERS:
        return chosen, "chosen"
    for m in re.finditer(r"(?i)(\d{1,2})\s*(?:\+|(?:-|–|to)\s*\d{1,2})?\s*\+?\s*(?:years?|yrs?)", jd_text):
        around = jd_text[max(0, m.start() - 60): m.end() + 60]
        if re.search(r"(?i)experience|experienced", around):
            years = int(m.group(1))
            return ("fresher" if years < 1 else "mid" if years < 3 else "senior"), "job"
    if re.search(r"(?i)\b(senior|sr\.?|lead|staff|principal|architect)\b", role):
        return "senior", "job"
    if re.search(r"(?i)\b(freshers?|fresh graduates?|entry[ -]level|intern(ship)?s?|trainees?|new grad(uate)?s?|junior)\b", role + " " + jd_text):
        return "fresher", "job"
    return {"fresher": "fresher", "junior": "fresher", "mid": "mid", "senior": "senior"}.get(model_level, "mid"), "job"


# --------------------------------------------------------------------------------------------- choosing
# The technical part runs from basic to advanced. These are the points (as a share of it) where it steps up to
# intermediate and then to advanced, so a more experienced interview climbs sooner and further.
_STEPS = {"fresher": (0.7, 1.0), "mid": (0.3, 0.7), "senior": (0.2, 0.6)}
# what a role takes for granted even when the job does not spell it out
_BASICS = {("full stack", "fresher"): ["html"], ("front end", "fresher"): ["html", "css"]}


@dataclass(frozen=True)
class Pick:
    skill: Skill
    question: Question
    reason: str  # why this skill is in the interview


def _language(found: list[Found], resume: list[Found], family: str) -> str:
    named = sorted((f for f in found if f.id in LANGUAGES and not f.optional), key=lambda f: (not f.strong, -f.count, f.first))
    if named:
        return named[0].id
    own = sorted((f for f in resume if f.id in LANGUAGES), key=lambda f: (-f.count, f.first))
    if own:
        return own[0].id
    return "nodejs" if family == "full stack" else "python"


def skill_priority(role: str, jd_text: str, resume_text: str, tier: str) -> tuple[str, list[str], list[str], dict[str, str]]:
    """(role family, core skills, other skills the job asks for, why each is there)."""
    family, core_by_tier = role_family(role, jd_text)
    found, own = find_skills(jd_text), find_skills(resume_text)
    asked = {f.id: f for f in found}
    lang = _language(found, own, family)
    core = list(dict.fromkeys(lang if c == "@lang" else c for c in core_by_tier[tier]))
    if "nosql" in asked and "sql" not in asked:  # a MongoDB job asks about documents before tables
        core = list(dict.fromkeys("nosql" if c == "sql" else c for c in core))
    extra = [f.id for f in sorted((f for f in found if f.id not in core and not f.optional), key=lambda f: (not f.strong, -f.count, f.first))]
    why = {}
    for sid in dict.fromkeys(core + extra + [f.id for f in found] + FUNDAMENTALS):
        if sid in asked:
            why[sid] = f"The job mentions {asked[sid].word}" + (" as nice to have" if asked[sid].optional else "")
        elif sid in core:
            why[sid] = f"A core skill for a {family} role"
        else:
            why[sid] = "A common fundamentals question"
    return family, core, extra, why


def ladder(role: str, jd_text: str, resume_text: str, tier: str, slots: int, rng: random.Random, avoid: set[str] | None = None) -> list[Pick]:
    """The technical questions: skill by skill in a natural order, easier before harder within a skill."""
    if slots <= 0:
        return []
    avoid = avoid or set()
    family, core, extra, why = skill_priority(role, jd_text, resume_text, tier)
    optional = [f.id for f in find_skills(jd_text) if f.optional]

    asked = {f.id: f for f in find_skills(jd_text)}

    # which skills: what the job names comes first, one question each, before anything it does not name. Among those,
    # the role's own order leads, and a subject the job keeps coming back to moves up next to the main language.
    named = [sid for sid in dict.fromkeys(core + extra) if sid in asked and not asked[sid].optional]
    named += [sid for sid in _BASICS.get((family, tier), []) if sid not in named]
    # the level changes how hard the questions are, not what matters in the role: a skill that is only on the
    # experienced list still comes before one on no list ("distributed systems" before "cloud" in a back end job)
    deep = role_family(role, jd_text)[1]["senior"]
    rank = {sid: float(core.index(sid)) if sid in core else float(len(core) + (deep.index(sid) if sid in deep else len(deep))) for sid in named}
    for sid in named:
        if sid in asked and asked[sid].count >= 3 and sid not in LANGUAGES:
            rank[sid] = min(rank[sid], 0.5)
    named.sort(key=lambda sid: (rank[sid], not (sid in asked and asked[sid].strong), -(asked[sid].count if sid in asked else 0)))

    width = slots if slots <= 6 else min(slots, max(len(named), min(9, round(slots * 0.7))))
    chosen = list(dict.fromkeys(named + core + optional + FUNDAMENTALS))[:width]

    # the extra questions: what the job calls strong or names most, then the role's most important
    def weight(sid: str) -> tuple:
        f = asked.get(sid)
        return (not (f and f.strong), -(f.count if f else 0), chosen.index(sid))

    counts = {sid: 1 for sid in chosen}
    size = {sid: sum(len(v) for v in bank()[sid].questions.values()) for sid in chosen}
    left = slots - len(chosen)
    while left > 0:
        grew = False
        for sid in sorted(chosen, key=weight):
            if left > 0 and counts[sid] < min(3, size[sid]):
                counts[sid] += 1
                left -= 1
                grew = True
        if not grew:
            spare = [x for x in FUNDAMENTALS + list(bank()) if x not in counts]
            if not spare:
                break
            sid = spare[0]
            chosen.append(sid)
            counts[sid], size[sid] = 1, sum(len(v) for v in bank()[sid].questions.values())
            why.setdefault(sid, "A common fundamentals question")
            left -= 1

    picks: list[Pick] = []
    up, top = _STEPS[tier]
    for sid in sorted(chosen, key=lambda x: bank()[x].order):
        sk = bank()[sid]
        share = len(picks) / slots
        start = 0 if share < up else 1 if share < top else 2
        levels = [LEVELS[min(2, start + i)] for i in range(counts[sid])]  # a second question on a skill digs deeper
        mine: list[Question] = []
        for lv in levels:
            q = _choose(sk, lv, mine, avoid, rng)
            if q:
                mine.append(q)
        mine.sort(key=lambda q: LEVELS.index(q.level))
        picks.extend(Pick(sk, q, why.get(sid, "A common fundamentals question")) for q in mine)
    return picks[:slots]


def _choose(sk: Skill, level: str, taken: list[Question], avoid: set[str], rng: random.Random) -> Question | None:
    """A question of the level, or the nearest level. One not asked in an earlier interview comes first."""
    near = sorted(LEVELS, key=lambda lv: (abs(LEVELS.index(lv) - LEVELS.index(level)), LEVELS.index(lv)))
    for fresh_only in (True, False):
        for lv in near:
            options = [q for q in sk.questions.get(lv, ()) if q not in taken and not (fresh_only and q.id in avoid)]
            if options:
                return rng.choice(options)
    return None


def skill_of(requirement: str) -> list[str]:
    """The bank skills a requirement phrase refers to."""
    return [f.id for f in find_skills(requirement)]
