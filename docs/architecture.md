# Architecture and system design

This describes the system **as built**. The first plan is in [architecture-and-plan.md](architecture-and-plan.md) and
differs in places.

1. [Services](#services)
2. [Signing in and calling the API](#signing-in-and-calling-the-api)
3. [Running code](#running-code)
4. [Exams](#exams)
5. [Mock interview](#mock-interview)
6. [Resume review](#resume-review)
7. [Data model](#data-model)
8. [Security](#security)
9. [Failure behaviour](#failure-behaviour)
10. [Deployment](#deployment)
11. [Scaling it](#scaling-it)

## Services

| Service | Port | Language | Owns | State |
|---|---|---|---|---|
| Web | 3000 | TypeScript, Next.js | Pages, session cookie, proxy to the API and voice | Session in a cookie |
| API | 8080 | Go | Users, content, judging, exams, interviews, resume checks, background jobs | PostgreSQL |
| Runner | 8090 | Go | Starting sandbox containers | None |
| Brain | 8200 | Python | Interview planning, turns, grading, report; resume reading, scoring, writing files | None |
| Voice | 8100 | Python | Speech to text and text to speech | None |
| Ollama | 11434 | | The language model | None |

```mermaid
flowchart TB
    subgraph Client
        B["Browser<br/>UI, Monaco editor, voice detector"]
    end
    subgraph App["Application"]
        W["Web (Next.js)<br/>pages, /api/token, rewrites"]
        A["API (Go)<br/>REST, SSE, workers, sweepers"]
        P[("PostgreSQL")]
    end
    subgraph Exec["Code execution"]
        R["Runner (Go)"]
        S["One container per run"]
    end
    subgraph AI["AI, on a machine with a GPU"]
        BR["Brain (FastAPI)"]
        V["Voice (FastAPI, CPU)"]
        O["Ollama (GPU)"]
    end
    B -->|"HTTPS"| W
    W -->|"/api/v1"| A
    W -->|"/voice"| V
    A -->|"SQL"| P
    A -->|"HTTP"| R
    R -->|"docker run"| S
    A -->|"HTTP, shared secret"| BR
    BR --> O
```

The browser talks to one origin. Next.js forwards `/api/v1` to Go and `/voice` to the voice service, so there is no
CORS and neither service needs to be public.

## Signing in and calling the API

```mermaid
sequenceDiagram
    participant B as Browser
    participant W as Next.js
    participant A as Go API
    participant D as PostgreSQL
    B->>W: email and password
    W->>A: POST /auth/login with the internal key
    A->>D: find the user
    A->>A: argon2id check
    A-->>W: user id and name
    W-->>B: session cookie
    B->>W: GET /api/token
    W-->>B: signed token, valid 5 minutes
    B->>A: request with the token (through the rewrite)
    A->>A: check signature, issuer, audience, expiry
    A-->>B: data
```

- The long-lived session (14 days) stays in a cookie that the Go API never reads.
- The API only needs the shared signing secret to trust a request. It keeps no session table.
- The browser caches the token, refreshes it shortly before expiry, and retries once on a 401.
- The page guard in the web app is a convenience. The API checks every request itself.

## Running code

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Go API
    participant R as Runner
    participant S as Sandbox container
    participant D as PostgreSQL
    B->>A: POST /problems/{slug}/submit with code
    A->>A: rate limit, size check
    A->>D: load all test cases
    A->>R: code and inputs only
    R->>R: wait for a free worker slot
    R->>S: docker run, payload on stdin
    S->>S: run each input with a time limit
    S-->>R: one result line, prefixed with a random token
    R-->>A: outputs, timings, errors
    A->>A: compare with expected outputs
    A->>D: save submission, progress, streak
    A-->>B: verdict, without hidden inputs
```

**Container limits:** no network, 256 MB memory with no swap, half a CPU, 64 processes, read-only filesystem with a
32 MB `/tmp`, non-root user, all Linux capabilities dropped, no new privileges.

**Time limits** at two levels: the harness stops each test with an alarm signal, and the runner kills the whole
container if the run exceeds its budget (at most 40 s).

**Comparing answers** is done in Go: `exact`, `unordered`, `unordered_deep` or `float` with a tolerance.

**Two problem kinds:** a function (`Solution.method`) and a design problem (a class driven by a sequence of calls, such
as an LRU cache).

**Content is verified at import.** Every expected output is produced by running the reference solution in the same
sandbox. The import writes nothing unless every problem passes.

## Exams

One engine serves both Aptitude and Core CS; a `module` column keeps them apart.

```mermaid
stateDiagram-v2
    [*] --> in_progress: start
    in_progress --> submitted: person submits
    in_progress --> expired: deadline passes
    submitted --> [*]
    expired --> [*]
```

- **Frozen at start:** question ids, the shuffled option order and the marking rules. Later content edits never change a
  running or finished exam.
- **The server owns the clock.** An answer is saved only by a statement that also checks `deadline_at > now()`.
- **Submit and the expiry sweeper can race.** Both finish the exam with `UPDATE ... WHERE status = 'in_progress'`, so
  exactly one wins.
- **One running exam per user** is a partial unique index, not an application check.
- **Percentile** appears only for ready-made exams and only after 20 attempts.
- The answer key is never sent while an exam is running.

## Mock interview

```mermaid
stateDiagram-v2
    [*] --> planning
    planning --> ready: plan job succeeds
    planning --> failed: retries used up
    ready --> active: start
    active --> finishing: closing question, end, or idle 10 minutes
    finishing --> finished: report job
    finished --> [*]
```

### One turn

```mermaid
sequenceDiagram
    participant B as Browser
    participant A as Go API
    participant D as PostgreSQL
    participant BR as Brain
    participant O as Ollama
    B->>A: POST /turn with turn_id and answer
    A->>D: save the answer first
    A->>BR: question, answer, recent history, limits
    BR->>BR: guard the input, list allowed actions
    BR->>O: at most one model call
    BR->>BR: check the follow-up
    BR-->>A: streamed words and the action
    A-->>B: server-sent events
    A->>A: enforce the rules again
    A->>D: save the next question, queue grading
```

- **Idempotent:** sending the same `turn_id` again replays the next question, or rebuilds it from the saved answer.
- **If the brain fails**, Go asks the next planned question itself. The interview does not stop.

### The brain's two graphs

```mermaid
flowchart LR
    subgraph Plan
        direction LR
        p1["read job"] --> p2["read resume"] --> p3["ground"] --> p4["gap"] --> p5["compose"] --> p6["write questions"] --> p7["finalize"]
    end
    subgraph Turn
        direction LR
        t1["guard"] --> t2["allow"]
        t2 -->|"only one action"| t3["fixed line"]
        t2 -->|"a choice"| t4["interviewer"] --> t5["validate"]
    end
```

### Voice

The browser runs the loop. A small neural voice detector (Silero) cuts the audio at pauses, each piece is transcribed
while the person is still talking, and the reply is turned into speech clause by clause so it starts early. The
microphone is closed while the interviewer speaks.

### Grading

The model never writes a score. It marks each key point yes, partial or no and quotes the words that show it. Code
checks every quote against the answer, then computes 75% accuracy plus 25% communication. Sentences that try to
instruct the grader are removed first.

Details and measurements: [interview-module.md](interview-module.md).

## Resume review

```mermaid
flowchart TB
    U["Upload PDF or Word"] --> E["Read text into sections"]
    E --> C["Match against the job's keywords"]
    C --> SC["Score: keywords 45, role fit 20,<br/>sections 20, verbs and numbers 15"]
    SC --> Q["Check row saved as 'writing'"]
    Q --> WK["Background writer,<br/>one part at a time,<br/>waits for live interviews"]
    WK --> SG["Suggestions"]
    SG --> T["Person ticks what is true"]
    T --> PV["Preview and new score"]
    PV --> F["Download PDF or Word"]
```

Reading, scoring, banked suggestions and file writing are plain code and work with the model switched off. The model
only rewords weak lines, and a rewording is shown only if it keeps the same numbers and skills and adds no claim.

Details: [resume-module.md](resume-module.md).

## Data model

**Coding practice**

```mermaid
erDiagram
    users ||--o{ daily_activity : logs
    users ||--o{ submissions : makes
    users ||--o{ user_problem_progress : has
    dsa_topics ||--o{ problems : groups
    dsa_topics ||--o{ dsa_topic_edges : requires
    problems ||--o{ test_cases : has
    problems ||--o{ submissions : receives
    problems ||--o{ user_problem_progress : tracked_in
```

**Practice and exams** (Aptitude and Core CS share these)

```mermaid
erDiagram
    apt_subjects ||--o{ apt_topics : has
    apt_topics ||--o{ apt_questions : has
    apt_questions ||--o{ apt_practice_answers : answered_in
    apt_exam_templates ||--o{ apt_exam_attempts : starts
    apt_exam_attempts ||--o{ apt_exam_answers : holds
```

**Interview and resume** (each belongs to one user)

```mermaid
erDiagram
    interviews ||--o{ interview_turns : has
    interviews ||--o{ interview_evals : graded_by
    interviews ||--o{ interview_jobs : queues
    interviews ||--o{ interview_events : records
    resumes ||--o{ resume_checks : checked_in
```

Design points:

- **Relational columns for what is queried, `jsonb` for documents** read and written whole: the interview plan, the
  parsed resume, test inputs and outputs.
- **Rules as constraints:** one running exam per user, one active interview per user, unique email ignoring case, a
  correct option that must exist.
- **Indexes follow the queries**, including partial indexes for the due jobs and the running exams.
- **Migrations are SQL files embedded in the binary**, applied in order at start, each in its own transaction.

## Security

| Risk | Defence |
|---|---|
| Hostile code | Separate runner, locked-down container per run, size and output limits, expected outputs never sent in |
| Faking a result with `print` | User output is captured; the result line carries a random token |
| Password theft | argon2id with a random salt, constant-time compare |
| Guessing passwords | 10 tries per email in 15 minutes; unknown emails take the same time |
| Abuse | Per-user rate limits on runs, answers, uploads, interview and check creation |
| Reading another person's data | Queries on personal rows filter by the signed-in user |
| Prompt injection | Candidate text is marked as data, instruction sentences are removed, quotes are verified, scores are computed by code |
| Service-to-service calls | Shared secret for the brain; the same signed token as the API for voice |
| Large or odd uploads | Size limits; only PDF and Word are read |

## Failure behaviour

| What fails | What happens |
|---|---|
| Brain, during an interview | Go asks the next planned question and records the reason |
| Model out of GPU memory | Falls back to another GPU setting, then a smaller model, and retries the best after 5 minutes |
| A background job | Retried after 5, 20 and 60 s, then the page says what happened |
| API restarts while a job runs | A job locked for more than 3 minutes is claimed again |
| Connection lost mid-interview | A sweeper ends it after 10 idle minutes and grades what was answered |
| Model offline | Everything else keeps working; resume scoring still works |

## Deployment

The production Compose file runs the web, API, runner, PostgreSQL, Caddy (automatic HTTPS) and a nightly database
backup kept for 14 days. Only ports 80 and 443 are public. See [deploying.md](deploying.md).

```mermaid
flowchart LR
    I["Internet"] -->|"443"| C["Caddy"]
    C --> W["web"]
    W --> A["api"]
    A --> P[("postgres")]
    A --> R["runner"]
    R -->|"docker socket"| S["sandboxes"]
    BK["backup"] --> P
```

**Not done yet:** it has not been deployed, and the Compose file has no brain, voice or Ollama service.

## Scaling it

None of this is built. It is the order I would change things in, and why.

| First limit | Change |
|---|---|
| One GPU serves one interview | Queue interviews; add GPU workers behind the brain, which already keeps no state; or a hosted model behind the same interface |
| Code runs queue on one machine | Run several runners on separate hosts behind a queue; the API only knows a URL |
| Rate limits live in one process | Move the counters to Redis before running a second API instance |
| Interview "one at a time" and "model busy" are partly in memory | Keep the busy signal in the database or Redis |
| Job queue polling on Postgres | Fine well past this size; move to a broker only if polling shows in the database load |
| Read load on content | Cache the taxonomy and problems, which change only on import |
| The runner holds the Docker socket | Use gVisor or microVMs for stronger isolation |
