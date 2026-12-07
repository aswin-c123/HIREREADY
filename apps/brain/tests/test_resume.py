"""The resume review: nothing is lost, nothing is invented, and the score cannot be gamed. The resume is made up."""
import asyncio
import copy
import re

import pytest

from brain.extract import extract_resume
from brain.llm import LLMError, Trace
from brain.resume import keywords, render, score, suggest, wording
from brain.resume.parse import doc_lines, lost_words, parse

# the traits that broke real files: the name fused with the city, private-use bullet symbols, wrapped lines
RESUME = """MEERA CKollam, Kerala
meera.c@example.com | +91 90000 12345 | github.com/meerac
SUMMARY
Information Technology graduate with strong interest in web back ends. Solved 150+ coding problems and built REST APIs
in Python for two college applications.
TECHNICAL SKILLS
Languages: Python, Java, SQL
Backend: Django, REST APIs
Databases: MySQL
Tools: Git, Postman
EXPERIENCE
Software Intern | Acme Retail | Jan 2026 - May 2026
 Worked with the store team to collect order problems and fix 12 defects in the billing screens.
 Developed REST APIs in Django for products and orders that the mobile app calls every day, with
validation on every field.
 Explored Docker for running the services.
PROJECTS
Library Portal | Django, MySQL
 Built a portal where 300 students search and reserve books.
 Designed the MySQL tables and wrote queries for overdue reports.
EDUCATION
B.Tech Information Technology, Model Engineering College, 2022 - 2026
"""
JOB = """Backend Developer
Requirements:
Strong Python and Django or Flask.
REST APIs, PostgreSQL, Redis, Docker, unit testing, Git.
Good communication.
Nice to have:
AWS, Kubernetes.
Perks:
Free Java coffee and React workshops.
"""
ROLE = "Backend Developer"


@pytest.fixture(scope="module")
def doc():
    return parse(RESUME)


@pytest.fixture(scope="module")
def wanted():
    return keywords.job_keywords(JOB, ROLE)


def entry(doc, text):
    return next(e for s in doc["sections"] for e in s.get("entries", []) if text in e["head"][0])


def by_type(items, kind):
    return [s for s in items if s["type"] == kind]


# ---------------------------------------------------------------------------------------------- reading
def test_nothing_is_lost_and_the_shape_is_right(doc):
    assert lost_words(RESUME, doc) == []
    assert doc["name"] == "MEERA C"
    assert doc["contact"][0].startswith("Kollam")
    assert [s["key"] for s in doc["sections"]] == ["summary", "skills", "experience", "projects", "education"]
    work = entry(doc, "Software Intern")
    assert len(work["bullets"]) == 3
    assert work["bullets"][1]["text"].endswith("with validation on every field.")


def test_bullets_survive_lost_markers():
    text = "A B\na@example.com\nEXPERIENCE\nIntern | Acme\n Built a tool that reads 40 files a day.\n Wrote tests for the tool and fixed what they found."
    d = parse(text)
    assert [len(e["bullets"]) for s in d["sections"] for e in s["entries"]] == [2]
    assert lost_words(text, d) == []


def test_job_keywords_know_required_optional_choice_and_noise(wanted):
    by = {k["name"]: k for k in wanted}
    assert by["Python"]["required"] and by["Python"]["weight"] == 3
    assert not by["AWS"]["required"] and by["AWS"]["weight"] == 1
    assert by["Django"]["group"] and by["Django"]["group"] == by["Flask"]["group"]
    assert "Java" not in by and "React" not in by  # named only under perks


def test_an_initial_is_not_the_c_language(doc):
    c = keywords.job_keywords("Requirements: C, C++ and Linux.", "Systems Engineer")
    assert {k["name"]: k["state"] for k in score.keyword_states(doc, c)}["C"] == "missing"
    assert "Go" not in keywords.find("We go to market fast")


# ---------------------------------------------------------------------------------------------- scoring
def test_the_score_is_steady_and_adds_up(doc, wanted):
    a, b = score.score(doc, wanted, ROLE), score.score(doc, wanted, ROLE)
    assert a == b
    assert a["total"] == sum(p["got"] for p in a["parts"])
    assert [p["of"] for p in a["parts"]] == [45, 20, 20, 15]
    states = {k["name"]: k["state"] for k in a["keywords"]}
    assert states["Django"] == "found" and states["Flask"] == "covered" and states["Redis"] == "missing"


def test_repeating_a_keyword_earns_nothing(doc, wanted):
    stuffed = copy.deepcopy(doc)
    group = next(s for s in stuffed["sections"] if s["key"] == "skills")["groups"][0]
    before = score.score(stuffed, wanted, ROLE)["total"]
    group["items"] += ["Python", "Django", "Git"] * 20
    assert score.score(stuffed, wanted, ROLE)["total"] <= before


def test_a_skill_used_in_work_counts_more_than_one_listed(doc, wanted):
    listed, used = copy.deepcopy(doc), copy.deepcopy(doc)
    next(s for s in listed["sections"] if s["key"] == "skills")["groups"][0]["items"].append("Redis")
    entry(used, "Library")["bullets"].append({"id": "x", "text": "Cached searches in Redis."})
    kw = lambda d: score.score(d, wanted, ROLE)["parts"][0]["got"]  # noqa: E731
    assert kw(doc) < kw(listed) < kw(used)


# ---------------------------------------------------------------------------------------------- suggestions
def test_every_written_line_opens_strongly():
    lines = list(suggest.bullet_bank().values()) + [b for p in suggest.project_bank() for b in p["bullets"]]
    assert [x for x in lines if not score.strong_opening(x)] == []
    assert set(suggest.bullet_bank()) <= set(keywords.terms())
    openings = {re.match(r"[A-Za-z]+", b).group(0) for p in suggest.project_bank() for b in p["bullets"]}
    assert openings <= set(suggest._ING)  # each has an "in progress" form


@pytest.mark.parametrize("title", ["Golang Developer", "Java Developer", "Software Engineer", "Associate Engineer", "Full Stack Developer",
                                   "Data Analyst", "QA Engineer", "DevOps Engineer", "Machine Learning Engineer", "React Developer", "Systems Engineer"])
def test_every_common_title_gets_a_project_idea(doc, wanted, title):
    assert suggest.project_ideas(doc, wanted, title), title


@pytest.mark.parametrize("title, job, first", [
    ("QA Engineer", "Requirements: manual testing, test cases, Selenium, API testing, test automation, Java.", "API and browser test suite"),
    ("Data Analyst", "Requirements: SQL, Excel, Tableau, Python, statistics, data analysis.", "Sales data pipeline"),
    ("DevOps Engineer", "Requirements: AWS, Docker, Kubernetes, Terraform, CI/CD, Linux, monitoring.", "Deployment platform for a small service"),
    ("Machine Learning Engineer", "Requirements: Python, machine learning, Scikit-Learn, Pandas, Docker.", "Model serving service"),
])
def test_the_project_idea_fits_the_job(doc, title, job, first):
    ideas = suggest.project_ideas(doc, keywords.job_keywords(job, title), title)
    assert ideas and ideas[0]["name"] == first
    assert not any("{" in line for p in ideas for line in p["bullets"])


def test_new_things_are_marked_and_need_their_blanks(doc, wanted):
    items = suggest.static_suggestions(doc, wanted, ROLE)
    new = [s for s in items if s["kind"] == "new"]
    assert {s["type"] for s in new} == {"skill", "bullet", "project"}
    assert [s for s in items if s["kind"] == "same"] == [items[0]]
    line = next(s for s in by_type(items, "bullet") if s["blanks"])
    original = copy.deepcopy(doc)
    nothing = suggest.apply(doc, wanted, items, {})
    assert nothing["doc"] == doc and nothing["missing_blanks"] == 0
    empty = suggest.apply(doc, wanted, items, {"on": {line["id"]: []}})
    assert empty["missing_blanks"] == len(line["blanks"])
    filled = suggest.apply(doc, wanted, items, {"on": {line["id"]: ["40"] * len(line["blanks"])}})
    assert filled["missing_blanks"] == 0 and not any("[" in x for x in doc_lines(filled["doc"]))
    assert doc == original


def test_a_new_line_goes_where_the_person_says(doc, wanted):
    items = suggest.static_suggestions(doc, wanted, ROLE)
    line = by_type(items, "bullet")[0]
    other = next(o["id"] for o in line["options"] if o["id"] != line["entry"])
    got = suggest.apply(doc, wanted, items, {"on": {line["id"]: ["a", "b"]}, "entry": {line["id"]: other}})
    where = [e["id"] for s in got["doc"]["sections"] for e in s.get("entries", []) if any(b["id"] == line["id"] for b in e["bullets"])]
    assert where == [other]


def test_a_project_not_finished_says_so_and_claims_no_results(doc, wanted):
    items = suggest.static_suggestions(doc, wanted, ROLE)
    project = by_type(items, "project")[0]
    got = suggest.apply(doc, wanted, items, {"project": {"id": project["id"], "mode": "wip"}})
    added = next(e for s in got["doc"]["sections"] for e in s.get("entries", []) if e["id"] == project["id"])
    assert "(In progress)" in added["head"][0] and got["missing_blanks"] == 0
    assert all(b["text"].split()[0].rstrip(",").endswith("ing") for b in added["bullets"])
    built = suggest.apply(doc, wanted, items, {"project": {"id": project["id"], "mode": "built"}})
    assert built["missing_blanks"] == len(project["blanks"])


def test_ticking_raises_the_score_and_never_past_the_ceiling(doc, wanted):
    items = suggest.static_suggestions(doc, wanted, ROLE)
    base = score.score(doc, wanted, ROLE)["total"]
    top = suggest.ceiling(doc, wanted, ROLE, items)
    one = suggest.preview(doc, wanted, ROLE, items, {"on": {by_type(items, "skill")[0]["id"]: []}})["score"]["total"]
    assert base < one <= top <= 100


def test_the_persons_own_edits_win(doc, wanted):
    work = entry(doc, "Software Intern")
    got = suggest.apply(doc, wanted, [], {"edits": {work["bullets"][0]["id"]: "Fixed 12 billing defects.", work["bullets"][2]["id"]: "  "}})
    texts = [b["text"] for b in entry(got["doc"], "Software Intern")["bullets"]]
    assert texts[0] == "Fixed 12 billing defects." and len(texts) == 2


# ---------------------------------------------------------------------------------------------- rewording
@pytest.mark.parametrize("old, new, why", [
    ("Explored Docker for running the services.", "Built Docker images for running all the services.", "claims more than the original"),
    ("Worked on the billing screens used by 40 shops.", "Improved the billing screens used by 400 shops.", "numbers changed"),
    ("Made the nightly report for the sales team in Python.", "Built the nightly sales team report in Python and Redis.", "added a skill"),
    ("Made the nightly report for the sales team in Python.", "Built the nightly sales team report for managers.", "lost a skill"),
    ("Made the nightly report for the sales team in Python.", "I built the nightly sales team report in Python.", "blank or first person"),
])
def test_a_rewording_may_not_change_the_facts(old, new, why):
    assert suggest.check_rewrite(old, new, "Software Intern | Acme") == why


def test_a_fair_rewording_passes():
    assert suggest.check_rewrite("Made changes to the login page to fix 12 bugs reported by users.", "Resolved 12 user-reported bugs in the login page.", "") is None


def test_weak_openings_with_an_honest_equivalent_need_no_model():
    assert suggest.fix_opening("Worked with the store team on billing.") == "Collaborated with the store team on billing."
    assert suggest.fix_opening("Explored Docker for the services.") == "Investigated Docker for the services."
    assert suggest.fix_opening("Made the nightly report.") is None


def test_the_summary_is_made_of_the_persons_own_facts(doc, wanted):
    text = suggest.summary_text(doc, wanted, "Senior Backend Developer")
    assert text.startswith("Information Technology graduate targeting Backend Developer roles.")
    assert "Solved 150+ coding problems" in text and "Senior" not in text
    assert set(score.NUMBER.findall(text)) <= set(score.NUMBER.findall(RESUME))
    assert set(keywords.find(text)) <= set(keywords.find(RESUME))
    assert "Django" in text and "Docker" not in text  # the resume only says Docker was explored


def test_years_of_experience_are_kept():
    d = parse("A B\na@example.com\nSUMMARY\nSoftware Engineer with 3 years of experience in payments. Built APIs in Java for 20 banks.\n")
    assert suggest.summary_text(d, [], "Backend Engineer").startswith("Software Engineer with 3 years of experience targeting")


class Writer:
    """A stand-in model that gives the rows it was told to, once per call."""
    def __init__(self, *replies):
        self.replies, self.asked = list(replies), []

    async def chat_json(self, name, messages, schema, **_):
        self.asked.append(messages[-1]["content"])
        reply = self.replies.pop(0)
        if isinstance(reply, Exception):
            raise reply
        return {"lines": reply}, Trace(name, 1, "stub", 0, True)


def weak_doc():
    return parse("A B\na@example.com\nEXPERIENCE\nIntern | Acme\n• Made the nightly sales report in Python for the team.\n• Made changes to the login page to fix 12 bugs.\n")


def test_an_invented_claim_is_asked_again_and_then_dropped():
    d = weak_doc()
    llm = Writer([{"n": 1, "text": "Built a Redis cache that made the nightly Python sales report 80% faster."}, {"n": 2, "text": "Resolved 12 bugs in the login page."}],
                 [{"n": 1, "text": "Built the nightly Python sales report, saving 5 hours."}])
    out = asyncio.run(suggest.write_unit(llm, d["sections"][0]["entries"][0]["id"], d, [], ROLE))
    assert [s["text"] for s in out["suggestions"]] == ["Resolved 12 bugs in the login page."]
    assert "was refused" in llm.asked[1] and "login" not in llm.asked[1]  # only the failed line is asked again


def test_a_model_that_is_down_is_reported():
    d = weak_doc()
    out = asyncio.run(suggest.write_unit(Writer(LLMError("down")), d["sections"][0]["entries"][0]["id"], d, [], ROLE))
    assert out["failed"] and out["suggestions"] == []


# ---------------------------------------------------------------------------------------------- the job's own words
def words_of(job, title="Developer"):
    return keywords.job_keywords(job, title)


def test_skills_are_spelled_as_the_job_spells_them():
    want = words_of("Requirements: Golang, RESTful APIs, Postgres, React.js, version control, large language models.")
    assert wording.spell("Built REST APIs in Go on PostgreSQL.", want) == ("Built RESTful APIs in Golang on Postgres.", ["RESTful APIs", "Golang", "Postgres"])
    # a different thing is never swapped in, nor a spelling put inside another name
    for text in ("Used Git and React Native daily.", "Built an LLM-integrated app.", "We go to market."):
        assert wording.spell(text, want) == (text, [])
    # the job writes it both ways, so the resume's way already matches
    assert wording.spell("Wrote services in Go.", words_of("Golang Developer. We use Go daily."))[1] == []


def test_listed_skills_and_lines_take_the_jobs_spelling_without_changing_the_score():
    d = parse("A B\na@example.com\nSKILLS\nBackend: REST APIs, Django\nEXPERIENCE\nIntern | Acme\n• Developed REST APIs in Django for orders.\n")
    want = words_of("Requirements: RESTful APIs, Django.")
    items = suggest.static_suggestions(d, want, "Developer")
    listed = next(s for s in items if s["type"] == "words")
    unit = suggest.units(d, want)[1]
    line = asyncio.run(suggest.write_unit(Writer(), unit, d, want, "Developer"))["suggestions"][0]  # no model call needed
    assert line["text"] == "Developed RESTful APIs in Django for orders." and "RESTful APIs" in line["why"]
    got = suggest.preview(d, want, "Developer", [*items, line], {"on": {listed["id"]: [], line["id"]: []}})
    assert next(s for s in got["doc"]["sections"] if s["key"] == "skills")["groups"][0]["items"] == ["RESTful APIs", "Django"]
    assert got["score"]["parts"][0] == score.score(d, want, "Developer")["parts"][0]
    both = parse("A B\na@example.com\nSKILLS\nBackend: REST APIs, RESTful APIs\n")
    assert not [s for s in suggest.static_suggestions(both, want, "Developer") if s["type"] == "words"]


def test_the_model_must_answer_every_line_it_is_asked_about():
    class Shapes(Writer):
        async def chat_json(self, name, messages, schema, **kw):
            rows = schema["properties"]["lines"]
            self.shapes.append((rows["minItems"], rows["maxItems"]))
            return await super().chat_json(name, messages, schema, **kw)

    d = weak_doc()
    llm = Shapes([{"n": 2, "text": "Resolved 12 bugs in the login page."}], [])
    llm.shapes = []
    asyncio.run(suggest.write_unit(llm, d["sections"][0]["entries"][0]["id"], d, [], ROLE))
    assert llm.shapes == [(2, 2), (1, 1)]


# ---------------------------------------------------------------------------------------------- the files
@pytest.mark.parametrize("make", [render.to_pdf, render.to_docx])
def test_the_downloaded_file_reads_back_whole(doc, wanted, make):
    back = parse(extract_resume(make(doc))["text"])
    assert [b["text"] for b in score.bullets(back)] == [b["text"] for b in score.bullets(doc)]
    assert lost_words("\n".join(doc_lines(doc)), back) == []
    assert score.score(back, wanted, ROLE)["total"] == score.score(doc, wanted, ROLE)["total"]


# ---------------------------------------------------------------------------------------------- over HTTP
def test_the_endpoints_work_end_to_end_without_a_model():
    from fastapi.testclient import TestClient

    from brain.app import app
    from brain.config import CFG

    with TestClient(app) as client:
        head = {"X-Internal-Key": CFG.secret}
        read = client.post("/resume/read", headers=head, files={"file": ("cv.docx", render.to_docx(parse(RESUME)))}).json()
        assert read["lost"] == 0 and read["mime"].endswith("wordprocessingml.document")
        got = client.post("/resume/analyze", headers=head, json={"doc": read["doc"], "title": ROLE, "jd_text": JOB}).json()
        assert got["role"] == "Backend Developer" and got["units"][0] == "summary" and got["ceiling"] > got["score"]["total"]
        base = {"doc": read["doc"], "keywords": got["keywords"], "role": got["role"]}
        written = client.post("/resume/write", headers=head, json={**base, "unit": "summary"}).json()
        items = got["suggestions"] + written["suggestions"]
        view = client.post("/resume/preview", headers=head, json={**base, "suggestions": items, "choices": {"on": {"summary": []}}}).json()
        assert view["changed"] == ["summary"] and view["score"]["total"] >= got["score"]["total"]
        out = client.post("/resume/render", headers=head, json={"doc": view["doc"], "format": "pdf"})
        assert out.content[:5] == b"%PDF-"
        bad = client.post("/resume/analyze", headers=head, json={"doc": read["doc"], "title": ROLE, "jd_text": "We are a friendly team that loves good food and long walks together."})
        assert bad.status_code == 422 and bad.json()["error"]["code"] == "no_skills"
        assert client.post("/resume/read", headers=head, files={"file": ("x.pdf", b"nonsense")}).status_code == 422
