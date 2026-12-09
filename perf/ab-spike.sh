#!/usr/bin/env bash
# A/B the spike: 200 users start an exam in the same instant. Usage: perf/ab-spike.sh <rounds>
cd "$(dirname "$0")/.."
. perf/env.sh
out=perf/results/24-ab-spike
: > $out.txt
stop() { pid=$(netstat -ano | grep ':8081 ' | grep LISTENING | awk '{print $5}' | head -n1); [ -n "$pid" ] && taskkill //PID $pid //F >/dev/null 2>&1; sleep 1; }
for r in $(seq 1 ${1:-3}); do
  for b in before after; do
    stop
    exe=perf/bin/api-before.exe; [ $b = after ] && exe=perf/bin/api.exe
    (nohup $exe > perf/logs/api-$b.log 2>&1 &)
    sleep 3
    res=$(perf/run.sh -scenario spike -n 200 -useroffset 500 -out $out.$b.$r.jsonl 2>&1)
    d=$(echo "$res" | grep "spike: GET /dashboard" | awk '{print "dash p50 "$6" p95 "$7" max "$9}')
    a=$(echo "$res" | grep "PUT answer" | awk '{print "answer p50 "$7" p95 "$8" max "$10}')
    f=$(echo "$res" | grep "whole flow" | sed -E 's/.*p50 ([0-9]+) ms, p95 ([0-9]+) ms.*all done in ([0-9.]+) s.*/flow p50 \1 p95 \2 total \3 s/')
    echo "$b round $r | $d | $a | $f" | tee -a $out.txt
  done
done
stop
