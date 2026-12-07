"""Speech for the mock interview: turns an answer into text and the interviewer's words into audio.
Stateless. The browser calls it with the same signed token it uses for the API, so only a signed-in user can."""
from __future__ import annotations

import asyncio
import re
import time
from contextlib import asynccontextmanager

import jwt
from fastapi import Depends, FastAPI, File, Form, Header, HTTPException, UploadFile
from fastapi.responses import JSONResponse, Response
from pydantic import BaseModel

from .config import CFG
from .engines import Engines, FakeEngines


@asynccontextmanager
async def lifespan(app: FastAPI):
    app.state.eng = None
    app.state.err = ""
    # one worker each: speech to text and text to speech must not fight each other, or the interviewer is slow
    app.state.stt_lock = asyncio.Semaphore(1)
    app.state.tts_lock = asyncio.Semaphore(1)

    async def load() -> None:
        try:
            app.state.eng = FakeEngines() if CFG.fake else await asyncio.to_thread(Engines)
        except Exception as e:  # noqa: BLE001 - reported by /health
            app.state.err = str(e)[:200]

    task = asyncio.create_task(load())
    yield
    task.cancel()


app = FastAPI(lifespan=lifespan, title="HireReady voice")


def who(authorization: str | None = Header(default=None)) -> str:
    if not CFG.secret:
        raise HTTPException(503, "not configured")
    if not authorization or not authorization.startswith("Bearer "):
        raise HTTPException(401, "unauthenticated")
    try:
        claims = jwt.decode(authorization[7:], CFG.secret, algorithms=["HS256"], audience="hireready-api", issuer="hireready-web",
                            options={"require": ["exp", "sub"]})
    except jwt.PyJWTError:
        raise HTTPException(401, "unauthenticated") from None
    return str(claims.get("sub", ""))


@app.exception_handler(HTTPException)
async def _http(_, e: HTTPException):
    return JSONResponse({"error": {"code": str(e.status_code), "message": str(e.detail)}}, status_code=e.status_code)


@app.get("/health")
async def health():
    eng = app.state.eng
    return {"ok": eng is not None, "stt": CFG.stt_model, "fake": bool(eng and eng.fake), "error": app.state.err}


def _engine():
    if app.state.eng is None:
        raise HTTPException(503, "The speech service is still starting")
    return app.state.eng


@app.post("/stt")
async def stt(file: UploadFile = File(...), hint: str = Form(""), _: str = Depends(who)):
    eng = _engine()
    raw = await file.read(CFG.max_audio_bytes + 1)
    if len(raw) > CFG.max_audio_bytes:
        raise HTTPException(413, "That recording is too long")
    if len(raw) < 200:
        return {"text": "", "ms": 0, "audio_s": 0}
    # words from the job and the resume, so names like Postgres or Kubernetes are heard right. Only plain words are kept.
    hint = " ".join(re.findall(r"[A-Za-z0-9+#.'-]{2,30}", hint))[:300]
    async with app.state.stt_lock:
        try:
            secs = await asyncio.to_thread(eng.duration, raw)
            if secs > CFG.max_audio_seconds:
                raise HTTPException(413, "That recording is too long")
            text, took = await asyncio.wait_for(asyncio.to_thread(eng.transcribe, raw, hint), 60)
        except HTTPException:
            raise
        except Exception:  # noqa: BLE001
            raise HTTPException(422, "Could not read that audio") from None
    return {"text": text, "ms": round(took * 1000), "audio_s": round(secs, 1)}


class SayIn(BaseModel):
    text: str


@app.post("/tts")
async def tts(body: SayIn, _: str = Depends(who)):
    eng = _engine()
    text = re.sub(r"\s+", " ", body.text).strip()
    if not text:
        raise HTTPException(400, "Nothing to say")
    if len(text) > CFG.max_text_chars:
        raise HTTPException(413, "That is too long to say in one go")
    t = time.perf_counter()
    async with app.state.tts_lock:
        try:
            wav = await asyncio.wait_for(asyncio.to_thread(eng.speak, text), 30)
        except Exception:  # noqa: BLE001
            raise HTTPException(502, "Could not make the speech") from None
    return Response(wav, media_type="audio/wav", headers={"X-Synth-Ms": str(round((time.perf_counter() - t) * 1000))})
