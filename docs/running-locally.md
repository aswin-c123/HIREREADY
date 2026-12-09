# Running HireReady locally

Needs Docker Desktop, Go 1.25+ and Node 24. All services read the one `.env` at the repo root (copy `.env.example`).

1. Postgres: `docker compose -f deploy/docker-compose.dev.yml up -d`
2. Sandbox image (once, or after changing the harness):
   `docker build -t hireready-runner-python:3.12 deploy/runner-images/python`
3. Runner: `cd apps/runner && go build -o bin/runner.exe . && ./bin/runner.exe` (listens on 127.0.0.1:8090)
4. API: `cd apps/api && go build -o bin/api.exe ./cmd/api && ./bin/api.exe` (runs migrations, listens on :8080)
5. Content: `cd apps/api && go run ./cmd/seed` (add `-dry` to validate only, `-only <slug>` for one problem).
   Every expected output is computed by running the reference solution in the sandbox.
   Aptitude content: `cd apps/api && go run ./cmd/seed-aptitude` (add `-dry` to validate only). It imports
   `content/aptitude` (taxonomy, exam templates, questions) in one transaction and refuses the whole import if any
   line is invalid. Re-seeding updates questions in place by their `key` and retires ones no longer in the files.
   To rebuild the question files from the source datasets, see `content/aptitude/README.md`.
   Core CS content: `go run ./cmd/seed-aptitude -dir ../../content/corecs`. Each content folder names its module in
   `taxonomy.yaml`, and seeding one module never retires another's questions. Rebuild the Core CS question files with
   `cmd/corecs-ingest` (see `content/corecs/README.md`). Its questions are CC BY-NC 4.0, so non-commercial use only.
6. Web: `cd apps/web && npm install && npm run dev` (or `npm run build && npm start`), then open http://localhost:3000

## Mock interview (three more services)

The mock interview needs a language model and, for voice, speech. Everything runs on this machine. Measured on a
Ryzen 5 7535HS, 15 GB RAM and an RTX 3050 with 4 GB (see `docs/interview-part0-results.md`).

1. **Ollama** (the language model). Install it, then once: `ollama pull qwen3:4b-instruct-2507-q4_K_M` and
   `ollama pull qwen3:1.7b` (the slower fallback used if the first cannot load). For speed, start the server with
   `OLLAMA_FLASH_ATTENTION=1` and `OLLAMA_KV_CACHE_TYPE=q8_0` in its environment; without them it still works, a little
   slower. Close other GPU-heavy apps: the model wants about 3 GB of the 4 GB. If it cannot get the GPU, the brain drops
   to a smaller setting by itself and `/health` reports `degraded`.
2. **Brain** (plan, interviewer, grading; port 8200):
   `cd apps/brain && python -m venv .venv && .venv/Scripts/python -m pip install -r requirements.txt`, then
   `.venv/Scripts/python -m uvicorn brain.app:app --host 127.0.0.1 --port 8200`.
   `BRAIN_FAKE=1` starts it with scripted answers and no model, for tests.
3. **Voice** (speech to text and back; port 8100; only for voice interviews):
   `cd apps/voice && python -m venv .venv && .venv/Scripts/python -m pip install -r requirements.txt`. Put the Kokoro files
   `kokoro-v1.0.int8.onnx` and `voices-v1.0.bin` (Apache-2.0, from the kokoro-onnx releases) in `apps/voice/models/`.
   Then `.venv/Scripts/python -m uvicorn voice.app:app --host 127.0.0.1 --port 8100`. The first start downloads the
   Whisper `small.en` model (about 500 MB; set `STT_MODEL=base.en` for a faster, less accurate one). Without this
   service the setup page offers typing only. The browser's voice detector files are copied into `apps/web/public/vad`
   by `npm run dev` and `npm run build` (`scripts/copy-vad.mjs`); run `npm install` first.
4. The API reads `BRAIN_URL`, `VOICE_URL` and `INTERVIEW_MAX_ACTIVE` (default 1, because one GPU serves one interview at
   a time). The web app reaches the voice service through `VOICE_INTERNAL_URL` (default http://localhost:8100).
5. Brain and voice check the same signed token and shared secret (`API_JWT_SECRET`) as the API.

Brain tests: `cd apps/brain && .venv/Scripts/python -m pytest`. Quality run against the real model (about 5 minutes):
`.venv/Scripts/python -m evalset.run_eval`; the result is written to `evalset/last_run.json`.
Interview end-to-end tests: `cd apps/web && npx playwright test e2e/interview.spec.ts` (needs the brain and Ollama) and
`e2e/interview-voice.spec.ts` (also needs the voice service; a fake microphone plays a recorded answer) and
`e2e/interview-voice-noise.spec.ts` (the fake microphone plays only clicks and hum; no answer may be sent). Run them with
`--workers=1`: only one interview can be active.
Go integration tests with a fake brain: set `APT_TEST_DATABASE_URL` as below and run `go test ./internal/interview`.

Tests:

- Go: `cd apps/api && go test ./...`. With `APT_TEST_DATABASE_URL` set, add `-p 1`: the database tests share one database and collide when packages run in parallel.
- Aptitude integration tests need a scratch database: `APT_TEST_DATABASE_URL=postgres://.../hireready_scratch go test ./internal/exam` (it also proves Aptitude and Core CS stay apart).
  They refuse to run unless the URL contains "scratch" or "test", and are skipped when the variable is unset.
- End to end (stack running on :3000): `cd apps/web && npx playwright test`

Adding a problem: copy a file under `content/dsa/problems/`, edit it and run the seed. The seed refuses
the whole import if any problem fails validation or if a hand-written `expected` disagrees with the reference.

## Problem kinds

- **function** (default): one method on `class Solution`, declared under `function:` with `name`, `params`
  and `returns`. Each test input is an object of parameters, for example `{nums: [1, 2], target: 3}`.
- **design**: a class with state (min stack, LRU cache, trie). Set `kind: design`, `class:` and `methods:`
  (include `__init__` if the constructor takes arguments; use `returns: None` for methods that return
  nothing). Each test input is a call sequence, `{ops: [MinStack, push, getMin], args: [[], [3], []]}`; the
  first op constructs the object and the output is the list of return values, `null` for the constructor and
  for `None` returns. Use the `exact` (or `float`) comparator. See `content/dsa/problems/stack/min-stack.yaml`.

## Resume review

Needs the API and the brain. Ollama is only used to reword lines. After pulling this module, install the brain's new
dependency once: `cd apps/brain && .venv/Scripts/python -m pip install -r requirements.txt`. See `resume-module.md`.
