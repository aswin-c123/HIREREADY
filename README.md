# HireReady

A placement-preparation platform: coding practice judged in a sandbox, aptitude and computer-science exams, a mock
interview you can speak to, and a resume review against a job description. The AI parts run on a local GPU with a 4B
model, so there are no cloud AI calls and no per-question cost.

## What it does

| Module | What you get |
|---|---|
| **DSA** | 75 problems in 15 topics on a prerequisite roadmap. Python in the browser, run against hidden tests in a throwaway container |
| **Aptitude** | 7,004 verified quantitative questions in 6 topics, practice mode and timed exams with negative marking |
| **Core CS** | 1,050 questions on operating systems, networks and computer organization, with concept notes |
| **Mock interview** | Questions built from your job description and resume, typed or spoken, with follow-ups and a graded report |
| **Resume review** | A match estimate against a job, suggestions you tick only if true, download as PDF or Word |
| **Dashboard** | Readiness score, streak, activity calendar, weak areas |

## Architecture

```mermaid
flowchart LR
    B["Browser"] --> W["Web<br/>Next.js, Auth.js"]
    W -->|"/api/v1"| A["API<br/>Go, Gin"]
    W -->|"/voice"| V["Voice<br/>FastAPI: Whisper, Kokoro"]
    A --> P[("PostgreSQL")]
    A --> R["Runner<br/>Go"]
    R --> S["Sandbox containers<br/>Python, no network"]
    A --> BR["Brain<br/>FastAPI, LangGraph"]
    BR --> O["Ollama<br/>qwen3 4B on the GPU"]
```

The ideas that hold it together:

- **The Go API is the only owner of state.** The AI services keep none, so either can crash mid-interview and nothing is lost.
- **Untrusted code runs in one place.** Only the runner can start containers, and the sandbox never sees expected outputs.
- **Code decides, the model assists.** Scores, limits and rules are plain code. What the model writes is checked before anyone sees it.
- **Postgres is also the job queue** (`FOR UPDATE SKIP LOCKED`), so there is no broker to run.

Full diagrams and flows: [docs/architecture.md](docs/architecture.md). Why it is built this way:
[docs/design-decisions.md](docs/design-decisions.md).

## Stack

| Layer | Technology |
|---|---|
| Web | Next.js 16, React 19, TypeScript, Tailwind CSS 4, Monaco editor |
| API and runner | Go, Gin, pgx, sqlc |
| Database | PostgreSQL 17 |
| AI services | Python, FastAPI, LangGraph, Ollama, faster-whisper, Kokoro, Silero voice detector in the browser |
| Sandbox and delivery | Docker, Docker Compose, Caddy |
| Tests | Go test, pytest, Playwright |

## Layout

```text
apps/
  web/       Next.js interface
  api/       Go REST API, migrations, content importers
  runner/    Go service that runs code in containers
  brain/     Python: interview planning, turns, grading; resume reading, scoring and files
  voice/     Python: speech to text and text to speech
content/     DSA problems, question banks, taxonomies
deploy/      Compose files, Caddy, deploy scripts, sandbox image
docs/        Architecture, decisions, module notes, how to run
```

## Run it

You need Docker, Go 1.25+, Node 24, and for the AI modules Python and Ollama. Copy `.env.example` to `.env`, then follow
[docs/running-locally.md](docs/running-locally.md).

## Tests

| Where | Command | Covers |
|---|---|---|
| `apps/api` | `go test ./...` | Scoring, comparators, auth, exam engine, interview and resume flows against a real database |
| `apps/brain` | `python -m pytest` | Planning, turn rules, grading, resume parsing, scoring and checks |
| `apps/voice` | `python -m pytest` | Transcript cleaning |
| `apps/web` | `npx playwright test` | Whole flows in a browser, including a fake microphone |

Database tests need a scratch database and are skipped without one.

## Performance

Measured on a laptop (Ryzen 5 7535HS, 15 GB, Docker Desktop), with the test load running on the same machine. The full
report, with method and caveats, is [docs/performance.md](docs/performance.md).

- 1,000 simulated users, each acting every 5 seconds: about 250 requests a second, p95 46 ms, no errors. The limit was
  about 610 requests a second (CPU), roughly 3,000 such users.
- A one-hour soak at 200 users: 175,000 requests, no errors, no memory growth.
- 200 users starting an exam in the same second all succeeded; a full exam flow took about 2.2 s after the changes below.
- The code runner is the first thing to fill up: about 2 submissions a second with 2 workers, 4 with 6. A full line now
  answers "busy" at once instead of timing out after 90 s.
- Interview AI on the GPU: a plan in about 9 s and a reply in 0.4 to 0.7 s. Speech to text takes about 2.5 s on the CPU.

Changes made because of these tests (before and after, same laptop): saving a practice answer 10.6 ms to 5.7 ms
(p50, mean of three runs each) by committing the answer, counters and streak together; the dashboard under a spike
1.1 s to 0.7 s by replacing up to 16 queries with one per module; the code editor served from our own site instead of a
public CDN. Not proven: whether the disk-stall changes remove the occasional multi-second stalls, which need a real
server to test.

## Status and limits

- **Not built:** the 1v1 coding arena, Google sign-in, verbal and logical aptitude.
- **Not deployed.** The production setup covers the web, API, database and runner. It does not include the AI services
  yet, so the mock interview and resume review run locally only.
- The dashboard's interview tile is not connected yet, and interview scores are not part of the readiness score.
- Code runs in Python only. One mock interview at a time, because one GPU serves it.
- The interview question bank and the resume suggestion banks were written by AI and have not been reviewed by a person.
- The resume score is an estimate. Real screening software differs between companies.
- Voice was tested with synthetic speech and noise.

## Content credits

| Content | Source | Licence |
|---|---|---|
| Aptitude questions | MathQA and AQuA-RAT, kept only where both agree and the formula reproduces the answer | Apache-2.0 (MathQA as stated on its Hugging Face card) |
| Core CS questions | [CS-Bench](https://huggingface.co/datasets/CS-Bench/CS-Bench) | **CC BY-NC 4.0, non-commercial use only** |
| Concept notes | Wikipedia opening paragraphs | CC BY-SA 4.0 |
