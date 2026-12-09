#!/usr/bin/env bash
# Restart the perf runner (port 8091) with RUNNER_WORKERS=$1
cd "$(dirname "$0")/.."
pid=$(netstat -ano | grep ':8091 ' | grep LISTENING | awk '{print $5}' | head -n1)
[ -n "$pid" ] && taskkill //PID "$pid" //F >/dev/null 2>&1
sleep 1
export RUNNER_WORKERS=$1
. perf/env.sh
nohup perf/bin/runner.exe > perf/logs/runner.log 2>&1 &
sleep 2
curl -s -m 3 http://127.0.0.1:8091/health; echo " workers=$RUNNER_WORKERS"
