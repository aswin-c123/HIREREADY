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

Tests:

- Go: `cd apps/api && go test ./...`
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
