"""Records the health of the perf stack every few seconds: memory of the API, the runner and Postgres, the number of
database connections, the database size and the whole machine's CPU. Run it beside a load test.

    python perf/sampler.py perf/results/soak-samples.csv 60 120      # file, seconds between samples, how many samples
"""
import csv
import subprocess
import sys
import time


def ps(cmd: str) -> str:
    return subprocess.run(["powershell", "-NoProfile", "-Command", cmd], capture_output=True, text=True).stdout.strip()


def port_pid(port: int) -> str:
    return ps(f"(Get-NetTCPConnection -State Listen -LocalPort {port} -ErrorAction SilentlyContinue | Select-Object -First 1).OwningProcess")


def rss_mb(pid: str) -> float:
    if not pid:
        return 0.0
    out = ps(f"(Get-Process -Id {pid} -ErrorAction SilentlyContinue).WorkingSet64")
    return round(int(out) / 1048576, 1) if out.isdigit() else 0.0


def psql(sql: str) -> str:
    r = subprocess.run(["docker", "exec", "deploy-postgres-1", "psql", "-U", "hireready", "-d", "hireready_perf", "-tAc", sql], capture_output=True, text=True)
    return r.stdout.strip()


def main() -> None:
    path, every, count = sys.argv[1], int(sys.argv[2]), int(sys.argv[3])
    api_pid, runner_pid = port_pid(8081), port_pid(8091)
    with open(path, "w", newline="") as f:
        w = csv.writer(f)
        w.writerow(["time", "api_mb", "runner_mb", "pg_connections", "pg_active", "db_mb", "cpu_percent", "pg_container_mem"])
        for _ in range(count):
            cpu = ps("[math]::Round((Get-Counter '\\Processor(_Total)\\% Processor Time').CounterSamples[0].CookedValue,1)")
            conns = psql("select count(*), count(*) filter (where state='active') from pg_stat_activity where datname='hireready_perf'").split("|")
            size = psql("select round(pg_database_size('hireready_perf')/1048576.0,1)")
            mem = subprocess.run(["docker", "stats", "--no-stream", "--format", "{{.MemUsage}}", "deploy-postgres-1"], capture_output=True, text=True).stdout.strip()
            w.writerow([time.strftime("%H:%M:%S"), rss_mb(api_pid), rss_mb(runner_pid), *(conns + ["", ""])[:2], size, cpu, mem])
            f.flush()
            time.sleep(every)


if __name__ == "__main__":
    main()
