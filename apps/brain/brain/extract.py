"""Reading the text of a resume file. Text based PDF and Word files only. Nothing is stored here: the Go API decides what is kept."""
from __future__ import annotations

import io
import re
import zipfile

MAX_BYTES = 5 * 1024 * 1024
MAX_PAGES = 8
MIN_CHARS = 200


class ExtractError(Exception):
    def __init__(self, code: str, message: str):
        super().__init__(message)
        self.code, self.message = code, message


def _tidy(text: str) -> str:
    text = text.replace("\x00", "").replace(" ", " ")
    text = re.sub(r"[ \t]+", " ", text)
    text = re.sub(r"\n{3,}", "\n\n", text)
    return "\n".join(line.strip() for line in text.splitlines()).strip()


def _pdf(data: bytes) -> tuple[str, int]:
    from pypdf import PdfReader
    from pypdf.errors import PdfReadError

    try:
        reader = PdfReader(io.BytesIO(data))
        if reader.is_encrypted:
            try:
                if not reader.decrypt(""):
                    raise ExtractError("protected", "This PDF is password protected. Remove the password and upload it again.")
            except ExtractError:
                raise
            except Exception as e:  # noqa: BLE001
                raise ExtractError("protected", "This PDF is password protected. Remove the password and upload it again.") from e
        pages = reader.pages[:MAX_PAGES]
        return "\n".join((p.extract_text() or "") for p in pages), len(reader.pages)
    except ExtractError:
        raise
    except (PdfReadError, ValueError, KeyError, OSError) as e:
        raise ExtractError("corrupt", "We could not open this PDF. Try saving it again, or paste your resume text.") from e


def _docx(data: bytes) -> tuple[str, int]:
    from docx import Document

    try:
        doc = Document(io.BytesIO(data))
    except (zipfile.BadZipFile, KeyError, ValueError) as e:
        raise ExtractError("corrupt", "We could not open this Word file. Try saving it again, or paste your resume text.") from e
    # Word draws list bullets itself, so they are not part of the text: put them back, the resume reader needs them
    parts = []
    for p in doc.paragraphs:
        listed = (p._p.pPr is not None and p._p.pPr.numPr is not None) or str(getattr(p.style, "name", "") or "").startswith("List")
        parts.append(f"• {p.text}" if listed and p.text.strip() else p.text)
    for t in doc.tables:
        for row in t.rows:
            seen = []
            for cell in row.cells:
                if cell.text not in seen:
                    seen.append(cell.text)
            parts.append("  ".join(seen))
    return "\n".join(parts), 0


def extract_resume(data: bytes) -> dict:
    if not data:
        raise ExtractError("empty", "The file is empty.")
    if len(data) > MAX_BYTES:
        raise ExtractError("too_big", "The file is larger than 5 MB.")
    warnings: list[str] = []
    if data[:5] == b"%PDF-":
        raw, pages = _pdf(data)
        if pages > MAX_PAGES:
            warnings.append(f"Only the first {MAX_PAGES} pages were read.")
    elif data[:2] == b"PK":
        raw, pages = _docx(data)
    else:
        raise ExtractError("type", "Upload a PDF or a Word (.docx) file.")
    text = _tidy(raw)
    if len(text) < MIN_CHARS:
        raise ExtractError("unreadable", "We found almost no text in this file. A scanned image cannot be read yet. Upload a text based PDF or a Word file, or paste your resume text.")
    return {"text": text[:20000], "pages": pages, "words": len(text.split()), "warnings": warnings}
