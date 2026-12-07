# Interview Prep Platform — Requirements, Architecture & Plan

> **This is the original plan, kept for history. It is not a description of the system.** For what was built, read
> [architecture.md](architecture.md). Among the differences: no WebSockets (the interview streams over server-sent
> events), no shadcn/ui, GSAP or React Flow, migrations are applied by the API itself, resume text is read in Python,
> there is no Tailscale link, and the 1v1 arena is not built.

> **Mock interview: what was built, and where it differs from the plan below.** The module is built and described in
> `docs/interview-module.md`. The Go API conducts the interview and keeps all state in Postgres. A stateless Python
> service (`apps/brain`, LangGraph) does the thinking and a second one (`apps/voice`) does speech. The sections below were
> the first plan: where they disagree with `docs/interview-module.md`, that document is current.

> Source of truth for *what* to build: [`do.md`](./do.md). This document defines *how* to build it.
> Every module in `do.md` maps to a section below (see §11 Traceability).

---

## 1. Decisions Log

| Topic | Decision |
| :--- | :--- |
| Audience | Students / job seekers preparing for campus placements & off-campus tech roles. Single role (student). No admin portal in v1; content is managed via CLI import. |
| Deployment | **Hosted from the start, hybrid.** Web, Go API, Postgres, and code runner run on a cheap VPS. All AI models (LLM + STT + TTS) run on the developer's PC GPU and are reached over a private **Tailscale** tunnel. When the PC is off, AI features show "AI offline" and the rest of the site keeps working. |
| AI hardware | RTX 3050 **4 GB VRAM** (laptop). |
| LLM | **Ollama**, ~3–4B instruct model quantized (default `qwen2.5:3b-instruct` Q4; swappable via env). Behind a Go `LLM` interface, so a bigger or cloud model can replace it later. |
| STT | **faster-whisper** (open source), on CPU int8 by default (`base.en` for live preview, `small.en` for final transcripts); can move to CUDA if VRAM allows. |
| TTS | **Kokoro-82M** via ONNX on the CPU (Apache-2.0). Chosen over Piper after measuring: better voice, first clause in about 0.5 s. |
| Code execution | **Server-side Docker sandbox, Python only in v1**, behind a Go `CodeRunner` interface (C++/Java/Go later). |
| Auth | **Auth.js v5**: Email + password (Credentials, verified by Go API, argon2id hash) and **Google OAuth**. |
| Content | **AI-generated seed plus a CLI import.** Content is original (not copied from IndiaBix or NeetCode), generated offline, human-reviewed, and validated before import. |
| 1v1 winner | Passed hidden tests → earlier final submission time → lower total measured runtime on hidden tests (incl. a stress test). |
| 1v1 anti-cheat | Each tab switch triggers a warning that both players see. The **3rd switch forfeits** the match. |
| 1v1 rating | **Elo** (start 1200, K=32). Quick Match pairs within an Elo window that widens over time. |
| Exams | Each exam template configures negative marking (default off, e.g. −0.25). Percentile is computed against all users' attempts on the same template and stays hidden until there are ≥ 20 attempts. |
| Real-time | **coder/websocket** alongside Gin for the 1v1 Arena and the voice interview. |
| Defaults | Streaks use the user's local timezone. Exam length and duration are set per template. Hints unlock one at a time. Page size is 10 questions. |

---

## 2. Tech Stack

- **Frontend (`apps/web`):** Next.js (App Router) + React + TypeScript, Tailwind CSS, shadcn/ui, GSAP (`@gsap/react` `useGSAP` + `ScrollTrigger`), Monaco Editor, React Flow (DSA roadmap graph), `@ricky0123/vad-web` (in-browser voice activity detection), Auth.js v5.
- **Backend (`apps/api`):** Go, Gin, `pgx/v5` + `sqlc`, `golang-migrate`, `coder/websocket`, `pdftotext` (poppler-utils) for PDF text extraction.
- **Code runner (`apps/runner`):** Go service that owns the Docker socket and runs a Python sandbox image.
- **AI node (`apps/ai-node`, runs on the GPU PC):** Ollama + a small Python FastAPI "voice" service (faster-whisper + Kokoro).
- **Database:** PostgreSQL 16.
- **Infra:** Docker Compose (VPS), Caddy (HTTPS reverse proxy), Tailscale (VPS ↔ PC).

---

## 3. System Architecture

```mermaid
flowchart LR
    subgraph Browser
        UI["Next.js UI\n(Monaco, React Flow, GSAP)"]
        Mic["Mic + VAD\n(audio chunks)"]
    end

    subgraph VPS["VPS (Docker Compose)"]
        Caddy["Caddy (HTTPS)"]
        Web["apps/web\nNext.js + Auth.js"]
        API["apps/api\nGo + Gin\nREST + WebSocket hubs"]
        PG[("PostgreSQL")]
        Runner["apps/runner\nGo CodeRunner"]
        Sandbox["Ephemeral Python\nsandbox containers"]
        Files[("uploads volume\n(resume PDFs)")]
    end

    subgraph PC["Developer GPU PC (RTX 3050 4GB)"]
        Ollama["Ollama\n(3-4B LLM, GPU)"]
        Voice["ai-node voice service\nfaster-whisper STT + Kokoro TTS"]
    end

    UI --> Caddy
    Mic -->|"WSS audio"| Caddy
    Caddy --> Web
    Caddy -->|"/api/v1 (Bearer JWT), /ws (ticket)"| API
    Web -->|"GET /api/token mints JWT;\nserver components call REST"| API
    API --> PG
    API --> Files
    API -->|"internal HTTP"| Runner
    Runner -->|"docker run --network=none"| Sandbox
    API -->|"Tailscale: HTTP stream"| Ollama
    API -->|"Tailscale: /stt, /tts"| Voice
```

### Component responsibilities
- **apps/web:** All UI. Auth.js issues the session cookie, which is encrypted and never sent to Go.
  - **Browser → Go auth:**
    1. The browser calls the Next route handler `GET /api/token`. It reads the Auth.js session and returns a short-lived (5 min) HS256 JWT `{sub: user_id}` signed with `API_JWT_SECRET`.
    2. The client API wrapper caches that JWT, refreshes it before expiry, and sends it as `Authorization: Bearer` on direct calls to `/api/v1`.
    3. Server components mint the same JWT server-side.
  - **WebSockets:** the client calls `POST /api/v1/ws/ticket` (Bearer JWT) to get a one-time 30 s ticket, then connects to `/ws/...?ticket=…`. Go's JWT middleware only needs the shared secret.
- **apps/api:** Business logic, content, exams, scoring, Elo, matchmaking (in-memory queue; a single API instance in v1), arena and interview WebSocket hubs, ATS scoring, and the AI gateway. The gateway pings the AI node every 15 s and exposes `ai_online` to the UI.
- **apps/runner:** The only component with Docker socket access, which isolates that risk away from the API. It accepts `{code, problem harness spec, tests, limits}` and returns per-test results.
- **ai-node:** Never exposed to the internet; it listens only on the Tailscale interface.

---

## 4. Module Designs

### 4.1 Main Readiness Dashboard (do.md Module 1)
- **Aggregates:**
  - Aptitude and Core CS exam scores (latest and average)
  - DSA roadmap completion %
  - Arena Elo and W/L
  - Latest ATS score
  - Average AI interview score
  - A combined **Readiness Score**: a weighted average of the module scores, with weights in config
- **Weak areas:** computed from `user_topic_stats`. A topic is flagged when it has ≥ 5 attempts and either accuracy < 60% or average time > 1.5× the topic median. Each flag links to a pre-filtered practice set (`/aptitude/practice?topic=…`, `/core-cs/practice?subtopic=…`, `/dsa?topic=…`).
- **Activity:** streak (user's local timezone, from `daily_activity`), a 365-day heatmap, recent submissions and attempts.
- **Quick resume:** the most recent unfinished DSA problem, exam attempt, or interview.

### 4.2 Aptitude (do.md Module 2)
- The taxonomy uses the shared `subjects → topics → subtopics` tables with `domain='aptitude'`. Subjects are Quantitative, Logical, and Verbal. Topics are Percentages, Time & Work, Blood Relations, Syllogisms, and so on.
- **Learn mode:**
  - Paginated MCQs for a topic.
  - Answers are checked immediately on the server.
  - Shows the explanation, a shortcut, and the topic's formula sheet.
  - Each answer is logged to `practice_answers` with `time_ms` and updates `user_topic_stats`.
- **Exam mode:**
  - Exam templates come in two kinds: full syllabus (a placement pattern) and custom-topic.
  - The server picks random questions and stores the question list on the attempt.
  - The countdown uses a server deadline (`started_at + duration`) and the client displays it. Answers submitted late are rejected, and the attempt auto-submits when the deadline passes.
  - Per-question time is tracked on the client and sent with each answer.
  - Result: score (with negative marking), accuracy, time per question, and percentile.
  - Percentile exists only for **template** exams. Custom-topic exams have no comparison pool, so they show score, accuracy and time only.

### 4.3 Core CS Subjects (do.md Module 3)
- Same taxonomy with `domain='core_cs'`. Subjects are OS, DBMS, CN, OOPs, and System Design Fundamentals. Each runs Subject → Topic → Subtopic.
- **Notes:** a markdown `notes` row per subtopic, with kind `notes` or `cheatsheet`.
- **Questions:** `questions.kind` is `mcq` (auto-graded) or `interview` (a reveal-the-model-answer card that the user self-rates; it still counts toward stats).
- **Exams:** the same exam engine as Aptitude. The result lists weak subtopics, which are stored in `exam_attempts.weak_subtopics`.

### 4.4 DSA Coding Round (do.md Module 4)
- **Roadmap:**
  - `dsa_topics` are the graph nodes and `dsa_topic_edges` the prerequisites (Arrays & Hashing → Two Pointers → Stack → …).
  - React Flow renders the graph with a progress ring on each node (solved / total).
  - A node shows as "unlocked" when its prerequisites are ≥ 50% done. This is a visual cue only; nothing is gated.
- **Workspace:**
  - The panes can be resized.
  - **Left pane:** problem description, constraints, examples, progressive hints, and submission history.
  - **Right pane:** Monaco editor (Python), a custom-input console, **Run** (sample plus custom tests), and **Submit** (all hidden tests).
- **Problem format:** LeetCode-style function problems.
  - `function_spec` = name, typed params, return type. Types: int, float, str, bool, lists, ListNode, TreeNode.
  - `comparator` = exact | unordered | float_tol.
  - The harness deserializes the JSON inputs, calls `Solution().<fn>`, and serializes the output.
- **Completion:** a problem is marked solved in `user_problem_progress` **only when every hidden test passes**. That updates the roadmap node, the dashboard, and `daily_activity`.

### 4.5 1v1 Competitive Coding Arena (do.md Module 5)
- **Quick Match:**
  - Players join an in-memory queue, matched within ±100 Elo. The window widens by 50 every 10 s, up to ±400.
  - If nobody is found after 60 s, the player can cancel or keep waiting.
  - The problem is picked at random from `is_arena_eligible` problems that neither player has solved, if possible.
- **Private Room:** creates a 6-character room code and a link `/arena/room/{code}`. The match starts when both players are ready.
- **Match flow:** the server is authoritative.
  - The server sends `match.start` with the problem and `ends_at`, and both clients count down to that.
  - Status updates (`coding | running | submitted`) are relayed to the opponent.
  - Runs use the shared runner. Each player gets one **final submit**, plus unlimited sample runs.
- **Anti-cheat:** `visibilitychange`/`blur` sends `tab_switch`. The server increments the count and notifies both players. The third switch triggers `forfeit`.
- **Code sync:** the client sends `code.sync` (debounced every 5 s, and with every `run`). The server keeps each player's latest code.
- **Timeout:** at `ends_at`, the server auto-submits each player's latest code that hasn't been submitted yet against the hidden tests. Submit time is recorded as `ends_at`.
- **Winner:**
  1. More hidden tests passed.
  2. Earlier final submit.
  3. Lower total runtime on hidden tests. At match end, both final submissions are **re-run back-to-back on the same worker** so the runtimes are fair. Runtimes within 10% of each other count as equal.

  A draw (equal on all three) is allowed. Elo is updated in a single transaction.
- **Disconnects:** the player has a 60 s grace period to reconnect, after which the match is forfeited.

### 4.6 ATS Resume Reviewer (do.md Module 6)
- **Inputs:** a PDF upload (≤ 2 MB) and a JD, pasted or uploaded as PDF/TXT.
- **Parsing:**
  1. `pdftotext` extracts the raw text.
  2. Section detection uses heuristics.
  3. The LLM extracts structured JSON (`skills`, `projects`, `experience`, `education`), constrained to a JSON schema with Ollama `format`.
  4. The result is stored in `resumes.parsed`.
- **ATS score:**
  - The score is **deterministic and reproducible**, so it works even when the AI is offline.
  - Components: keyword and skill match against JD keywords, using a curated skill dictionary plus synonyms (45%); experience and role alignment (20%); section completeness and formatting checks (20%); action-verb and quantified-impact checks (15%).
- **Recommendations:** missing JD keywords, weak verbs (and stronger replacements), formatting issues, and per-section tips. Rule-based tips are always available; LLM rewrites are added when the AI is online.
- **Reuse:** the AI Interview setup lists the user's saved resumes and JDs.

### 4.7 Live Voice AI Mock Interview (do.md Module 7)
- **Setup:** type (Technical | HR / Behavioral | Mixed), an optional resume and JD, length (e.g. 6–10 questions), and mode (voice, or text fallback).
- **Voice loop (WebSocket `/ws/interview/{id}`):**
  1. The browser VAD detects speech and streams 16 kHz PCM chunks.
  2. Every ~1.5 s the API sends the rolling buffer to `/stt?model=base.en` and returns a **`transcript.partial`**, which drives the live preview.
  3. At the end of the utterance, the API calls `/stt?model=small.en` and sends **`transcript.final`**. The user can edit the transcript, then confirm or auto-send it.
  4. The API builds the prompt: system persona, plan state, resume/JD summary, and the last N turns. It streams the Ollama response and splits it into sentences.
  5. Each sentence goes to `/tts`, and its audio chunk streams to the browser in order, so audio starts after the first sentence. The browser shows the captions as well.
- **Text fallback:** used when there's no mic permission or the browser doesn't support it. The same socket carries `answer.text`.
- **Adaptive follow-ups:**
  - The interview **plan** is generated at the start: topics drawn from resume projects, JD requirements, and HR scenarios.
  - After each answer, the LLM returns JSON `{action: follow_up|next_topic, question}`, with at most 2 follow-ups per topic.
- **Report:**
  - On completion, the system evaluates each question in a separate LLM call (small context, which fits a 3B model).
  - Output per question: `{score 0–10, went_well[], missing_points[], improved_answer_example}`.
  - These roll up into an overall score and a summary that are stored on the interview and shown on the dashboard.
- **AI offline:** the start button is disabled and an "AI node offline" banner is shown.

---

## 5. Code Runner Sandbox (apps/runner)

- **Image:** `runner-python:3.12-slim` with `harness.py` baked in (ListNode/TreeNode helpers, comparators, per-test `perf_counter` timing).
- **One container per run:** it executes all tests for the run and writes JSON results to stdout.
- **Docker flags:**
  - `--network=none`
  - `--memory=256m --cpus=0.5 --pids-limit=64`
  - `--read-only --tmpfs /tmp:rw,noexec,nosuid,size=32m`
  - `--user=1000:1000 --cap-drop=ALL --security-opt=no-new-privileges`
- **Limits:**
  - Per test: the problem's `time_limit_ms`, enforced inside the harness.
  - Whole container: a hard 10 s cap via Go `context.WithTimeout` plus `docker rm -f`.
  - Output is capped at 64 KB.
- **Statuses:** `passed | failed | tle | mle | runtime_error | compile_error`.
- **Concurrency:** a bounded worker pool, default 2 on a small VPS. Requests queue beyond that, and arena runs get priority.
- **Interface:** `type CodeRunner interface { Run(ctx, RunRequest) (RunResult, error) }`. Adding a language later means adding a new image and harness.

---

## 6. AI Node (on the GPU PC)

| Service | Port (Tailscale only) | Notes |
| :--- | :--- | :--- |
| Ollama | 11434 | `OLLAMA_KEEP_ALIVE=30m`; Q4 3B model ≈ 2–2.5 GB VRAM |
| voice (FastAPI) | 8001 | `POST /stt` (wav/pcm → text), `POST /tts` (text → wav/opus), `GET /health` |

- On a 4 GB GPU: the LLM runs on the GPU, while Whisper and Kokoro run on the CPU. That avoids running out of VRAM.
- **Quality caveat:** a 3B model is fine for conversational follow-ups and for scoring one question at a time with JSON output. It is weaker for deep technical judgment. The `LLM` interface allows a bigger or cloud model later with no other changes.
- **Content generation is a separate, offline job** (§9). Because speed doesn't matter there, it can use a larger model (e.g. 7–8B) on CPU/RAM.

---

## 7. Monorepo Structure

```text
c:\Projects\interview prep\
├── docs/                         # do.md, this plan
├── apps/
│   ├── web/                      # Next.js
│   │   └── src/
│   │       ├── app/
│   │       │   ├── (auth)/login, register
│   │       │   ├── dashboard/
│   │       │   ├── aptitude/     # topics, practice, exam/[attemptId], result
│   │       │   ├── core-cs/      # subjects/[s]/[topic]/[subtopic], practice, exam
│   │       │   ├── dsa/          # roadmap, problems/[slug] workspace
│   │       │   ├── arena/        # lobby, room/[code], match/[id]
│   │       │   ├── resume/       # upload, reports/[id]
│   │       │   ├── interview/    # setup, session/[id], report/[id]
│   │       │   └── api/auth/[...nextauth]/
│   │       ├── components/       # ui (shadcn), mcq, exam-timer, code-workspace, roadmap-graph, voice
│   │       ├── hooks/            # useArenaSocket, useInterviewSocket, useVAD
│   │       └── lib/              # api client, ws client, auth, gsap setup
│   ├── api/                      # Go
│   │   ├── cmd/api/main.go
│   │   ├── cmd/seed/main.go      # content import/validate CLI
│   │   ├── internal/
│   │   │   ├── config/ auth/ middleware/
│   │   │   ├── db/ (migrations/, queries/, generated/)
│   │   │   ├── content/          # taxonomy, notes, questions
│   │   │   ├── exam/             # exam engine, scoring, percentile
│   │   │   ├── dsa/              # problems, submissions, roadmap
│   │   │   ├── arena/            # matchmaking, rooms, hub, elo
│   │   │   ├── resume/           # pdf extract, ats scoring, skill dictionary
│   │   │   ├── interview/        # session hub, planner, evaluator
│   │   │   ├── ai/               # LLM interface, ollama adapter, voice client, health
│   │   │   ├── runnerclient/
│   │   │   ├── dashboard/        # aggregation, weak areas, streaks
│   │   │   └── ws/               # tickets, shared WS utilities
│   │   └── sqlc.yaml
│   ├── runner/                   # Go CodeRunner service
│   └── ai-node/                  # Python FastAPI voice service + run scripts (Windows)
├── content/                      # YAML seed: aptitude/, core-cs/, dsa/ (with reference solutions)
├── tools/contentgen/             # offline LLM content generation + validators
└── deploy/
    ├── docker-compose.dev.yml    # postgres (+ optional api/web) for local dev
    ├── docker-compose.prod.yml   # caddy, web, api, runner, postgres
    ├── Caddyfile
    └── runner-images/python/     # Dockerfile + harness.py
```

---

## 8. Database Schema (PostgreSQL)

```mermaid
erDiagram
    users ||--o{ daily_activity : logs
    users ||--o{ user_topic_stats : has
    subjects ||--o{ topics : has
    topics ||--o{ subtopics : has
    subtopics ||--o{ notes : has
    topics ||--o{ questions : has
    questions ||--o{ practice_answers : receives
    exam_templates ||--o{ exam_attempts : instantiates
    exam_attempts ||--o{ exam_answers : contains
    dsa_topics ||--o{ problems : groups
    dsa_topics ||--o{ dsa_topic_edges : links
    problems ||--o{ test_cases : has
    problems ||--o{ submissions : receives
    users ||--o{ user_problem_progress : tracks
    matches ||--o{ match_players : has
    users ||--o{ resumes : uploads
    users ||--o{ job_descriptions : saves
    resumes ||--o{ ats_reports : scored_in
    users ||--o{ interviews : takes
    interviews ||--o{ interview_turns : contains
    interviews ||--o{ interview_question_evals : evaluated_by
```

**Identity & activity**
- `users`(id uuid PK, email UK, name, avatar_url, password_hash NULL, auth_provider `credentials|google`, timezone, elo_rating int default 1200, arena_wins, arena_losses, arena_draws, current_streak, longest_streak, last_active_date, created_at)
- `daily_activity`(user_id, activity_date, PK both; problems_solved, mcqs_answered, exams_taken, matches_played, interviews_completed)
- `user_topic_stats`(id PK, user_id, topic_id, subtopic_id NULL, attempts, correct, total_time_ms, updated_at; `UNIQUE NULLS NOT DISTINCT (user_id, topic_id, subtopic_id)`, PG15+), which feeds weak areas

**Aptitude + Core CS content (shared)**
- `subjects`(id, domain `aptitude|core_cs`, slug UK, name, order_index)
- `topics`(id, subject_id FK, slug, name, order_index, formula_sheet_md NULL)
- `subtopics`(id, topic_id FK, slug, name, order_index)
- `notes`(id, subtopic_id FK, kind `notes|cheatsheet`, content_md)
- `questions`(id, topic_id FK, subtopic_id NULL, kind `mcq|interview`, difficulty, stem_md, options jsonb, correct_index NULL, answer_md, explanation_md, shortcut_md NULL, source `generated|manual`, reviewed bool)
- `practice_answers`(id, user_id, question_id, selected_index, is_correct, time_ms, created_at)

**Exams**
- `exam_templates`(id, domain, name, scope `full|topics`, topic_ids uuid[], num_questions, duration_sec, marks_correct numeric, marks_wrong numeric default 0)
- `exam_attempts`(id, user_id, template_id NULL, domain, question_ids uuid[], status `in_progress|submitted|expired`, started_at, deadline_at, submitted_at, score, max_score, accuracy, avg_time_ms, percentile NULL, weak_subtopics uuid[])
- `exam_answers`(attempt_id, question_id, PK both; selected_index NULL, is_correct, time_ms)

**DSA**
- `dsa_topics`(id, slug UK, name, order_index, pos_x, pos_y)
- `dsa_topic_edges`(from_topic_id, to_topic_id, PK both)
- `problems`(id, slug UK, title, dsa_topic_id FK, difficulty, description_md, constraints_md, examples jsonb, hints text[], function_spec jsonb, comparator, starter_code jsonb, reference_solution text, time_limit_ms, is_arena_eligible bool)
- `test_cases`(id, problem_id FK, input jsonb, expected jsonb, is_hidden, is_stress, order_index)
- `submissions`(id, user_id, problem_id, kind `run|submit|arena`, match_id NULL, language, code, status, passed, total, runtime_ms, results jsonb, created_at)
- `user_problem_progress`(user_id, problem_id, PK both; status `attempted|solved`, hints_revealed int, last_code text, solved_at NULL)

**Arena**
- `matches`(id, mode `quick|private`, room_code NULL UK, problem_id, status `waiting|active|finished|abandoned`, duration_sec, started_at, ends_at, ended_at, winner_user_id NULL, result_reason `tests|time|runtime|forfeit_tab|forfeit_disconnect|draw`)
- `match_players`(match_id, user_id, PK both; elo_before, elo_after, final_submission_id NULL, passed, total, submitted_at, runtime_ms, tab_switches, result `win|loss|draw`)

**Resume / ATS**
- `resumes`(id, user_id, file_path, original_name, raw_text, parsed jsonb, created_at)
- `job_descriptions`(id, user_id, title, company NULL, text, keywords jsonb, created_at)
- `ats_reports`(id, user_id, resume_id, jd_id, ats_score int, breakdown jsonb, missing_keywords text[], recommendations jsonb, ai_enhanced bool, created_at)

**Interview**
- `interviews`(id, user_id, type `technical|hr|mixed`, mode `voice|text`, resume_id NULL, jd_id NULL, plan jsonb, status `in_progress|evaluating|completed|abandoned`, overall_score NULL, summary jsonb, started_at, ended_at)
- `interview_turns`(id, interview_id, seq, role `interviewer|candidate`, topic_ref NULL, content, is_follow_up, audio_ms NULL, created_at)
- `interview_question_evals`(id, interview_id, question_seq, question, answer, score, went_well jsonb, missing_points jsonb, improved_example)

---

## 9. Content Pipeline (AI-generated seed + CLI import)

1. **Formats:** YAML files under `content/`. Taxonomy, notes, MCQs, and interview questions each have their own file. Each DSA problem has its own file containing `function_spec`, examples, hints, tests, and `reference_solution`.
2. **Generate (offline, `tools/contentgen`):**
   - A prompt template per content type, run against Ollama with a larger model on CPU if RAM allows (speed doesn't matter for a batch job).
   - Output goes to `content/_drafts/`.
3. **Validate:**
   - Every file is checked against a schema.
   - MCQs have exactly one correct option. Numeric aptitude answers are recomputed with a small solver where possible.
   - For **DSA**, the reference solution runs in the runner against every test, and the expected outputs are regenerated from it. A large stress test is added for each arena problem.
4. **Review:** drafts are reviewed by a human (you) and moved into `content/`, marked `reviewed: true`.
5. **Import:** `go run ./cmd/seed import content/` does an idempotent upsert by slug.
6. **Starter target for v1:**
   - Aptitude: 3 subjects × ~6 topics × 20 MCQs.
   - Core CS: 5 subjects × ~4 topics × 2–3 subtopics, with notes and 10 MCQs per subtopic.
   - DSA: ~10 roadmap topics × 4–6 problems.

   These can all be expanded later.

---

## 10. API Surface (`/api/v1`)

| Module | Endpoint | Purpose |
| :--- | :--- | :--- |
| Auth | `POST /auth/register` | Email + password signup (argon2id) |
| | `POST /auth/login` | Credentials check (called by Auth.js Credentials provider) |
| | `POST /auth/sync` | Upsert user on Google sign-in |
| | `POST /ws/ticket` | One-time WS auth ticket (30 s), requires Bearer JWT |
| (Next.js) | `GET /api/token` | Next route handler: mints the 5-min API JWT from the Auth.js session |
| Me | `GET/PATCH /me` | Profile, timezone |
| Dashboard | `GET /dashboard` | All aggregates, readiness score, weak areas, streak, heatmap, quick-resume |
| Content | `GET /subjects?domain=` | Taxonomy tree |
| | `GET /subtopics/:id/notes` | Notes / cheat sheets |
| | `GET /questions?topic=&subtopic=&page=` | Paginated practice questions (no answers) |
| | `POST /questions/:id/answer` | Verify, return explanation, log stats |
| Exams | `GET /exam-templates?domain=` | List |
| | `POST /exams` | Start attempt (template or custom topics) |
| | `GET /exams/:id` | Questions + deadline (resume in-progress) |
| | `PUT /exams/:id/answers/:qid` | Save answer + time |
| | `POST /exams/:id/submit` | Score, accuracy, percentile, weak subtopics |
| DSA | `GET /dsa/roadmap` | Nodes, edges, user progress |
| | `GET /problems?topic=` / `GET /problems/:slug` | List / detail (visible tests only) |
| | `POST /problems/:slug/hint` | Reveal next hint |
| | `POST /problems/:slug/run` | Sample + custom tests |
| | `POST /problems/:slug/submit` | Hidden tests, mark solved |
| | `GET /problems/:slug/submissions` | History |
| Arena | `POST /arena/rooms` / `POST /arena/rooms/:code/join` | Private rooms |
| | `GET /arena/matches/:id` / `GET /arena/history` | Results, history |
| | `WS /ws/arena` | Queue, match events (below) |
| Resume | `POST /resumes` (multipart) / `GET /resumes` | Upload + parse / list |
| | `POST /job-descriptions` / `GET /job-descriptions` | Save / list JDs |
| | `POST /ats-reports` / `GET /ats-reports/:id` | Score resume vs JD / view |
| Interview | `POST /interviews` | Create session + plan |
| | `WS /ws/interview/:id` | Live voice/text loop (below) |
| | `POST /interviews/:id/complete` / `GET /interviews/:id/report` | Evaluate / report |
| System | `GET /health` | Includes `ai_online` |

**Arena WS messages**
- Client → server: `queue.join{}`, `queue.leave`, `room.ready`, `status{coding|running}`, `code.sync{code}`, `run{code, custom_input?}`, `submit{code}`, `tab_switch`
- Server → client: `queue.matched{match_id}`, `match.start{problem, ends_at}`, `opponent.status{status}`, `run.result{…}`, `tab_switch.warning{who, count}`, `opponent.submitted`, `match.end{winner, reason, elo_delta, stats}`

**Interview WS messages**
- Client → server: `audio.chunk` (binary), `audio.end`, `answer.text{text}`, `answer.confirm{text}`, `end`
- Server → client: `transcript.partial{text}`, `transcript.final{text}`, `ai.text{delta}`, `ai.audio` (binary, sequenced), `ai.turn_end`, `interview.status{evaluating|completed}`, `error{code}`

---

## 11. Traceability (do.md → this plan)

| do.md item | Covered in |
| :--- | :--- |
| Next.js, TS, Tailwind, shadcn, GSAP | §2 |
| Go REST + WebSockets | §2, §10 |
| PostgreSQL | §8 |
| Python sandbox behind CodeRunner interface | §5 |
| Student-only role, no admin portal | §1 |
| M1 dashboard: aggregates, weak areas, streaks, quick resume | §4.1 |
| M2 aptitude learn + exam, percentile, time/question | §4.2 |
| M3 core CS hierarchy, notes, MCQs, mock exams, weak subtopics | §4.3 |
| M4 DSA roadmap, split-pane workspace, hidden-test verification | §4.4 |
| M5 quick match, private rooms, synced timer, status, tab-switch, winner rules | §4.5 |
| M6 PDF + JD, ATS score, recommendations, stored parsed resume | §4.6 |
| M7 interview types, TTS, STT + live preview, text fallback, follow-ups, per-question report | §4.7 |
| End-to-end workflow (signup → ATS → foundations → DSA/arena → interview → loop back) | §12 phases + §4.1 weak-area links |

---

## 12. Phased Implementation Plan

Each phase follows the same order: schema/migrations → sqlc queries → Go endpoints → UI → verification.

0. **Foundation & environment**
   - Install and verify Go, Node, Docker Desktop, Ollama, Python, and Tailscale.
   - Create the monorepo skeleton and `docker-compose.dev.yml` (Postgres).
   - Set up env config and a Makefile/Taskfile.
1. **Auth & app shell**
   - Users schema; `register`/`login`/`sync`; JWT middleware.
   - Auth.js (Credentials + Google); layout and nav; empty dashboard.
2. **Content system**
   - Taxonomy, notes, and questions schema.
   - YAML formats, the `cmd/seed` importer, and validators.
   - A small hand-checked sample set so the UI can be built.
3. **Aptitude + Core CS**
   - Learn mode, notes viewer, MCQ verification, `user_topic_stats`.
   - Shared exam engine (templates, server deadline, negative marking, percentile, weak subtopics), plus results pages.
4. **Code runner + DSA**
   - Python sandbox image and harness; `apps/runner` service.
   - Problems, tests, and submissions schema; run/submit endpoints.
   - Monaco workspace, hints, history, and the roadmap graph.
5. **1v1 Arena**
   - WS tickets and hub, matchmaking queue, private rooms.
   - Server-authoritative timer, status relay, tab-switch forfeit, winner rules, Elo; lobby, match UI, and history.
6. **AI node**
   - Ollama model pull/benchmark on the 3050.
   - FastAPI voice service (faster-whisper + Kokoro).
   - Go `LLM` and voice clients, health checks, and the "AI offline" UX.
7. **ATS Resume Reviewer**
   - PDF extraction, LLM structured parse, JD keywords, the deterministic ATS scoring engine, recommendations, and the report UI.
8. **Voice AI Interview**
   - Planner, interview WS loop (VAD → STT partial/final → LLM stream → sentence TTS), text fallback.
   - Per-question evaluator, report UI.
9. **Dashboard completion**
   - Full aggregation, readiness score, weak-area detection with links, streaks, heatmap, quick resume.
10. **Content generation run**
    - Generate, validate, review, and import the full v1 starter content (§9).
11. **Polish & deploy**
    - GSAP + ScrollTrigger animations (landing page, dashboard reveals, roadmap transitions, match-end), and accessibility (respect `prefers-reduced-motion`).
    - VPS setup: Compose prod stack, Caddy HTTPS, Tailscale link to the PC, backups.
    - E2E tests (Playwright) covering the full `do.md` workflow.

---

## 13. Risks & Mitigations

| Risk | Mitigation |
| :--- | :--- |
| 4 GB VRAM limits LLM quality | Small context per call; evaluate one question per call; JSON-constrained outputs; swap model via `LLM` interface later |
| Voice latency on CPU STT/TTS | VAD-segmented utterances, sentence-level TTS streaming, `base.en` for partials; option to move Whisper to GPU |
| AI node offline (PC off) | Health checks, clear UI state; ATS score and all non-AI modules keep working |
| Running untrusted code on VPS | Isolated runner service, strict Docker flags, worker pool, timeouts; optional gVisor (`runsc`) |
| Quick Match with few users | Widening Elo window; private rooms always work |
| AI-generated content errors | Schema + solver validation, reference-solution execution for DSA, mandatory human review flag |
