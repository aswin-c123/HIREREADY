"""Voice latency test against the perf-secret voice service (port 8100): text to speech, then speech to text on the
same audio, three rounds, plus two simultaneous speech requests to show they queue (one worker each).
Usage: . perf/env.sh && python -I perf/voicetest.py <csv>"""
import base64, hashlib, hmac, json, os, sys, threading, time, urllib.request, uuid

SECRET = os.environ.get("API_JWT_SECRET", "")
if "perf-only" not in SECRET:
    sys.exit("source perf/env.sh first")
V = "http://127.0.0.1:8100"


def b64(b):
    return base64.urlsafe_b64encode(b).rstrip(b"=").decode()


def tok():
    h = b64(json.dumps({"alg": "HS256", "typ": "JWT"}).encode())
    n = int(time.time())
    p = b64(json.dumps({"sub": "perf-voice", "iss": "hireready-web", "aud": "hireready-api", "iat": n, "exp": n + 600}).encode())
    return f"{h}.{p}." + b64(hmac.new(SECRET.encode(), f"{h}.{p}".encode(), hashlib.sha256).digest())


def tts(text):
    t = time.time()
    r = urllib.request.urlopen(urllib.request.Request(V + "/tts", data=json.dumps({"text": text}).encode(),
                               headers={"Authorization": "Bearer " + tok(), "Content-Type": "application/json"}), timeout=60)
    wav = r.read()
    return wav, time.time() - t, int(r.headers.get("X-Synth-Ms", 0))


def stt(wav):
    bd = uuid.uuid4().hex
    body = (f'--{bd}\r\nContent-Disposition: form-data; name="file"; filename="a.wav"\r\nContent-Type: audio/wav\r\n\r\n').encode() + wav + \
           (f'\r\n--{bd}\r\nContent-Disposition: form-data; name="hint"\r\n\r\nGo PostgreSQL Docker\r\n--{bd}--\r\n').encode()
    t = time.time()
    r = urllib.request.urlopen(urllib.request.Request(V + "/stt", data=body, headers={"Authorization": "Bearer " + tok(),
                               "Content-Type": "multipart/form-data; boundary=" + bd}), timeout=90)
    j = json.loads(r.read())
    return j, time.time() - t


S = ["Tell me about a project you are proud of.",
     "Hello, and thanks for joining. I will ask you a few questions about your background and this role. Take your time. Let's begin. Tell me about a project you are proud of.",
     "I built a REST API in Go with PostgreSQL for tracking expenses. I designed the tables, added an index on the user and date columns, and wrote unit tests for the handlers. Later I added a Dockerfile so it could run anywhere."]
rows = []
for rnd in range(3):
    for s in S:
        wav, wall, synth = tts(s)
        secs = (len(wav) - 44) / 48000  # 24 kHz 16-bit mono; close enough for the ratio
        j, sw = stt(wav)
        rows.append((rnd, len(s), round(secs, 1), round(wall, 2), synth, round(sw, 2), j["ms"], j["audio_s"]))
        print(f"round {rnd} {len(s):3d} chars: speech {j['audio_s']:5.1f} s made in {wall:.2f} s ({wall / max(j['audio_s'], .1):.2f}x), heard again in {sw:.2f} s ({sw / max(j['audio_s'], .1):.2f}x)", flush=True)
# two at once
res = []
def one():
    t = time.time(); tts(S[2]); res.append(time.time() - t)
th = [threading.Thread(target=one) for _ in range(2)]
[x.start() for x in th]; [x.join() for x in th]
print("two simultaneous long TTS requests finished after", [round(x, 2) for x in sorted(res)], "s")
with open(sys.argv[1], "w") as f:
    f.write("round,chars,audio_s,tts_wall_s,tts_synth_ms,stt_wall_s,stt_ms,stt_audio_s\n")
    for r in rows:
        f.write(",".join(map(str, r)) + "\n")
    f.write(f"concurrent_tts,{','.join(str(round(x, 2)) for x in sorted(res))}\n")
