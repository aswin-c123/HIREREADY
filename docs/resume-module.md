# Resume review (Module 6)

Upload a resume, paste a job, get a match estimate, tick the suggestions that are true, download the new resume as PDF or Word.

## Parts

| Where | What it does |
|---|---|
| `apps/brain/brain/resume/` | Reads the resume into sections, finds the job's keywords, scores, writes suggestions, makes the files |
| `apps/api/internal/resume/` | Stores resumes and checks, runs the background writer, guards downloads |
| `apps/web/src/components/resume/` | The four pages under `/resume` |
| Migration `0006_resume.sql` | Tables `resumes` (with the uploaded file) and `resume_checks` |

Only the rewording of lines uses the local model. Reading, scoring, suggestions from the banks and the files work with
Ollama switched off. The writer waits while someone is being interviewed, because both use the same model.

## The score

It is an estimate. Screening software differs between companies and none publishes its rules.

| Part | Points | What counts |
|---|---|---|
| Job keywords | 45 | Words from `keywords.yaml` named in the job. Counted once. Full credit when a work line shows it, 0.7 when only listed |
| Fit for the role | 20 | Job title in the summary or headings, share of work lines that mention the job's words |
| Sections and layout | 20 | Email, phone, summary, education, skills, work, length |
| Strong verbs and numbers | 15 | Lines opening with an action, lines with a number |

The Improve page also shows how high the score would go if every suggestion were true and ticked. Some jobs stay under
90 however the resume is edited; the page says so. The weights are not tuned to make 90 easier.

## What can and cannot be added

- **Same facts, better words**: a rewording is shown only if code finds the same numbers and skills, no new claims, and
  no upgrade of the verb ("Explored" never becomes "Built"). The summary is put together from the person's own sentences.
- **The job's spelling** (`wording.py`): where the resume writes a skill differently from the job ("Golang" for "Go",
  "REST APIs" for "RESTful APIs"), bullets and listed skills take the job's form. Only true equivalents are swapped.
  This does not move the score, which already counts both forms; it is for screeners that match exact text.
  Word order is left alone: in trials the local model changed the meaning when asked to move a skill forward.
- **New: not in your resume**: skills, lines and projects come from hand-written banks (`bullets.yaml`, `projects.yaml`).
  They are added only when ticked as true. A project can be added as "In progress", which drops its result lines.
- Blanks such as `[percent]` are filled by the person. The server refuses a download while one is empty.

## Limits

- The reader handles ordinary one-column resumes. It warns when it could not place some words. Two-column and table
  layouts can come out in the wrong order, and there is no check that detects this. Read the preview.
- Scanned pictures cannot be read.
- The new file has one plain column. The original design is not kept.
- The skill list, the line bank and the project bank were written by an AI and have not been reviewed by a recruiter.
- 10 saved resumes and 40 checks per person. Files up to 5 MB.

## Changes from the plan

- The score is computed in the brain, next to the reader it depends on, not in Go.
- The form asks for a job title: many postings do not start with one.
- Suggestions show which skill they cover, not "+N points": the points of two ticks do not simply add up.

## Tests

`apps/brain/tests/test_resume.py`, `apps/api/internal/resume/integration_test.go`, `apps/web/e2e/resume.spec.ts`
(the browser test needs the API and brain running; its resume is made up).
