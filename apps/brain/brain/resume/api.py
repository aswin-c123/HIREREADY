"""The resume review over HTTP. Like the rest of the brain it keeps nothing: the Go API sends what each step needs.

Only /resume/write may use the model. Reading, scoring, previewing and writing the file work with Ollama switched off.
"""
from __future__ import annotations

import asyncio

from fastapi import APIRouter, File, Request, UploadFile
from fastapi.responses import JSONResponse, Response
from pydantic import BaseModel, Field

from ..extract import MAX_BYTES, ExtractError, extract_resume
from . import keywords, render, score, suggest
from .parse import doc_lines, lost_words, parse

router = APIRouter(prefix="/resume")


def _problem(code: str, message: str) -> JSONResponse:
    return JSONResponse({"error": {"code": code, "message": message}}, status_code=422)


def _read(text: str) -> dict:
    doc = parse(text)
    return {"text": text, "doc": doc, "lost": len(lost_words(text, doc))}


@router.post("/read")
async def read(file: UploadFile = File(...)) -> Response:
    data = await file.read(MAX_BYTES + 1)

    def work() -> dict:
        got = extract_resume(data)
        return {**got, **_read(got["text"]), "mime": "application/pdf" if data[:5] == b"%PDF-" else
                "application/vnd.openxmlformats-officedocument.wordprocessingml.document"}

    try:
        return JSONResponse(await asyncio.to_thread(work))
    except ExtractError as e:
        return _problem(e.code, e.message)


class TextReq(BaseModel):
    text: str = Field(min_length=200, max_length=20000)


@router.post("/parse")
def from_text(req: TextReq) -> Response:
    return JSONResponse(_read(req.text.strip()))


class AnalyzeReq(BaseModel):
    doc: dict
    jd_text: str = Field(min_length=40, max_length=20000)
    title: str = Field(default="", max_length=120)


def role_of(title: str, jd_text: str) -> str:
    if title.strip():
        return title.strip()
    first = next((ln.strip(" #*:-") for ln in jd_text.splitlines() if ln.strip()), "")
    return first if 0 < len(first.split()) <= 8 and not first.endswith(".") else "Software Engineer"


@router.post("/analyze")
def analyze(req: AnalyzeReq) -> Response:
    role = role_of(req.title, req.jd_text)
    wanted = keywords.job_keywords(req.jd_text, role)
    if not any(k["category"] != keywords.SOFT for k in wanted):
        return _problem("no_skills", "We found no skills we know in this job description. Paste the full text, with its requirements.")
    result = score.score(req.doc, wanted, role)
    items = suggest.static_suggestions(req.doc, wanted, role)
    return JSONResponse({"role": role, "keywords": wanted, "score": result, "advice": score.advice(req.doc, result), "suggestions": items,
                         "units": suggest.units(req.doc), "ceiling": suggest.ceiling(req.doc, wanted, role, items)})


class WriteReq(BaseModel):
    doc: dict
    keywords: list[dict]
    role: str = Field(max_length=120)
    unit: str = Field(max_length=40)


@router.post("/write")
async def write(req: WriteReq, request: Request) -> Response:
    return JSONResponse(await suggest.write_unit(request.app.state.llm, req.unit, req.doc, req.keywords, req.role))


class PreviewReq(BaseModel):
    doc: dict
    keywords: list[dict]
    role: str = Field(max_length=120)
    suggestions: list[dict] = []
    choices: dict = {}


@router.post("/preview")
def preview(req: PreviewReq) -> Response:
    out = suggest.preview(req.doc, req.keywords, req.role, req.suggestions, req.choices)
    # "text" is the new resume as plain text, for starting a mock interview with it
    return JSONResponse({**out, "text": "\n".join(doc_lines(out["doc"])), "ceiling": suggest.ceiling(req.doc, req.keywords, req.role, req.suggestions)})


class RenderReq(BaseModel):
    doc: dict
    format: str = Field(pattern="^(pdf|docx)$")


@router.post("/render")
def make_file(req: RenderReq) -> Response:
    data = render.to_pdf(req.doc) if req.format == "pdf" else render.to_docx(req.doc)
    return Response(data, media_type="application/octet-stream")
