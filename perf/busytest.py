"""Second concurrent interview must be refused cleanly (INTERVIEW_MAX_ACTIVE=1)."""
import time, sys
sys.path.insert(0, __import__("os").path.dirname(__file__))
import _aitest_lib as L
ids = []
for k in (901, 902):
    uid = L.WORLD["users"][k]["id"]
    st, r = L.call("POST", "/interviews", uid, {"jd_text": L.JD, "resume_text": L.RESUME, "kind": "technical", "mode": "text", "questions": 10, "level": "fresher"})
    print("create", k, st)
    ids.append((uid, r.get("id")))
for uid, iid in ids:
    while L.call("GET", f"/interviews/{iid}", uid)[1]["status"] == "planning":
        time.sleep(1)
t = time.time()
for uid, iid in ids:
    st, r = L.call("POST", f"/interviews/{iid}/start", uid)
    print("start", st, r.get("error") or r.get("code") or r.get("message") or "ok", round(time.time() - t, 2), "s")
for uid, iid in ids:
    L.call("POST", f"/interviews/{iid}/end", uid)
