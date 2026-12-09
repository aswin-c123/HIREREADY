"""AI latency test: runs a text interview through the perf API (port 8081) and times every step.

Usage (after `. perf/env.sh`, brain running on 8200, Ollama running):
    python perf/aitest.py <csv> [questions=10] [turns=4]

It refuses to run against anything but the perf API. Everything it writes lands in hireready_perf.
Text in the job description and resume is synthetic.
"""
import base64, hashlib, hmac, json, os, sys, time, urllib.request, urllib.error

API = os.environ.get("PERF_API", "")
SECRET = os.environ.get("API_JWT_SECRET", "")
if ":8081" not in API or not SECRET:
    sys.exit("refusing to run: source perf/env.sh first (PERF_API must be the :8081 perf API)")

WORLD = json.load(open(os.path.join(os.environ["PERF_ROOT"], "results", "world.json")))


def b64(b):
    return base64.urlsafe_b64encode(b).rstrip(b"=").decode()


def token(uid):
    h = b64(json.dumps({"alg": "HS256", "typ": "JWT"}).encode())
    now = int(time.time())
    p = b64(json.dumps({"sub": uid, "iss": "hireready-web", "aud": "hireready-api", "iat": now, "exp": now + 3600}).encode())
    sig = hmac.new(SECRET.encode(), f"{h}.{p}".encode(), hashlib.sha256).digest()
    return f"{h}.{p}.{b64(sig)}"


JD = ("Junior Backend Engineer. We build a payments API in Go and PostgreSQL. You will write REST endpoints, "
      "design tables and indexes, write unit tests, and help on call. Skills: Go or a similar language, SQL, "
      "REST, Git, Docker, basic cloud knowledge. Fresher or up to 1 year of experience is welcome.")
RESUME = ("Priya Test, B.Tech Computer Science 2026. Projects: a library management web app in Java and MySQL with "
          "login, search and fines; a chat app using Node.js and WebSockets; a small REST API in Go with PostgreSQL "
          "that stores expenses, with unit tests and a Dockerfile. Skills: Java, Go, SQL, Git, Docker, Linux basics. "
          "Internship: three months at a small startup fixing bugs in a Node.js service.")
ANSWERS = [
    "I built a REST API in Go with PostgreSQL for tracking expenses. I designed the tables, added an index on the user and date columns, and wrote unit tests for the handlers.",
    "An index is a sorted structure that lets the database find rows without reading the whole table. It makes reads faster but slows writes a little and uses disk space.",
    "In my internship I found a bug where a Node service crashed on empty input. I reproduced it with a test, added a check, and wrote a regression test.",
    "A goroutine is a lightweight thread managed by the Go runtime. Channels let goroutines send values safely to each other without sharing memory.",
    "I would first check the logs and metrics, then reproduce the issue, then roll back if users are affected, and write a short note about the cause afterwards.",
]


def call(method, path, uid, body=None, stream=False):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + "/api/v1" + path, data=data, method=method,
                                 headers={"Authorization": "Bearer " + token(uid), "Content-Type": "application/json"})
    try:
        r = urllib.request.urlopen(req, timeout=180)
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b"{}")
    if stream:
        return r
    return r.status, json.loads(r.read() or b"{}")


def turn(uid, iid, turn_id, answer):
    t0 = time.time()
    r = call("POST", f"/interviews/{iid}/turn", uid, {"turn_id": turn_id, "answer": answer, "answer_ms": 20000}, stream=True)
    if isinstance(r, tuple):
        return r[0], None, None, None, None
    first_say = None
    done = None
    ev = None
    for raw in r:
        line = raw.decode().rstrip("\n")
        if line.startswith("event: "):
            ev = line[7:]
        elif line.startswith("data: "):
            now = time.time() - t0
            if ev == "say" and first_say is None:
                first_say = now
            if ev == "done":
                done = (now, json.loads(line[6:]))
    return 200, first_say, done[0] if done else None, done[1] if done else None, None


def main():
    out = sys.argv[1]
    nq = int(sys.argv[2]) if len(sys.argv) > 2 else 10
    nturns = int(sys.argv[3]) if len(sys.argv) > 3 else 4
    uid = WORLD["users"][900]["id"] if isinstance(WORLD["users"][900], dict) else WORLD["users"][900]
    rows = []
    # clean any leftover interview of this user (scratch DB only)
    st, lst = call("GET", "/interviews", uid)
    for it in (lst if isinstance(lst, list) else lst.get("interviews", [])):
        if it.get("status") in ("active", "ready", "planning"):
            call("POST", f"/interviews/{it['id']}/end", uid)
    t0 = time.time()
    st, r = call("POST", "/interviews", uid, {"jd_text": JD, "resume_text": RESUME, "kind": "technical", "mode": "text", "questions": nq, "level": "fresher"})
    if st != 201:
        sys.exit(f"create failed {st} {r}")
    iid = r["id"]
    while True:
        st, v = call("GET", f"/interviews/{iid}", uid)
        if v["status"] not in ("planning",):
            break
        time.sleep(0.5)
    plan_s = time.time() - t0
    rows.append(("plan", nq, round(plan_s, 2), v["status"], v.get("error") or ""))
    print(f"plan for {nq} questions: {plan_s:.1f} s, status {v['status']} {v.get('error') or ''}", flush=True)
    if v["status"] != "ready":
        write(out, rows)
        return
    st, v = call("POST", f"/interviews/{iid}/start", uid)
    cur = v["current"]
    for i in range(nturns):
        st, fs, dn, view, _ = turn(uid, iid, cur["turn_id"], ANSWERS[i % len(ANSWERS)])
        if st != 200:
            print(f"turn {i + 1}: HTTP {st}")
            rows.append(("turn", i + 1, st, "", ""))
            break
        print(f"turn {i + 1}: first words {fs:.2f} s, whole turn {dn:.2f} s", flush=True)
        rows.append(("turn", i + 1, round(fs or 0, 2), round(dn or 0, 2), view.get("kind", "")))
        if view.get("finished"):
            break
        cur = view
    t1 = time.time()
    call("POST", f"/interviews/{iid}/end", uid)
    # the report is graded in the background: wait until it is done
    while True:
        st, rep = call("GET", f"/interviews/{iid}/report", uid)
        s = json.dumps(rep)
        if st == 200 and '"queued"' not in s and '"grading"' not in s[:200]:
            break
        if time.time() - t1 > 240:
            break
        time.sleep(1)
    rows.append(("report", nq, round(time.time() - t1, 2), "", ""))
    print(f"report ready {time.time() - t1:.1f} s after ending", flush=True)
    write(out, rows)


def write(out, rows):
    new = not os.path.exists(out)
    with open(out, "a") as f:
        if new:
            f.write("step,a,b,c,d\n")
        for r in rows:
            f.write(",".join(str(x) for x in r) + "\n")


main()
