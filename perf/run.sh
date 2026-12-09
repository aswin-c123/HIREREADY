#!/usr/bin/env bash
# Runs the load tool against the perf stack:  perf/run.sh -scenario mix -stages 10 ...
cd "$(dirname "$0")/.."
. perf/env.sh
exec perf/bin/loadtool.exe "$@"
