# Design decisions

Each entry: the question, what was chosen, why, and what it costs.

## System shape

### Why separate services instead of one program?
Each split follows a real difference. The **runner** holds the Docker socket, the most dangerous permission in the
system, so nothing else does. The **brain** and **voice** services are Python because the model and speech libraries
are. Everything else stays in one Go API.
**Cost:** more processes to start and network calls that can fail, so every call needs a timeout and a fallback.

### Why Go for the API?
Static types, cheap concurrency for background workers and streaming, and a single binary with migrations inside.

### Why PostgreSQL for the job queue, not RabbitMQ or Redis?
There are few jobs on one machine, and they must survive a restart. `FOR UPDATE SKIP LOCKED` lets workers claim a row
without blocking each other, in the same transaction as the data the job is about.
**Cost:** workers poll. **Change when:** many workers or a high job rate.

### Why do the AI services keep no state?
A model server is the part most likely to crash or run out of memory. If the database holds the conversation, a restart
loses nothing.
**Cost:** every request carries the context it needs.

### Why server-sent events for the interviewer, not WebSockets?
A turn is one request with a streamed reply. SSE does that over plain HTTP, through the existing proxy and token check.
**Cost:** one direction only. The 1v1 arena, if built, would need WebSockets.

### Why sqlc rather than an ORM?
SQL is written by hand and Go types are generated from it, so a wrong column fails at build time and the query plan has
no surprises.

## Correctness and concurrency

### How can two requests not both finish the same exam?
`UPDATE ... SET status = ... WHERE id = $1 AND status = 'in_progress'`. The database lets one of them change the row;
the other changes nothing and stops. This is compare-and-set.

### How is "only one active interview" guaranteed?
Per user, by a partial unique index. Per machine, by taking an advisory lock before counting, so two people starting at
the same moment cannot both pass.

### What makes a retried answer safe?
The request carries the id of the question being answered. The answer is saved before the model is called. A repeat
either replays the next question or builds it from the saved answer.

### Why is the exam timer on the server?
A browser clock can be changed. The save statement itself checks the deadline.

## Running untrusted code

### Why Docker per run?
It gives a fresh filesystem and enforceable memory, CPU, process and network limits.
**Cost:** container start-up time, and containers share the host kernel. gVisor or microVMs would isolate better.

### Why does the sandbox never get the expected output?
Code that can read the answers can print them. The sandbox returns outputs and Go compares them.

### Why a random token on the result line?
The harness and the user's code share one process. The token and captured output stop a `print` from posing as the
result.

## Using a small model

### Why a local 4B model?
No cost per question and no resume sent to a third party. It has to fit a 4 GB GPU.
**Cost:** it makes mistakes, which shaped most of what follows.

### How do you keep it from making things up?
- Constrain the output to a JSON schema.
- Give it one small job per call.
- Check the result in code: resume quotes must be in the resume, a follow-up must be short and not a repeat.
- Have a plain fallback for every call.

### Why does code compute the score?
A model that writes a number can be talked into it. The model only marks points and quotes evidence; code verifies the
quotes.

### Why a question bank instead of generating questions?
The first version asked technical questions that did not fit the job. The bank gives a stored answer to grade against, and code picks
skills by name from the job.
**Cost:** someone has to write and review it. It is currently AI-written and unreviewed.

### Why is the resume score deterministic?
The same input must give the same number, and it must work with the model off. The weights are not tuned to make a high
score easy.

## Speed and load

Measured numbers are in [performance.md](performance.md).

### Why may a practice answer skip waiting for the disk?
A practice answer, the topic counters, the day's count and the streak now commit in one transaction, and that transaction
sets `synchronous_commit` off (`db.RelaxDurability`). A crash can lose the last few hundred milliseconds of practice
answers, and nothing else. Exam saves, exam results, sign-up and passwords still wait for the disk.
**Cost:** a small window of lost practice answers. **Why:** on a slow disk every commit waits, and one stalled flush stalls
the writes behind it.

### Why does the code runner refuse people instead of making them wait?
The runner holds a fixed number of slots and lets a limited line wait (`RUNNER_QUEUE`). A longer line only turns into a
90-second timeout. A quick "busy, try again in a few seconds" (a 503 with its own error code) is honest and keeps every
other request fast.
**Cost:** some students see "busy" at the busiest moments. **Change when:** more machines can run sandboxes.

### Why is the code editor served from our own site?
The editor library was fetched from a public CDN: a third party the workspace could not work without, and about 920 KB
the first visit. It is now copied into `public/monaco` from a pinned version at build time.
**Cost:** a larger download from our own server (gzip, where the CDN used brotli) and 16 MB in the image.

### Why were some planned speed-ups dropped?
Each was checked against the measurements first. Caddy compression was already on. A 30-second dashboard cache would not
have helped (each of 200 users loads the dashboard once) and would show stale numbers; the real cost was a loop of 16
queries, which became one. Spacing out checkpoints did not match when the stalls happened. Pre-started sandbox containers
would weaken isolation. Running identical code only once could return a wrong cached result for code that uses random
numbers or time.

## Problems met and how they were fixed

These came from real testing. They are the most useful part to talk about.

| Symptom | Cause | Fix | Lesson |
|---|---|---|---|
| Every first interview turn used the fallback question | Go sent an empty list as `null`, which the brain rejected | Send `[]`; test both sides | A fallback can hide a bug. Log when it runs |
| The interviewer's own "Okay." was transcribed 27 times | The microphone heard the speakers | Close the microphone while speaking and briefly after | Test audio with the real loop, not clean files |
| Keyboard and fan noise became words | A volume threshold cannot tell noise from speech | A neural voice detector, and drop low-confidence text | Choose the signal that matches the question |
| Saying "I don't know" got a request for more detail | The model chose the next action freely | Code detects it and removes follow-up from the allowed actions | Rules that must hold belong in code |
| Replies stalled for 7 to 16 s | Background grading used the GPU during a turn | Background work waits for turns and for 15 s after | One scarce resource needs priority |
| A good teamwork answer was graded low | Abstract key points share few words with a good answer | A different evidence rule for personal questions | Look at real output, not only pass rates |
| The model often returned no rewordings | The JSON schema allowed an empty list | Require one item per line asked | A schema is part of the prompt |
| A model reordering sentences passed the checks but changed their meaning | The checks compared words, not meaning | The feature was removed | If you cannot verify it, do not ship it |
| Padding the skills list raised the resume score | Repeats counted towards the length check | Remove repeats before measuring | Try to game your own metric |

## What I would do next

1. Review the question banks by hand.
2. Test voice with real speakers, accents and microphones.
3. Put the AI services into the deployment.
4. Connect the interview results to the dashboard.
5. Build the 1v1 arena.
