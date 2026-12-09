# Performance report

Measured on 9 December 2026. Every number below comes from a script in `perf/` and a raw result file in `perf/results/`. Nothing here is an estimate unless it says so.

## How to read this

- **Machine.** One laptop: Ryzen 5 7535HS (12 threads), 15 GB RAM, RTX 3050 4 GB. The database and the code-runner sandboxes ran in Docker Desktop (WSL2, 7.4 GB). Not a cloud server.
- **The load generator ran on the same laptop.** It took part of the CPU, so a separate machine generating the load would show higher capacity.
- **Docker on Windows is slow at flushing to disk.** Database commits took 50 to 170 ms in normal use here. A Linux server with an SSD should be much better for write-heavy paths.
- **Isolation.** All tests ran against a scratch database (`hireready_perf`), the API on port 8081 and the runner on 8091. The real database `hireready` was never touched. The scratch data: 1,000 users, 200,000 practice answers, 30,000 submissions, 3,000 exam attempts, about 8,000 questions.
- **"Users" means simulated people**, each doing one action about every 5 seconds (the mix: dashboard, roadmap, problem pages, practice questions and answers). That is busy for a real user, so real capacity in registered users is higher.
- **p50, p95, p99** are the time within which 50%, 95% and 99% of requests finished. p95 is the one to watch.

## The headline answers

| Question | Measured answer (this laptop) |
|---|---|
| How many users can be active at once? | 1,000 users, each acting every 5 s (250 requests/s): p95 46 ms, zero errors. |
| Where does it run out? | About 610 requests/s, which is roughly 3,000 such users. The laptop's CPU is at 94 to 96% there and p95 rises to about 2 s. Still no errors. |
| How many sign-ins? | About 100 per second. 100 sign-ins at the same moment: p95 1.4 s. |
| 200 users start an exam in the same second? | All succeed. The whole flow (dashboard, start, 8 answers, submit, result) finished in 2.9 s. |
| Can it run for an hour? | Yes. 175,454 requests in 59 minutes, zero errors, p95 27.8 ms. Memory stayed flat. |
| How many code submissions? | 2 runner workers (the default): about 2.2 per second, 130 a minute. 4 workers: 3.4 per second. 6 workers: 4.0 per second. |
| How many mock interviews? | One at a time by design. A second person is refused in 0.03 s with a clear "busy" message. |

The first thing to run out is the code runner, long before the API.

## 1. Load test

Ramp from 10 to 1,000 users. All numbers are p95 unless stated. Files: `02-load`, `03-load-fine`, `04-diag300`, `05-repeat250`, `12-stress`.

| Users | Requests/s | p50 | p95 | p99 | Errors |
|---|---|---|---|---|---|
| 10 | 2.6 | 14 ms | 67 ms | 188 ms | 0 |
| 100 | 24.9 | 7 ms | 36 ms | 43 ms | 0 |
| 250 (3 repeats) | 61 to 62 | 7 ms | 30 to 31 ms | 36 to 38 ms | 0 |
| 400 | 99.9 | 7 ms | 31 ms | 36 ms | 0 |
| 600 | 149 | 8 ms | 35 ms | 51 ms | 0 |
| 800 | 198 | 8 ms | 33 ms | 41 ms | 0 |
| 1,000 | 250 | 9 ms | 46 ms | 191 ms | 0 |

Four earlier runs (200, 150, 250 and 300 users) showed a p99 of 0.9 to 11.6 s. Repeating the same loads gave clean results, so the stalls are intermittent. See "The stalls" below.

## 2. Stress test: finding the limit

1,000 users with shorter pauses between actions. Files: `13-stress-think`, `14-saturation`.

| Pause between actions | Requests/s | p50 | p95 | Errors |
|---|---|---|---|---|
| 5 s | 250 | 9 ms | 46 ms | 0 |
| 2 s | 513 | 14 ms | 170 ms | 0 |
| 1 s | 611 | 261 ms | 1.98 s | 0 |
| 0.5 s | 624 | 486 ms | 3.28 s | 0 |

It stops getting faster at about 610 to 620 requests/s. While saturated, the whole machine was at 94 to 96% CPU, and 8 to 9 of the 12 database connections were busy. The API itself used only 60 to 70 MB of memory. So the limit is CPU, and on this test the load generator was using some of it too. There were no errors even past the limit, because requests wait instead of failing.

## 3. Spike test

200 users start an exam at the same instant. File: `06-spike`.

| Step | p50 | p95 | max |
|---|---|---|---|
| Dashboard | 1,098 ms | 1,116 ms | 1,123 ms |
| Start exam | 322 ms | 340 ms | 348 ms |
| Save an answer (1,600 of them) | 90 ms | 120 ms | 222 ms |
| Submit | 413 ms | 422 ms | 444 ms |
| Whole flow per user | 2.9 s | | |

No errors. The dashboard is the slowest step: it runs about 20 queries one after another and the pool has 12 connections, so 200 at once queue up.

## 4. Soak test

200 users for 59 minutes, one pause of about 5 s. Files: `19-soak`, `19-soak-samples.csv`, `19-soak-slow.log`.

- 175,454 requests, 49 requests/s, **zero errors**.
- p50 6.0 ms, p95 27.8 ms, p99 38.1 ms.
- **No leak.** API memory went 35 MB at the start to 29 MB at the end (maximum 35 MB), so nothing in the API (including the in-memory rate limiter) grew without bound over the hour. The database grew from 118 to 132 MB from the data the test itself wrote.
- Five short stalls, all in the write calls (saving a practice answer), each lasting 0.5 to 0.7 s. See the next section.

## The stalls

In the 1,000-user and soak runs the tail latency (p99, max) sometimes jumps to 0.5 to 12 s even though the median stays at a few milliseconds.

What the evidence shows:

- In the soak, 26 slow requests fell into 5 short clusters. Nearly all were `POST` answers (database writes), and within a cluster they stalled at the same moment.
- 556 database commits took over 50 ms during the tests (average 316 ms, maximum 2.76 s). Reads were never slow. Our hot queries all run in 1 to 5 ms.
- I first suspected Postgres checkpoints. The soak does not support that: the stalls did not line up with checkpoint times.

The most likely cause is Docker Desktop on Windows flushing writes to disk in bursts. That is the part a Linux SSD server should fix, but it has not been proven. We will know by measuring again on the real server. Changing how commits are done (see the improvements) also reduces the damage.

## 5. Code-runner test

Each submission starts a fresh locked-down container. Files: `07` to `10`.

| Workers | 10 submitters at once | 25 submitters at once | Throughput |
|---|---|---|---|
| 2 (default) | p95 5.3 s | p95 11.6 s | 2.0 to 2.3 per second |
| 4 | p95 3.3 s | p95 7.7 s | 3.2 to 3.4 per second |
| 6 | p95 3.0 s | p95 6.5 s | 3.7 to 4.0 per second |

- One submission alone takes 0.8 s, almost all of it starting the container.
- Doubling the workers does not double the speed, because the same laptop CPU runs the containers and the API.
- **Infinite loops** (4 of 20 users submitting `while True`) were stopped in about 5.8 s each. Normal users in the same run still finished (p95 9.2 s). No container was left behind (`docker ps -a` showed no `hr-run-*` after each run).
- The API waits at most 90 s for the runner. At 2.2 submissions a second that is a queue of about 200 waiting submissions before users start seeing timeouts. In practice each user may submit only 15 a minute, so about 9 users submitting nonstop fill 2 workers.
- This replaces the earlier study-guide estimate of "about 17 minutes for 1,000 submissions". Measured: 1,000 submissions take about **7.5 minutes** with 2 workers, 5 minutes with 4 and 4 minutes with 6.

## 6. Database test

Run on the scratch database with 200,000 practice answers. File: `11-db-explain.txt`.

| Query | Time |
|---|---|
| Next practice question (largest topic, 2,091 questions) | 5.0 ms |
| Pick 25 random exam questions | 4.5 ms |
| Recent accuracy (last 100 answers) | 2.3 ms |
| Accuracy at a past date (trend point) | 0.9 ms |

All use indexes. None is a bottleneck at this size. The next-question query does work in proportion to the topic's size (one lookup per question), so it will grow with bigger topics.

The weak spot is commits, described above. Also: the pool holds 12 connections (the default, from the number of CPU threads), and every saved answer runs 3 extra statements afterwards (`activity.Touch`).

## 7. AI latency test

The interview AI (Qwen3 4B through Ollama) and the speech service. Files: `15` to `17`, `20`, `21`.

The first run happened with Ollama stuck on the CPU, because it failed to detect the GPU at start-up. After restarting it, it found the RTX 3050 and the model sat fully in video memory (2.9 GB). Both are shown, because they show how much the GPU matters.

| Step | CPU only | GPU |
|---|---|---|
| Plan, 10 questions | 53 s | 8.7 s |
| Plan, 15 questions | 53 s | 9.2 s |
| Plan, 20 questions | 71 s | 10.2 s |
| Interviewer turn that needs the model | 2.4 to 7.8 s | 0.4 to 0.7 s |
| Turn where the next question is scripted | 0.02 s | 0.01 to 0.03 s |
| Final report after ending | 59 to 104 s | 8 to 12 s |

Speech (the speech service runs `small.en` on the CPU in both cases):

- Speech to text takes 1.8 to 2.7 s per answer (a 2 to 15 s recording).
- Text to speech runs at about 0.35 times real time: 14.7 s of speech took 5.3 s. The first short clause takes 0.7 s.
- Two speech requests at once are queued, not parallel (5.3 s and 10.4 s).
- A voice turn is therefore about 2.5 s (hearing you) plus 0.6 s (thinking) plus 0.7 s (first words), about 4 s. The earlier design note measured 1.7 s with the smaller `base.en` model, which is less accurate. That is a trade-off to decide, not a bug.
- Only one interview can run at a time (the GPU is shared). The second person gets a clear "busy" answer in 0.03 s.

## 8. Browser test

A production build of the web app, using Chromium with the cache disabled for the cold numbers. File: `18-browser.json`.

| Page | Local first paint | Local largest paint | Fast 4G largest paint | Download |
|---|---|---|---|---|
| Landing | 108 ms | 108 ms | 0.5 s | 210 KB |
| Dashboard | 88 ms | 216 ms | 1.2 s | 240 KB |
| DSA roadmap | 120 ms | 224 ms | 1.2 s | 226 KB |
| Aptitude practice | 56 ms | 152 ms | 1.2 s | 224 KB |
| Core CS practice | 80 ms | 144 ms | 1.2 s | 224 KB |
| Workspace (code editor) | 80 ms | 156 ms | 1.25 s | 1,102 KB |

("Fast 4G" is 9 Mbit/s with 170 ms of delay. A page is considered good when the largest paint is under 2.5 s.)

Two findings in the workspace:

- About 900 KB of the 1.1 MB is the Monaco editor, downloaded from a public CDN (`cdn.jsdelivr.net`), not from our server. The workspace depends on a third party being reachable.
- On the 4G profile the layout shifts by 0.163 while the editor loads. Under 0.1 is considered good.

## What was not measured

- A real cloud server. Expect a 2-core cloud machine to be well below this laptop, and we will measure it after deploying.
- Several machines sending the load together.
- A real recruiter flow with a human in a browser under load. The browser test ran with an idle server.
- Lighthouse scores (not installed).

## What was changed after these tests

The first run of this report listed six improvements. Before building them I checked each against the data, and three did not hold up:

- **Caddy compression** was already on (`encode zstd gzip` in `deploy/Caddyfile`). Nothing to do.
- **Spacing out checkpoints** is not supported by the soak data (the stalls did not line up with checkpoints). Not changed.
- **A 30-second per-user dashboard cache** would not have helped the spike (200 different users each load the dashboard once, so every load misses), and it would show stale numbers right after an answer. The real cost was a loop that ran up to 16 accuracy queries one after another. That loop is now one query per module.
- **Keeping the AI model loaded** was already done (`keep_alive` of 24 hours, a warm-up at start, all layers on the GPU). The slow first AI run was Ollama failing to find the GPU, not a settings gap.

What was changed:

1. **One commit per practice answer, and a cheaper one.** The answer, the topic counters, the day's count and the streak were three separate commits. They are now one transaction (`apps/api/internal/aptitude/handlers.go`), and that transaction does not wait for the disk (`synchronous_commit` off for that transaction only, `apps/api/internal/db/durability.go`). The trade-off: if the server crashes, the last few hundred milliseconds of practice answers can be lost. The database is never corrupted. Sign-up, passwords, exam saves and exam results still wait for the disk. Finishing an exam also commits its day count and streak with the result (one commit instead of three, still durable).
2. **Dashboard trend in one query per module** instead of up to 16 (`AptAccuracyAsOfMany`). The JSON for 40 test users is byte-for-byte the same as before.
3. **Code runner waiting line.** At most 8 submissions per worker may wait (`RUNNER_QUEUE`). Past that, the runner answers 503 at once, the API turns it into a distinct `runner_busy` error ("Lots of people are running code right now. Try again in a few seconds."), and the workspace shows that message. Before, everyone waited, up to the 90 s client timeout. The default worker count now follows the CPU (one per 3 threads, between 2 and 8) when `RUNNER_WORKERS` is not set.
4. **Self-hosted code editor.** Monaco is copied from the pinned `monaco-editor` 0.55.1 package into `public/monaco` at build time (`apps/web/scripts/copy-monaco.mjs`). Before, the browser downloaded about 920 KB from cdn.jsdelivr.net.

Not done, and why:

- **Pre-started sandbox containers.** Reusing a container for different students' code weakens the isolation that the runner is built on. Not worth the risk for a gain that is mostly Docker Desktop start-up time. A Linux server starts containers faster.
- **Not running identical code twice.** Student code can be non-deterministic (random numbers, time), and the same code run twice is rare. Little gain, some risk of a wrong cached answer.
- **A waiting list for the AI interview** (instead of "busy"). It is a new screen, so it needs a mock and your approval first.
- **Choosing `small.en` or `base.en` for speech.** It is a quality choice, not a bug. `small.en` is more accurate and takes about 2.5 s per answer on the CPU. `base.en` is faster and less accurate.
- **Redis and a load balancer** until there is more than one API server. Then Redis would hold the shared cache and the rate limits (today per server, in memory).

## After the changes

Same laptop, same data, same scripts. Each "before" and "after" is the old and new build, run alternately three times (`perf/ab.sh`, `perf/ab-spike.sh`).

| Measure | Before | After |
|---|---|---|
| Saving a practice answer, p50 (600 users, 60 s) | 10.9, 10.9, 9.9 ms | 6.2, 5.5, 5.5 ms |
| Saving a practice answer, p95 | 16.0, 16.5, 15.1 ms | 7.3, 6.6, 6.6 ms |
| All requests, p95 (same run) | 31.1, 31.2, 26.6 ms | 20.1, 17.5, 17.6 ms |
| Spike: dashboard, 200 users at once, p50 | 1,085, 1,105, 1,123 ms | 723, 729, 686 ms |
| Spike: whole exam flow, p50 | 2.63, 2.64, 2.70 s | 2.56, 2.20, 2.16 s |
| Code runner, 25 submitters at once, 2 workers | everyone waits, slowest 11.8 s | slowest accepted 7.2 s, 21 of 75 told "busy" at once |
| Third-party downloads on the workspace page | 922 KB from cdn.jsdelivr.net | none |

What the after numbers do not show:

- **The commit stalls were not tested.** In all six A/B runs there were zero database commits over 50 ms, because the disk did not stall during those runs. So the change is proven to cut the work per answer (3 commits to 1, and an answer time about 45% lower), but not proven to remove the stalls themselves. That needs a run where a stall happens, or a real server.
- **The editor page got heavier on our side, not lighter overall.** The workspace download is 1,321 KB from our own server (it was 1,102 KB with 922 KB of it from the CDN). Our server uses gzip and the CDN used brotli. The 4G largest paint did not change (1.25 s before, 1.24 s after). The gain is independence: the editor no longer breaks if that CDN is blocked or down.
- **The layout shift (0.163 on 4G) did not change, so the CDN was not its cause.** The shifts are inside the editor box itself, as Monaco lays out its own parts at about 3.2 s on the throttled profile. The page around it does not move. Not fixed.
- **The tests still pass.** `go test -p 1 ./...` passes against the scratch database (run it with `-p 1`: the database tests share one database and collide when packages run in parallel). Playwright's sign-up, solve and aptitude flows pass against the new build, including the self-hosted editor.

## Next steps

1. Measure on a real Linux server once one exists (the stalls and the runner both depend on the disk and the CPU).
2. Redis and a second API server only when one server is not enough (one laptop-sized server held about 3,000 busy users in these tests).
3. Put the free Cloudflare CDN in front of the site, and give `/monaco` a long cache lifetime.
4. A waiting list for the AI interview (needs a mock first).
5. Decide the speech model trade-off.

## Reproducing

```
perf/run.sh -scenario login|mix|spike|runner ...      # load generator (Go, stdlib only)
perf/restart-runner.sh <workers>                       # restart the test runner
python -I perf/aitest.py <csv> <questions> <turns>     # interview timing
python -I perf/voicetest.py <csv>                      # speech timing
node perf/browser/browser.mjs <json>                   # page timing
```

`perf/ab.sh` and `perf/ab-spike.sh` run the before and after comparison (they keep the old binaries as `perf/bin/api-before.exe`). Source `perf/env.sh` first: it points everything at the scratch database and refuses the real one. The synthetic data is built by `perf/data.sql`. Raw results are in `perf/results/`.
