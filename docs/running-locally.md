# Running HireReady locally

Needs Docker Desktop, Go 1.25+ and Node 24. All services read the one `.env` at the repo root (copy `.env.example`).

1. Postgres: `docker compose -f deploy/docker-compose.dev.yml up -d`
2. Sandbox image (once, or after changing the harness):
   `docker build -t hireready-runner-python:3.12 deploy/runner-images/python`
3. Runner: `cd apps/runner && go build -o bin/runner.exe . && ./bin/runner.exe` (listens on 127.0.0.1:8090)
4. API: `cd apps/api && go build -o bin/api.exe ./cmd/api && ./bin/api.exe` (runs migrations, listens on :8080)
5. Content: `cd apps/api && go run ./cmd/seed` (add `-dry` to validate only, `-only <slug>` for one problem).
   Every expected output is computed by running the reference solution in the sandbox.
6. Web: `cd apps/web && npm install && npm run dev` (or `npm run build && npm start`), then open http://localhost:3000

Tests:

- Go: `cd apps/api && go test ./...`
- End to end (stack running on :3000): `cd apps/web && npx playwright test`

Adding a problem: copy a file under `content/dsa/problems/`, edit it and run the seed. The seed refuses
the whole import if any problem fails validation or if a hand-written `expected` disagrees with the reference.
