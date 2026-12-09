"""Fetch /dashboard for several perf users and write the JSON, so two API builds can be compared."""
import json, os, sys, urllib.request, base64, hashlib, hmac, time
API, SECRET = os.environ["PERF_API"], os.environ["API_JWT_SECRET"]
assert ":8081" in API
b64 = lambda b: base64.urlsafe_b64encode(b).rstrip(b"=").decode()
def tok(uid):
    h = b64(json.dumps({"alg": "HS256", "typ": "JWT"}).encode()); n = int(time.time())
    p = b64(json.dumps({"sub": uid, "iss": "hireready-web", "aud": "hireready-api", "iat": n, "exp": n + 600}).encode())
    return f"{h}.{p}." + b64(hmac.new(SECRET.encode(), f"{h}.{p}".encode(), hashlib.sha256).digest())
w = json.load(open(os.path.join(os.environ["PERF_ROOT"], "results", "world.json")))
out = {}
for k in range(1, 41):
    u = w["users"][k]
    r = urllib.request.urlopen(urllib.request.Request(API + "/api/v1/dashboard", headers={"Authorization": "Bearer " + tok(u["id"])}))
    out[u["id"]] = json.loads(r.read())
json.dump(out, open(sys.argv[1], "w"), sort_keys=True)
print("users", len(out))
