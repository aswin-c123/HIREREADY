#!/usr/bin/env bash
# Environment for the performance stack. Source it:  . perf/env.sh
# It points everything at the scratch database hireready_perf and a made-up secret, on ports 8081 and 8091.
# It never uses the real database or the real secrets. The database password is read from .env at run time.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PGPW="$(grep '^POSTGRES_PASSWORD=' "$ROOT/.env" | cut -d= -f2-)"
export DATABASE_URL="postgres://hireready:${PGPW}@localhost:5432/hireready_perf?sslmode=disable"
unset PGPW
export API_JWT_SECRET="perf-only-secret-0123456789abcdef0123456789abcdef"
export API_ADDR=":8081"
export RUNNER_URL="http://127.0.0.1:8091"
export RUNNER_ADDR="127.0.0.1:8091"
export RUNNER_IMAGE="hireready-runner-python:3.12"
export RUNNER_WORKERS="${RUNNER_WORKERS:-2}"
export GIN_MODE=release
export PERF_API="http://127.0.0.1:8081"
export PERF_ROOT="$ROOT/perf"
