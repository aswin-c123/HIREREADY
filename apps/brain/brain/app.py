"""The brain's HTTP interface. Only the Go API calls it (shared secret), and it keeps no interview state:
every request carries what it needs, so the brain can crash and restart at any moment without losing an interview."""
from __future__ import annotations

import asyncio
import hmac
import json
from contextlib import asynccontextmanager
from typing import Any

from fastapi import Depends, FastAPI, File, Header, HTTPException, UploadFile
from fastapi.responses import JSONResponse, StreamingResponse
from pydantic import BaseModel, Field, field_validator

from .config import CFG
from .evaluate import evaluate
from .extract import MAX_BYTES, ExtractError, extract_resume
from .fake import FakeLLM
from .llm import LLM, LLMError
from .plan import build_plan_graph, make_plan
from .report import build_report
from .resume import api as resume_api
from .turn import build_turn_graph, run_turn


@asynccontextmanager
async def lifespan(app: FastAPI):
    llm = FakeLLM() if CFG.fake else LLM()
    app.state.llm = llm
    app.state.plan_graph = build_plan_graph(llm)
    app.state.turn_graph = build_turn_graph(llm)
    app.state.warm = False

    async def warm() -> None:
        app.state.warm = await llm.warm()

    task = asyncio.create_task(warm())
    yield
    task.cancel()
    await llm.aclose()


app = FastAPI(title="HireReady brain", lifespan=lifespan)


def authed(x_internal_key: str = Header(default="")) -> None:
    if CFG.secret and not hmac.compare_digest(x_internal_key.encode(), CFG.secret.encode()):
        raise HTTPException(401, "unauthorised")


class PlanReq(BaseModel):
    jd_text: str = Field(min_length=40, max_length=20000)
    resume_text: str = Field(min_length=100, max_length=20000)
    kind: str = Field(pattern="^(technical|hr|mixed)$")
    questions: int = Field(ge=5, le=20)
    level: str = Field(default="auto", pattern="^(auto|fresher|mid|senior)$")
    avoid: list[str] = Field(default=[], max_length=500)  # bank question ids this person was asked before

    @field_validator("avoid", mode="before")
    @classmethod
    def _no_null_avoid(cls, v: Any) -> Any:
        return v or []


class TopicIn(BaseModel):
    title: str = ""
    question: str
    kind: str
    key_points: list[str] = []
    follow_up: str = ""


class Msg(BaseModel):
    role: str
    text: str


class TurnReq(BaseModel):
    @field_validator("claims", "history", mode="before")
    @classmethod
    def _no_null(cls, v):
        return [] if v is None else v

    role: str = "the role"
    claims: list[str] = []
    topics: list[TopicIn]
    idx: int = Field(ge=0)
    current_question: str
    followups_used: int = 0
    clarifies_used: int = 0
    history: list[Msg] = []
    answer: str = Field(max_length=6000)
    elapsed_s: float = 0
    budget_s: float = 0


class EvalReq(BaseModel):
    question: str
    answer: str = Field(max_length=6000)
    key_points: list[str] = []
    kind: str = "jd"
    reference: dict | None = None
    answer_ms: int = 0


class ReportReq(BaseModel):
    topics: list[dict]
    turns: list[dict]
    requirements: list[dict] = []
    claims: list[str] = []
    minutes: float = 0
    planned_minutes: float = 0


app.include_router(resume_api.router, dependencies=[Depends(authed)])


@app.get("/health")
async def health() -> dict[str, Any]:
    llm = app.state.llm
    up = await llm.ping()
    return {"ok": up, "model": CFG.model, "fake": CFG.fake, "warm": app.state.warm, "level": llm.level, "degraded": llm.degraded, "last_error": llm.last_error}


@app.post("/extract", dependencies=[Depends(authed)])
async def extract(file: UploadFile = File(...)) -> JSONResponse:
    data = await file.read(MAX_BYTES + 1)
    try:
        return JSONResponse(await asyncio.to_thread(extract_resume, data))
    except ExtractError as e:
        return JSONResponse({"error": {"code": e.code, "message": e.message}}, status_code=422)


@app.post("/plan", dependencies=[Depends(authed)])
async def plan(req: PlanReq) -> JSONResponse:
    try:
        out = await asyncio.wait_for(make_plan(app.state.plan_graph, jd_text=req.jd_text, resume_text=req.resume_text, kind=req.kind, n=req.questions,
                                               level=req.level, avoid=req.avoid), timeout=180)
    except (asyncio.TimeoutError, LLMError) as e:
        return JSONResponse({"error": {"code": "brain_unavailable", "message": str(e)[:200] or "timeout"}}, status_code=503)
    return JSONResponse(out)


@app.post("/turn", dependencies=[Depends(authed)])
async def turn(req: TurnReq) -> StreamingResponse:
    if req.idx >= len(req.topics):
        raise HTTPException(422, "idx out of range")
    state = req.model_dump()
    state["history"] = [m for m in state["history"]]

    async def gen():
        try:
            async for ev in run_turn(app.state.turn_graph, state):
                yield json.dumps(ev) + "\n"
        except Exception as e:  # noqa: BLE001  the Go API turns this into a template question
            yield json.dumps({"type": "error", "message": str(e)[:200]}) + "\n"

    return StreamingResponse(gen(), media_type="application/x-ndjson", headers={"X-Accel-Buffering": "no", "Cache-Control": "no-cache"})


@app.post("/evaluate", dependencies=[Depends(authed)])
async def evaluate_answer(req: EvalReq) -> JSONResponse:
    out = await evaluate(app.state.llm, req.model_dump())
    return JSONResponse(out)


@app.post("/report", dependencies=[Depends(authed)])
async def report(req: ReportReq) -> JSONResponse:
    return JSONResponse(build_report(topics=req.topics, turns=req.turns, requirements=req.requirements, claims=req.claims,
                                     minutes=req.minutes, planned_minutes=req.planned_minutes))
