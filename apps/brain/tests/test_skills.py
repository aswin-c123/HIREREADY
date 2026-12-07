"""The rules that pick interview questions: which skills, which level, what order."""
import random

import pytest

from brain import skills
from brain.plan import build_plan_graph, make_plan, mix, clean_key_points
from brain.fake import FakeLLM

FULL = """Full Stack Developer
We build our product with React on the front end and Node.js and PostgreSQL on the back end.
Requirements: strong JavaScript, REST APIs, Git.
Nice to have: Docker, AWS."""
SYS = """Senior Systems Engineer
Storage engine. On-disk layout, compression, tree structures.
Strong Go. Or strong systems work in C++ with real interest in Go.
Distributed systems fundamentals. Concurrency, consistency, failure modes, and networking.
Nice to have: Rust."""
RESUME = "Student. Built a job portal with Django and Python, with MySQL tables."
ORDER = skills.LEVELS.index


def names(picks):
    return [p.skill.id for p in picks]


def test_every_bank_question_is_usable():
    bank = skills.bank()
    seen = set()
    for s in bank.values():
        assert s.questions.get("basic") or s.questions.get("intermediate"), s.id
        for level, qs in s.questions.items():
            assert level in skills.LEVELS
            for q in qs:
                assert q.id not in seen, q.text
                seen.add(q.id)
                assert len(q.text.split()) <= 40, q.text
                assert clean_key_points(list(q.points)) == list(q.points), q.text
                assert q.answer and q.follow_up


def test_every_family_skill_exists():
    for _, _, core in skills.FAMILIES:
        for tier in skills.TIERS:
            assert all(c == "@lang" or c in skills.bank() for c in core[tier])


@pytest.mark.parametrize("text, expected", [
    ("We write Go services.", ["go"]),
    ("Golang experience", ["go"]),
    ("Go to market fast and go beyond.", []),
    ("You react quickly and express ideas; the rest is easy.", []),
    ("Java and JavaScript", ["java", "javascript"]),
    ("Node.js", ["nodejs"]),
])
def test_skill_names_are_not_confused_with_english(text, expected):
    assert sorted(f.id for f in skills.find_skills(text)) == sorted(expected)


def test_nice_to_have_is_marked_optional():
    found = {f.id: f for f in skills.find_skills(FULL)}
    assert found["devops"].optional and found["cloud"].optional and not found["react"].optional


@pytest.mark.parametrize("jd, role, chosen, expected", [
    ("Freshers welcome.", "Developer", "auto", "fresher"),
    ("0-1 years of experience", "Developer", "auto", "fresher"),
    ("2+ years of experience with Java", "Developer", "auto", "mid"),
    ("At least 5 years experience", "Developer", "auto", "senior"),
    ("We have existed for 10 years.", "Junior Developer", "auto", "fresher"),
    ("Great team.", "Senior Systems Engineer", "auto", "senior"),
    ("5 years of experience", "Senior Developer", "fresher", "fresher"),
])
def test_level_is_read_from_the_job_and_the_choice_wins(jd, role, chosen, expected):
    assert skills.level_tier(chosen, role, jd, "unknown")[0] == expected


def test_fresher_full_stack_starts_with_the_basics_of_the_web():
    picks = skills.ladder("Full Stack Developer", FULL, RESUME, "fresher", 6, random.Random(1))
    assert len(picks) == 6
    assert {"javascript", "react", "nodejs", "html", "sql"} <= set(names(picks))
    assert names(picks)[0] == "html"  # the front end comes first
    assert sum(p.question.level == "basic" for p in picks) >= 4


def test_experienced_gets_harder_questions_than_a_fresher():
    def score(tier):
        total = sum(ORDER(p.question.level) for seed in range(5) for p in skills.ladder("Full Stack Developer", FULL, RESUME, tier, 10, random.Random(seed)))
        return total / 50
    assert score("fresher") < score("mid") < score("senior")


def test_the_jobs_main_language_and_its_heart_are_asked():
    picks = skills.ladder("Senior Systems Engineer", SYS, RESUME, "senior", 10, random.Random(2))
    got = names(picks)
    assert got.count("go") >= 2
    assert "db-internals" in got and "distributed-systems" in got and "html" not in got


def test_difficulty_never_falls_within_a_skill_and_nothing_repeats():
    for tier in skills.TIERS:
        for slots in (4, 6, 10, 13, 18):
            picks = skills.ladder("Full Stack Developer", FULL, RESUME, tier, slots, random.Random(slots))
            assert len(picks) == slots and len({p.question.id for p in picks}) == slots
            for sid in set(names(picks)):
                levels = [ORDER(p.question.level) for p in picks if p.skill.id == sid]
                assert levels == sorted(levels), (tier, slots, sid)
            # all questions of a skill stay together
            runs = [s for i, s in enumerate(names(picks)) if i == 0 or names(picks)[i - 1] != s]
            assert len(runs) == len(set(runs))


def test_questions_asked_before_are_not_asked_again_while_others_remain():
    first = skills.ladder("Full Stack Developer", FULL, RESUME, "fresher", 6, random.Random(1))
    again = skills.ladder("Full Stack Developer", FULL, RESUME, "fresher", 6, random.Random(1), {p.question.id for p in first})
    assert not {p.question.id for p in first} & {p.question.id for p in again}


@pytest.mark.parametrize("kind", ["technical", "mixed", "hr"])
@pytest.mark.parametrize("n", [10, 15, 20])
def test_the_mix_fills_the_interview(kind, n):
    assert sum(mix(kind, n)) == n - 2
    assert (mix(kind, n)[0] == 0) == (kind == "hr")


@pytest.mark.parametrize("kind", ["technical", "mixed", "hr"])
async def test_a_thin_resume_still_gets_the_full_number_of_questions(kind):
    thin = "Asha Rao. Final year student of computer science who likes building things and learning new tools. " * 2
    for n in (10, 15, 20):
        out = await make_plan(build_plan_graph(FakeLLM()), jd_text=FULL, resume_text=thin, kind=kind, n=n, seed=1)
        assert len(out["topics"]) == n == len({t["question"] for t in out["topics"]}), (kind, n)


async def test_a_skill_the_model_missed_still_appears_in_the_requirements():
    out = await make_plan(build_plan_graph(FakeLLM()), jd_text=SYS, resume_text=RESUME * 3, kind="technical", n=10, seed=1)
    names_ = {r["name"].lower(): r for r in out["analysis"]["requirements"]}
    assert "go" in names_ and names_["go"]["state"] == "not_found"
    assert out["analysis"]["level"] == "senior"
    assert any(t["title"] == "Go" for t in out["topics"])


def test_a_mongodb_job_asks_about_documents_not_tables():
    jd = "Full Stack Developer. React, Node.js and MongoDB."
    got = names(skills.ladder("Full Stack Developer", jd, "", "fresher", 6, random.Random(1)))
    assert "nosql" in got and "sql" not in got


async def test_stand_in_languages_are_not_asked_when_the_main_one_is():
    class Lists(FakeLLM):
        async def chat_json(self, name, messages, schema, **kw):
            if name == "intake_jd":
                from brain.llm import Trace
                reqs = [{"name": n, "must_have": True} for n in ["C", "C++", "Rust", "compression"]]
                return {"role": "Senior Systems Engineer", "level": "senior", "requirements": reqs}, Trace(name, 1, "x", 0, True)
            return await super().chat_json(name, messages, schema, **kw)

    out = await make_plan(build_plan_graph(Lists()), jd_text=SYS.replace("work in C++", "work in C, C++ or Rust"), resume_text=RESUME * 3, kind="technical", n=15, seed=1)
    written = [t["title"] for t in out["topics"] if t["source"] == "Job description"]
    assert written == ["compression"]


def test_what_the_job_names_is_asked_before_what_it_does_not():
    jd = SYS.replace("Nice to have: Rust.", "Query and APIs. Caching matters. You run Kubernetes on AWS.")
    got = names(skills.ladder("Senior Systems Engineer", jd, "", "senior", 9, random.Random(3)))
    assert {"go", "db-internals", "distributed-systems", "concurrency", "caching", "rest-api", "networking", "devops", "cloud"} == set(got)


@pytest.mark.parametrize("tier", skills.TIERS)
def test_the_interview_starts_basic_and_climbs(tier):
    picks = skills.ladder("Senior Systems Engineer", SYS, "", tier, 8, random.Random(4))
    levels = [ORDER(p.question.level) for p in picks]
    assert levels[0] == 0 and levels[-1] >= 1 and levels[-1] == max(levels)
    if tier == "senior":
        assert levels[-1] == 2


def test_ten_questions_are_mostly_about_the_job():
    assert mix("mixed", 10) == (6, 1, 1) and mix("technical", 10) == (7, 1, 0)


def test_a_fresher_gets_the_same_core_subjects_only_easier():
    jd = SYS.replace("Nice to have: Rust.", "Query and APIs. Caching matters. You run Kubernetes on AWS.")
    got = names(skills.ladder("Systems Engineer", jd, "", "fresher", 6, random.Random(3)))
    assert {"go", "db-internals", "distributed-systems"} <= set(got) and "cloud" not in got
