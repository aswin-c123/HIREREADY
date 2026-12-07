"""The job's own wording. Screening software often matches exact text, so "REST APIs" can miss a job that asks for
"RESTful APIs". Only the way a thing is written changes here, never what is claimed."""
from __future__ import annotations

from . import keywords

# Ways of writing one and the same thing. Nothing here is a broader or narrower word: "Git" never becomes
# "version control", and "JWT" never becomes "authentication".
SPELLINGS: dict[str, list[list[str]]] = {
    "Go": [["Go", "Golang"]],
    "PostgreSQL": [["PostgreSQL", "Postgres"]],
    "REST APIs": [["REST APIs", "RESTful APIs"], ["REST API", "RESTful API"]],
    "JavaScript": [["JavaScript", "JS"]],
    "TypeScript": [["TypeScript", "TS"]],
    "Node.js": [["Node.js", "NodeJS"]],
    "React": [["React", "React.js", "ReactJS"]],
    "Next.js": [["Next.js", "NextJS"]],
    "Vue.js": [["Vue.js", "VueJS", "Vue"]],
    "Express.js": [["Express.js", "ExpressJS", "Express"]],
    "Kubernetes": [["Kubernetes", "K8s"]],
    "AWS": [["AWS", "Amazon Web Services"]],
    "Machine learning": [["machine learning", "ML"]],
    "NLP": [["NLP", "natural language processing"]],
    "LLM": [["LLMs", "large language models"]],
    "Data structures and algorithms": [["data structures and algorithms", "DSA"]],
    "Object-oriented design": [["object-oriented programming", "OOP"]],
    "Query optimization": [["query optimization", "query optimisation"]],
}


def spell(text: str, wanted: list[dict]) -> tuple[str, list[str]]:
    """The text with its skills written as the job writes them, and which of the job's words were used. A spelling the
    job itself uses is left alone."""
    said = {k["name"]: {x.lower() for x in k.get("said", [])} for k in wanted}
    used: list[str] = []
    for start, end, name in sorted(keywords.spans(text), reverse=True):  # from the end, so positions stay true
        job, here = said.get(name), text[start:end]
        # a hyphenated word ("LLM-integrated") would read badly with another spelling inside it
        if not job or here.lower() in job or text[max(0, start - 1):start] == "-" or text[end:end + 1] == "-":
            continue
        for group in SPELLINGS.get(name, []):
            if here.lower() not in (g.lower() for g in group):
                continue
            new = next((g for g in group if g.lower() in job), None)
            if new:
                if new[:1].islower() and (not text[:start].strip() or text[:start].rstrip().endswith((".", ":"))):
                    new = new[0].upper() + new[1:]
                text = text[:start] + new + text[end:]
                used.append(new)
    return text, list(dict.fromkeys(reversed(used)))
