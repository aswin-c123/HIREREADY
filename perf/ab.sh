#!/usr/bin/env bash
# A/B the write path: run the same load against the build from before the improvements (perf/bin/api-before.exe)
# and after (perf/bin/api.exe), alternating, and count slow database commits (>50 ms, from the Postgres log)
# per 1,000 answers. Usage: perf/ab.sh <rounds> <users> <seconds>
cd "$(dirname "$0")/.."
. perf/env.sh
rounds=${1:-3}; users=${2:-600}; secs=${3:-60}
out=perf/results/23-ab-write
: > $out.jsonl
stop() { pid=$(netstat -ano | grep ':8081 ' | grep LISTENING | awk '{print $5}' | head -n1); [ -n "$pid" ] && taskkill //PID $pid //F >/dev/null 2>&1; sleep 1; }
for r in $(seq 1 $rounds); do
  for b in before after; do
    stop
    exe=perf/bin/api-before.exe; [ $b = after ] && exe=perf/bin/api.exe
    (nohup $exe > perf/logs/api-$b.log 2>&1 &)
    sleep 3
    t0=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    perf/run.sh -scenario mix -stages $users -stagedur ${secs}s -warm 5s -think 5s -out $out.$b.$r.jsonl > $out.$b.$r.txt 2>&1
    t1=$(date -u +%Y-%m-%dT%H:%M:%SZ)
    sleep 2
    slow=$(docker logs deploy-postgres-1 --since "$t0" --until "$t1" 2>&1 | grep -cE "duration: [0-9.]+ ms +(statement|execute [^:]*): commit")
    over500=$(docker logs deploy-postgres-1 --since "$t0" --until "$t1" 2>&1 | grep -E "duration: [0-9.]+ ms +(statement|execute [^:]*): commit" | sed -E 's/.*duration: ([0-9.]+) ms.*/\1/' | awk '$1>500' | wc -l)
    python - "$b" "$r" "$slow" "$over500" "$out.$b.$r.jsonl" >> $out.jsonl <<'PY'
import json, sys
b, r, slow, over, f = sys.argv[1:6]
rows = json.loads(open(f).read().strip().splitlines()[-1])["rows"]
ans = [x for x in rows if "answer" in x["Name"]]
n = sum(x["N"] for x in ans)
allr = next(x for x in rows if x["Name"] == "ALL")
print(json.dumps({"build": b, "round": int(r), "answers": n, "slow_commits_50ms": int(slow), "slow_commits_500ms": int(over),
    "slow_per_1000_answers": round(1000 * int(slow) / max(n, 1), 1), "answer_p50": round(max(x["P50"] for x in ans), 1), "answer_p95": round(max(x["P95"] for x in ans), 1),
    "answer_max": round(max(x["Max"] for x in ans), 1), "all_p95": round(allr["P95"], 1), "all_p99": round(allr["P99"], 1), "all_max": round(allr["Max"], 1), "rps": allr["RPS"]}))
PY
    tail -n 1 $out.jsonl
  done
done
stop
