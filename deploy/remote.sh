#!/usr/bin/env bash
# Runs on the server, from ~/hireready/app. deploy.sh calls it after uploading the code.
#   bash deploy/remote.sh [--seed]
# Content is imported on the first deploy, or whenever --seed is given.
# Re-importing keeps every user's submissions and progress.
set -euo pipefail

cd "$(dirname "$0")/.."
compose() { docker compose -f deploy/docker-compose.prod.yml --env-file ../.env "$@"; }
set -a; . ../.env; set +a

echo "== building the sandbox image"
docker build -q -t hireready-runner-python:3.12 deploy/runner-images/python

echo "== building and starting the stack"
compose up -d --build --remove-orphans

echo "== waiting for the API"
for i in $(seq 1 60); do
  if compose exec -T api wget -qO- http://127.0.0.1:8080/api/v1/health >/dev/null 2>&1; then
    break
  fi
  if [ "$i" = 60 ]; then
    echo "API did not come up"; compose logs --tail 50 api; exit 1
  fi
  sleep 2
done

count=$(compose exec -T postgres psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -tAc "select count(*) from problems")
if [ "${1:-}" = "--seed" ] || [ "$count" = "0" ]; then
  echo "== importing DSA content (several minutes)"
  compose run --rm --no-deps api seed -dir /content/dsa
fi

# Aptitude content is small and the import is idempotent, so it runs on every deploy to keep questions in step with the code.
echo "== importing Aptitude content"
compose run --rm --no-deps api seed-aptitude -dir /content/aptitude
compose run --rm --no-deps api seed-aptitude -dir /content/corecs

docker image prune -f >/dev/null
echo "== live at https://$SITE_ADDRESS"
