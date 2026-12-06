"""The planning graph (LangGraph): read the job and the resume, find the gaps, and build the interview plan.

    intake_jd -> intake_resume -> ground -> gap -> compose -> write_questions -> finalize

Reliability rules, enforced in code and not only in prompts:
  * every quote taken from the resume must be found in the resume text, or it is dropped;
  * every requirement taken from the job must share words with the job text, or it is dropped;
  * a question the model writes must pass checks, otherwise a plain template question is used instead;
  * a failed model call never fails the plan, it falls back to a template and records a warning.
"""
from __future__ import annotations

import hashlib
import operator
import re
from typing import Annotated, Any, TypedDict

from langgraph.graph import END, START, StateGraph

from . import hrbank
from .llm import LLM, LLMError, Trace
from .textutil import best_line, content_words, norm, overlap, quote_in, sentence_count, trim_words, word_count


class PlanState(TypedDict, total=False):
    jd_text: str
    resume_text: str
    kind: str
    n: int
    bank: list[dict]
    jd: dict
    resume: dict
    requirements: list[dict]
    slots: list[dict]
    topics: list[dict]
    warnings: Annotated[list[str], operator.add]
    trace: Annotated[list[dict], operator.add]


JD_SCHEMA = {
    "type": "object",
    "properties": {
        "role": {"type": "string"},
        "level": {"type": "string", "enum": ["fresher", "junior", "mid", "senior", "unknown"]},
        "requirements": {
            "type": "array", "maxItems": 8,
            "items": {"type": "object", "properties": {"name": {"type": "string"}, "must_have": {"type": "boolean"}}, "required": ["name", "must_have"]},
        },
    },
    "required": ["role", "level", "requirements"],
}
RESUME_SCHEMA = {
    "type": "object",
    "properties": {
        "skills": {"type": "array", "maxItems": 20, "items": {"type": "string"}},
        "projects": {
            "type": "array", "maxItems": 4,
            "items": {"type": "object", "properties": {"name": {"type": "string"}, "quote": {"type": "string"}}, "required": ["name", "quote"]},
        },
        "claims": {"type": "array", "maxItems": 4, "items": {"type": "object", "properties": {"quote": {"type": "string"}}, "required": ["quote"]}},
    },
    "required": ["skills", "projects", "claims"],
}
QUESTION_SCHEMA = {
    "type": "object",
    "properties": {"question": {"type": "string"}, "key_points": {"type": "array", "minItems": 3, "maxItems": 4, "items": {"type": "string"}}},
    "required": ["question", "key_points"],
}


IMPERATIVE = {"explain": "Explains", "describe": "Describes", "mention": "Mentions", "give": "Gives", "name": "Names", "state": "States", "define": "Defines",
              "list": "Lists", "show": "Shows", "say": "Says", "identify": "Identifies", "discuss": "Discusses", "use": "Uses", "compare": "Compares"}
BAD_START = {"i", "i'm", "it", "it's", "the", "my", "we", "they", "there", "this", "that", "a", "an", "you", "your"}


def clean_key_points(kps: list) -> list[str] | None:
    """Key points must read as what a good answer does ("Explains ..."). Returns None if they do not."""
    out = []
    for k in kps:
        k = str(k).strip().rstrip(".")
        w = k.split()
        if len(w) < 3:
            return None
        first = w[0].lower()
        if first in BAD_START:
            return None
        if first in IMPERATIVE:
            k = IMPERATIVE[first] + " " + " ".join(w[1:])
        out.append(k[0].upper() + k[1:])
    return out


def req_overlap(name: str, text: str) -> float:
    """How much of a requirement the text mentions; "Java or Python" counts if either is there."""
    alts = _split_alternatives(name) or [name]
    return max(overlap(a, text) for a in alts)


def _trace(t: Trace) -> list[dict]:
    return [t.as_dict()]


def _fail_trace(name: str, why: str) -> list[dict]:
    return [Trace(name, 0, "", -1, False, 0, why[:120]).as_dict()]


def _is_soft(name: str) -> bool:
    n = name.lower()
    return any(w in n for w in hrbank.SOFT_WORDS)


def _split_alternatives(name: str) -> list[str]:
    parts = re.split(r"\s+or\s+|\s*/\s*|,|\s+and\s+|\s*\(|\)", name, flags=re.I)
    return [p.strip() for p in parts if len(p.strip()) >= 2]


def fallback_claims(resume_text: str) -> list[str]:
    """Used when the model finds no projects: the longest bullet-like lines of the resume."""
    lines = [ln.strip(" -*•\t") for ln in re.split(r"[\r\n]+", resume_text)]
    lines = [ln for ln in lines if 8 <= len(ln.split()) <= 40]
    lines.sort(key=lambda s: (any(ch.isdigit() for ch in s), len(s)), reverse=True)
    return lines[:3]


# --------------------------------------------------------------------------------------------------
def _rank_bank(bank: list[dict], context: str) -> list[dict]:
    """Core CS questions that touch the job description or resume come first, and no topic repeats while others remain."""
    ctx = content_words(context)
    scored = sorted(enumerate(bank), key=lambda ib: (-len(content_words(ib[1].get("topic", "") + " " + ib[1].get("stem", "")) & ctx), ib[0]))
    seen: set[str] = set()
    first, rest = [], []
    for _, b in scored:
        (rest if b.get("topic") in seen else first).append(b)
        seen.add(b.get("topic"))
    return first + rest


def build_plan_graph(llm: LLM):
    async def intake_jd(s: PlanState) -> dict:
        jd = s["jd_text"][:3500]
        msgs = [
            {"role": "system", "content": "You read a job description and return JSON. role is the job title. level is fresher, junior, mid, senior or unknown. "
                                          "requirements lists at most 8 skills or abilities the job asks for, each a short name of one to four words, copied from the text. "
                                          "must_have is true only for required skills, false for nice to have."},
            {"role": "user", "content": "JOB DESCRIPTION:\n" + jd},
        ]

        def check(d: dict) -> str | None:
            if not str(d.get("role", "")).strip():
                return "no role"
            if not d.get("requirements"):
                return "no requirements"
            return None

        try:
            data, t = await llm.chat_json("intake_jd", msgs, JD_SCHEMA, check=check, temperature=0.1, max_tokens=350)
        except LLMError as e:
            return {"jd": {"role": "the role", "level": "unknown", "requirements": []}, "warnings": ["We could not read the job description fully."], "trace": _fail_trace("intake_jd", str(e))}
        return {"jd": data, "trace": _trace(t)}

    async def intake_resume(s: PlanState) -> dict:
        msgs = [
            {"role": "system", "content": "You read a resume and return JSON. skills: skills named in the resume. projects: up to 4 projects or jobs, each with a name and a quote, "
                                          "where quote is one line copied exactly from the resume. claims: up to 4 achievements or responsibilities, each a quote copied exactly from the resume. "
                                          "Never write anything that is not in the resume."},
            {"role": "user", "content": "RESUME:\n" + s["resume_text"][:5000]},
        ]
        try:
            data, t = await llm.chat_json("intake_resume", msgs, RESUME_SCHEMA, temperature=0.1, max_tokens=500)
        except LLMError as e:
            return {"resume": {"skills": [], "projects": [], "claims": []}, "warnings": ["We could not fully read your resume, so questions about it are simpler."], "trace": _fail_trace("intake_resume", str(e))}
        return {"resume": data, "trace": _trace(t)}

    async def ground(s: PlanState) -> dict:
        """Throw away anything the model said that the texts do not contain."""
        resume_text, jd_text = s["resume_text"], s["jd_text"]
        dropped = 0
        skills = []
        for sk in s["resume"].get("skills", []):
            sk = str(sk).strip()
            if sk and quote_in(sk, resume_text) and sk.lower() not in [x.lower() for x in skills]:
                skills.append(sk)
            else:
                dropped += 1

        def ground_quote(q: str) -> str | None:
            q = str(q).strip()
            if quote_in(q, resume_text):
                return q
            return best_line(q, resume_text)

        projects: list[dict] = []
        for p in s["resume"].get("projects", []):
            q = ground_quote(p.get("quote", ""))
            if q and q not in [x["quote"] for x in projects]:
                projects.append({"name": str(p.get("name", "")).strip()[:60] or "your project", "quote": q})
            else:
                dropped += 1
        claims: list[str] = []
        for c in s["resume"].get("claims", []):
            q = ground_quote(c.get("quote", ""))
            if q and q not in claims:
                claims.append(q)
            else:
                dropped += 1
        warnings: list[str] = []
        if not projects and not claims:
            claims = fallback_claims(resume_text)
            if claims:
                warnings.append("We could not find clearly labelled projects, so questions use the longest lines of your resume.")
            else:
                warnings.append("Your resume has little text we could use, so most questions will come from the job description.")
        reqs: list[dict] = []
        for r in s["jd"].get("requirements", []):
            name = re.sub(r"\s+", " ", str(r.get("name", ""))).strip(" .,-")[:40]
            if not name or name.lower() in [x["name"].lower() for x in reqs]:
                continue
            if overlap(name, jd_text) < 0.5:
                dropped += 1
                continue
            reqs.append({"name": name, "must_have": bool(r.get("must_have"))})
        return {"resume": {"skills": skills, "projects": projects, "claims": claims}, "requirements": reqs, "warnings": warnings,
                "trace": [{"name": "ground", "ms": 0, "model": "", "level": -1, "ok": True, "tokens": 0, "note": f"dropped {dropped} ungrounded items"}]}

    async def gap(s: PlanState) -> dict:
        """How well the resume shows each requirement. Counting words, no model."""
        text = norm(s["resume_text"])
        out = []
        for r in s["requirements"]:
            name = r["name"]
            if _is_soft(name):
                out.append({**r, "state": "soft", "note": "Judged in the interview", "evidence": ""})
                continue
            hits, evidence = 0, ""
            for alt in _split_alternatives(name):
                a = norm(alt)
                prefix = "[a-z]*" if a.isalpha() and len(a) >= 3 else ""
                found = len(re.findall(rf"(?<![a-z0-9]){prefix}{re.escape(a)}(?![a-z0-9])", text))
                if found:
                    hits += found
                    if not evidence:
                        for line in re.split(r"[\r\n]+", s["resume_text"]):
                            if a in norm(line):
                                evidence = line.strip(" -*•\t")[:140]
                                break
            if hits >= 2:
                out.append({**r, "state": "shown", "note": evidence or "Mentioned several times", "evidence": evidence})
            elif hits == 1:
                out.append({**r, "state": "weak", "note": (("Mentioned once: " + evidence) if evidence else "Mentioned once, no detail"), "evidence": evidence})
            else:
                out.append({**r, "state": "not_found", "note": "Not on your resume", "evidence": ""})
        return {"requirements": out}

    async def compose(s: PlanState) -> dict:
        """Choose which topics the interview covers, in order. Deterministic."""
        kind, n = s["kind"], max(5, min(12, s["n"]))
        res = s["resume"]
        projects = [{"type": "resume", "project": p} for p in res["projects"]]
        if not projects:
            projects = [{"type": "resume", "project": {"name": "your experience", "quote": q}} for q in res["claims"]]
        claims_left = [c for c in res["claims"] if c not in [p["project"]["quote"] for p in projects]]
        tech = [r for r in s["requirements"] if r["state"] != "soft"]
        # probe thin evidence first, then what is shown, then what is missing; must-haves before nice-to-haves
        order = {"weak": 0, "shown": 1, "not_found": 2}
        tech.sort(key=lambda r: (not r["must_have"], order.get(r["state"], 3)))
        dsa_req = next((r for r in tech if re.search(r"data structure|algorithm|dsa|problem", r["name"], re.I)), None)
        jd_items = [{"type": "jd", "req": r} for r in tech if r is not dsa_req]
        bank = _rank_bank(list(s.get("bank", [])), s["jd_text"] + " " + s["resume_text"])
        corecs = [{"type": "corecs", "bank": b} for b in bank]
        seq: list[dict] = [{"type": "hr", "key": "intro"}]
        r, j, c = 0, 0, 0

        def take(lst: list, i: int):
            return lst[i] if i < len(lst) else None

        hr_pick = hrbank.HR_ORDER.get(kind, hrbank.HR_ORDER["technical"])
        if kind == "hr":
            plan = ["why_role", "resume", "strengths", "teamwork", "conflict", "resume", "weakness", "failure", "goals"]
        elif kind == "mixed":
            plan = ["resume", "jd", "corecs", "dsa", "hr", "jd", "hr", "resume", "corecs", "hr"]
        else:
            plan = ["resume", "jd", "jd", "corecs", "dsa", "hr", "resume", "jd", "corecs", "hr"]
        hr_i = 0
        for step in plan:
            if len(seq) >= n - 1:
                break
            if step == "resume":
                it = take(projects, r) or ({"type": "resume", "project": {"name": "your experience", "quote": claims_left[c]}} if c < len(claims_left) else None)
                if it:
                    seq.append(it)
                    if take(projects, r):
                        r += 1
                    else:
                        c += 1
            elif step == "jd":
                it = take(jd_items, j)
                if it:
                    seq.append(it)
                    j += 1
            elif step == "corecs":
                it = take(corecs, len([x for x in seq if x["type"] == "corecs"]))
                if it:
                    seq.append(it)
            elif step == "dsa":
                seq.append({"type": "dsa", "req": dsa_req})
            elif step == "hr":
                if hr_i < len(hr_pick):
                    seq.append({"type": "hr", "key": hr_pick[hr_i]})
                    hr_i += 1
            elif step in hrbank.HR:
                seq.append({"type": "hr", "key": step})
        # top up with HR questions, then any remaining requirement, until n - 1 are chosen
        for key in ("strengths", "goals", "weakness", "why_role"):
            if len(seq) >= n - 1:
                break
            if not any(x.get("key") == key for x in seq):
                seq.append({"type": "hr", "key": key})
        seq = seq[: n - 1] + [{"type": "hr", "key": "closing"}]
        return {"slots": seq}

    async def write_questions(s: PlanState) -> dict:
        level = s["jd"].get("level", "unknown")
        role = str(s["jd"].get("role", "the role"))
        topics: list[dict] = []
        warnings: list[str] = []
        traces: list[dict] = []
        dsa_topic = hrbank.DSA_TOPICS[int(hashlib.sha1(s["jd_text"].encode()).hexdigest(), 16) % len(hrbank.DSA_TOPICS)]

        async def ask(name: str, instruction: str, material: str, check_text: str | None = None):
            msgs = [
                {"role": "system", "content": "You write one question for a spoken job interview, and what a good answer contains. The question is read aloud: at most 2 short sentences, "
                                              "under 40 words, plain English, no lists, no options. key_points are 3 or 4 short statements of what a good answer does, each starting with a verb such as Explains, Names, Gives, Mentions or Describes (5 to 14 words each), never first person. " + instruction},
                {"role": "user", "content": material},
            ]

            def check(d: dict) -> str | None:
                q = str(d.get("question", "")).strip()
                if "?" not in q and not re.match(r"(?i)^(explain|describe|walk me|tell me)", q):
                    return "not a question"
                if word_count(q) > 50 or sentence_count(q) > 3:
                    return "too long"
                if re.search(r"(?i)\b(option|following|choose one|a\)|b\))", q):
                    return "refers to options"
                kp = d.get("key_points") or []
                if not 3 <= len(kp) <= 4 or clean_key_points(kp) is None:
                    return "bad key points"
                d["key_points"] = clean_key_points(kp)
                return None

            try:
                data, t = await llm.chat_json(name, msgs, QUESTION_SCHEMA, check=check, temperature=0.4, max_tokens=260)
                traces.extend(_trace(t))
                return data
            except LLMError as e:
                traces.extend(_fail_trace(name, str(e)))
                return None

        for i, slot in enumerate(s["slots"]):
            t = slot["type"]
            base: dict[str, Any] = {"id": i, "enabled": True, "quote": None, "requirement": None, "reference": None}
            if t == "hr":
                h = hrbank.HR[slot["key"]]
                grading = "none" if slot["key"] == "closing" else "ai"
                topics.append({**base, "kind": "closing" if slot["key"] == "closing" else ("intro" if slot["key"] == "intro" else "hr"), "title": h["title"],
                               "source": "HR list", "grading": grading, "question": h["question"], "key_points": list(h["key_points"]),
                               "why": {"intro": "Opens the interview and ties you to the job", "closing": "Closes the interview"}.get(slot["key"], "A common question in real interviews")})
            elif t == "resume":
                p = slot["project"]
                name = p["name"]
                quote = p["quote"]
                got = await ask(f"q_resume_{i}", f"The candidate is applying for {role}. Ask about the resume line, using its own words. The candidate already told you WHAT they built, so never ask what they built or did. Ask why they made one specific decision, how one specific part works, what went wrong and how they fixed it, or what they would change. Do not invent details.",
                                f"RESUME LINE: {quote}")
                use_model = bool(got) and overlap(got["question"], quote + " " + name) >= 0.15
                if use_model:
                    question, kp = got["question"].strip(), None
                else:
                    question = f"You wrote: {trim_words(quote, 22)}. Can you walk me through it: what you built, what your part was, and one decision you made?"
                    kp = None
                topics.append({**base, "kind": "resume", "title": name if len(name) > 3 else "Your resume", "source": "Your resume", "grading": "ai", "question": question,
                               "key_points": ["Explains what it is and what problem it solves", "Explains their own part and decisions", "Gives a concrete detail such as a tool, number or trade-off", "Mentions a problem and how they solved it"],
                               "why": "Your resume: " + trim_words(quote, 16), "quote": quote})
            elif t == "jd":
                req = slot["req"]
                ev = req.get("evidence") or ""
                got = await ask(f"q_jd_{i}", f"The candidate is applying for {role} ({level} level). Ask a practical question about the skill that a {level} candidate can answer: start with How would you, What would you do if, or Why would you, about a specific situation in this role. Never ask them to define or explain the skill in their own words. If resume evidence is given, you may refer to it.",
                                f"SKILL: {req['name']}\nRESUME EVIDENCE: {ev or 'none'}")
                question = got["question"].strip() if got and overlap(req["name"], got["question"]) >= 0.3 else f"Tell me how you have used {req['name']}, or how you would apply it in this role."
                kp = got["key_points"] if got and overlap(req["name"], got["question"]) >= 0.3 else ["Defines the idea correctly", "Gives a practical example", "Mentions a trade-off or a common mistake"]
                topics.append({**base, "kind": "jd", "title": req["name"], "source": "Job description", "grading": "ai", "question": question, "key_points": kp,
                               "why": f"The job asks for {req['name']}. " + (req["note"] if req["state"] != "soft" else ""), "requirement": req["name"]})
            elif t == "dsa":
                req = slot.get("req")
                got = await ask(f"q_dsa_{i}", f"Ask a short conceptual question for a {level} candidate, not a coding task.", f"TOPIC: {dsa_topic}")
                question = got["question"].strip() if got else f"Can you explain {dsa_topic.split(' and ')[0]} and when you would use it?"
                kp = got["key_points"] if got else ["Explains how it works", "Gives its time cost or main trade-off", "Gives a real use"]
                topics.append({**base, "kind": "dsa", "title": "Data structures", "source": "Job description" if req else "AI-written", "grading": "ai", "question": question,
                               "key_points": kp, "why": ("The job asks for " + req["name"] + ". " if req else "A common round for freshers. ") + "Chosen from topics most interviews cover.",
                               "requirement": req["name"] if req else None})
            elif t == "corecs":
                b = slot["bank"]
                got = await ask(f"q_cs_{i}", "Turn the exam question into an open question to ask out loud, with no options. Base key_points only on the given answer and explanation.",
                                f"EXAM QUESTION: {b['stem']}\nCORRECT ANSWER: {b['answer']}\nEXPLANATION: {b['explanation']}")
                if got and not re.search(r"(?i)following|option", got["question"]):
                    topics.append({**base, "kind": "corecs", "title": b.get("topic") or "Core CS", "source": "Core CS bank", "grading": "reference", "question": got["question"].strip(),
                                   "key_points": got["key_points"], "reference": {"bank_id": b["id"], "answer": b["answer"], "explanation": b["explanation"]},
                                   "why": "A common fresher round. Graded against a stored explanation."})
                else:
                    topics.append({**base, "kind": "jd", "title": b.get("topic") or "Core CS", "source": "AI-written", "grading": "ai",
                                   "question": f"Can you explain {b.get('topic') or 'an operating systems concept'} in your own words and give an example?",
                                   "key_points": ["Defines the idea correctly", "Gives a practical example", "Mentions a trade-off or common mistake"], "why": "A common fresher round."})
                    warnings.append("One Core CS question could not be prepared, so a general one was used.")
        return {"topics": topics, "warnings": warnings, "trace": traces}

    async def finalize(s: PlanState) -> dict:
        for i, t in enumerate(s["topics"]):
            t["id"] = i
        return {}

    g = StateGraph(PlanState)
    for name, fn in [("intake_jd", intake_jd), ("intake_resume", intake_resume), ("ground", ground), ("gap", gap),
                     ("compose", compose), ("write_questions", write_questions), ("finalize", finalize)]:
        g.add_node(name, fn)
    g.add_edge(START, "intake_jd")
    for a, b in [("intake_jd", "intake_resume"), ("intake_resume", "ground"), ("ground", "gap"), ("gap", "compose"),
                 ("compose", "write_questions"), ("write_questions", "finalize")]:
        g.add_edge(a, b)
    g.add_edge("finalize", END)
    return g.compile()


async def make_plan(graph, *, jd_text: str, resume_text: str, kind: str, n: int, bank: list[dict]) -> dict:
    out = await graph.ainvoke({"jd_text": jd_text, "resume_text": resume_text, "kind": kind, "n": n, "bank": bank, "warnings": [], "trace": []})
    reqs = [{"name": r["name"], "must_have": r["must_have"], "state": r["state"], "note": r["note"]} for r in out["requirements"]]
    return {
        "analysis": {"role": out["jd"].get("role", ""), "level": out["jd"].get("level", "unknown"), "requirements": reqs,
                     "claims": out["resume"]["claims"] or [p["quote"] for p in out["resume"]["projects"]],
                     "skills": out["resume"]["skills"], "projects": out["resume"]["projects"]},
        "topics": out["topics"],
        "warnings": [w for w in out.get("warnings", []) if w],
        "trace": out.get("trace", []),
    }
