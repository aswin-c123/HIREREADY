import os
os.environ["VOICE_FAKE"] = "1"
os.environ["API_JWT_SECRET"] = "test-secret"
import time
import jwt
import pytest
from fastapi.testclient import TestClient
from voice.app import app


def tok(secret="test-secret", exp=3600, alg="HS256", aud="hireready-api"):
    claims = {"sub": "u1", "iss": "hireready-web", "aud": aud, "exp": int(time.time()) + exp}
    return {"Authorization": "Bearer " + jwt.encode(claims, secret, algorithm=alg)}


@pytest.fixture
def c():
    with TestClient(app) as c:
        for _ in range(50):
            if c.get("/health").json()["ok"]:
                break
            time.sleep(0.05)
        yield c


def test_health_open(c):
    assert c.get("/health").json()["fake"] is True


def test_needs_token(c):
    assert c.post("/tts", json={"text": "hi"}).status_code == 401
    assert c.post("/tts", json={"text": "hi"}, headers=tok("wrong")).status_code == 401
    assert c.post("/tts", json={"text": "hi"}, headers=tok(exp=-10)).status_code == 401
    assert c.post("/tts", json={"text": "hi"}, headers=tok(aud="someone-else")).status_code == 401


def test_tts_ok_and_limits(c):
    r = c.post("/tts", json={"text": "Hello there."}, headers=tok())
    assert r.status_code == 200 and r.content[:4] == b"RIFF"
    assert c.post("/tts", json={"text": "   "}, headers=tok()).status_code == 400
    assert c.post("/tts", json={"text": "x" * 600}, headers=tok()).status_code == 413


def test_stt_ok_and_limits(c):
    r = c.post("/stt", files={"file": ("a.webm", b"x" * 1000)}, headers=tok())
    assert r.status_code == 200 and "hash map" in r.json()["text"]
    assert c.post("/stt", files={"file": ("a.webm", b"x" * 10)}, headers=tok()).json()["text"] == ""
    assert c.post("/stt", files={"file": ("a.webm", b"x" * (7 * 1024 * 1024))}, headers=tok()).status_code == 413


from voice.transcript import clean_text, keep_segment


def test_noise_phrases_are_dropped():
    for junk in ["Thank you.", "you", "Thanks for watching!", "Okay.", "Bye.", "  "]:
        assert clean_text(junk) == "", junk


def test_a_loop_is_dropped():
    assert clean_text(" ".join(["Okay."] * 27)) == ""
    assert clean_text("Thank you. Thank you. Thank you.") == ""


def test_a_repeated_sentence_inside_an_answer_collapses():
    out = clean_text("I used a hash map. I used a hash map. I used a hash map because lookups are fast. Lookups are constant time.")
    assert out.count("I used a hash map.") == 1 and "because lookups are fast" in out


def test_real_answers_pass_unchanged():
    t = "I would use a hash map because lookups take constant time on average."
    assert clean_text(t) == t
    assert clean_text("Okay, so first I would clarify the input size.") == "Okay, so first I would clarify the input size."
    assert clean_text("The the the the cache is warm.") == "The cache is warm."


def test_unsure_segments_are_dropped():
    assert keep_segment(0.1, -0.3, 1.2)
    assert not keep_segment(0.9, -1.5, 1.2)   # probably silence, poor guess
    assert not keep_segment(0.1, -0.3, 3.0)   # a loop
    assert keep_segment(0.9, -0.3, 1.2)       # quiet but the engine is sure of its words
