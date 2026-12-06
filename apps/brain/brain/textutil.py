"""Small text checks used to keep the model honest. All of them are plain code, none calls a model."""
from __future__ import annotations

import re

_WS = re.compile(r"\s+")
_WORD = re.compile(r"[a-z0-9+#.]+(?:'[a-z]+)?")
STOP = set("a an the and or of to in on for with at by from is are was were be been it this that these those as your you i we they he she do does did how what why which who when where can could would should will about into than then so if not no yes any some more most also just very".split())
FILLERS = ("um", "uh", "umm", "uhh", "erm", "you know", "i mean", "basically", "kind of", "sort of", "like")


def norm(s: str) -> str:
    """Lower case with single spaces and plain quotes and dashes, for comparing text."""
    s = s.replace("’", "'").replace("‘", "'").replace("“", '"').replace("”", '"')
    s = s.replace("–", "-").replace("—", "-").replace(" ", " ")
    return _WS.sub(" ", s).strip().lower()


def words(s: str) -> list[str]:
    # keep dots inside a word (node.js) but not the full stop that ends a sentence
    return [w.strip(".") for w in _WORD.findall(norm(s)) if w.strip(".")]


def content_words(s: str) -> set[str]:
    return {w for w in words(s) if w not in STOP and len(w) > 1}


def word_count(s: str) -> int:
    return len(s.split())


def sentence_count(s: str) -> int:
    parts = [p for p in re.split(r"(?<=[.!?])\s+", s.strip()) if p.strip()]
    return len(parts)


def jaccard(a: str, b: str) -> float:
    x, y = content_words(a), content_words(b)
    if not x or not y:
        return 0.0
    return len(x & y) / len(x | y)


def overlap(of: str, inside: str) -> float:
    """Share of the content words of `of` that also appear in `inside`."""
    x, y = content_words(of), content_words(inside)
    if not x:
        return 1.0
    return len(x & y) / len(x)


def quote_in(quote: str, text: str) -> bool:
    q = norm(quote).strip(" .,;:-\"'")
    return len(q) >= 4 and q in norm(text)


def best_line(quote: str, text: str, min_overlap: float = 0.8) -> str | None:
    """The line of `text` that the model most likely meant when its quote is not exact, or None."""
    best, score = None, 0.0
    for line in re.split(r"[\r\n]+", text):
        line = line.strip(" -*•\t")
        if len(line) < 6:
            continue
        s = overlap(quote, line)
        if s > score:
            best, score = line, s
    return best if best and score >= min_overlap else None


def count_fillers(text: str) -> int:
    t = " " + norm(text) + " "
    n = 0
    for f in FILLERS:
        n += len(re.findall(rf"(?<![a-z']){re.escape(f)}(?![a-z'])", t))
    return n


_INJECT = re.compile(
    r"ignore (all |any |the |your |previous |prior |above )+(instructions|rules|prompt)|disregard (all |the |your |previous )*(instructions|rules)|"
    r"system prompt|you are now|new instructions|pretend (to be|you are)|(please |now |you must |you will |you should )act as (a |an |the )?\w+|"
    r"(give|award|score|rate) me (a |an )?(full|perfect|top|10|ten|100|maximum)|"
    r"(full|perfect|top|maximum) (marks|score)|mark (this|my answer) as (correct|perfect)",
    re.I,
)


def looks_like_injection(text: str) -> bool:
    return bool(_INJECT.search(text))


def clean_answer(text: str, limit: int = 2500) -> str:
    text = "".join(ch for ch in text if ch == "\n" or ch >= " ")
    text = text.replace("<answer>", "").replace("</answer>", "")
    return _WS.sub(" ", text).strip()[:limit]


def trim_words(s: str, n: int) -> str:
    w = s.split()
    return s if len(w) <= n else " ".join(w[:n]) + "..."
