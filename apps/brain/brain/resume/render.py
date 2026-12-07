"""The new resume as a file. One column, standard headings and real text, which screening software reads in order."""
from __future__ import annotations

import io
from xml.sax.saxutils import escape

from docx import Document
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.shared import Mm, Pt, RGBColor
from reportlab.lib.pagesizes import A4
from reportlab.lib.styles import ParagraphStyle
from reportlab.lib.units import mm
from reportlab.pdfbase import pdfmetrics
from reportlab.pdfbase.ttfonts import TTFont
from reportlab.platypus import HRFlowable, KeepTogether, Paragraph, SimpleDocTemplate

# characters the embedded PDF font has no glyph for
_SWAP = {"₹": "Rs. ", "→": "->", "←": "<-", "≥": ">=", "≤": "<=", "✓": "", "★": "*", " ": " ", "‑": "-"}


def _clean(text: str) -> str:
    return "".join(_SWAP.get(c, c) for c in text if c >= " " and not ("\ue000" <= c <= "\uf8ff"))


def _blocks(doc: dict):
    """(kind, text) in reading order. Both formats are written from this one list, so they always match."""
    yield "name", doc.get("name", "")
    for line in doc.get("contact", []):
        yield "contact", line
    for s in doc.get("sections", []):
        yield "heading", s["title"]
        if s["key"] == "summary":
            yield "text", s["text"]
        for g in s.get("groups", []):
            yield "group", (f"{g['label']}: " if g["label"] else "") + ", ".join(g["items"])
        for e in s.get("entries", []):
            for i, h in enumerate(e["head"]):
                yield ("entry" if i == 0 else "text"), h
            for b in e["bullets"]:
                yield "bullet", b["text"]


def to_docx(doc: dict) -> bytes:
    d = Document()
    sec = d.sections[0]
    sec.page_height, sec.page_width = Mm(297), Mm(210)
    sec.left_margin = sec.right_margin = Mm(18)
    sec.top_margin = sec.bottom_margin = Mm(15)
    base = d.styles["Normal"]
    base.font.name, base.font.size = "Calibri", Pt(10.5)
    base.paragraph_format.space_after = Pt(2)
    for name, size, before in (("Title", 18, 0), ("Heading 1", 12, 8)):
        st = d.styles[name]
        st.font.name, st.font.size, st.font.bold = "Calibri", Pt(size), True
        st.font.color.rgb = RGBColor(0x11, 0x11, 0x11)
        st.paragraph_format.space_before, st.paragraph_format.space_after = Pt(before), Pt(3)
    for kind, text in _blocks(doc):
        text = "".join(c for c in text if c >= " ")
        if kind == "name":
            d.add_paragraph(text, style="Title").alignment = WD_ALIGN_PARAGRAPH.LEFT
        elif kind == "heading":
            d.add_paragraph(text, style="Heading 1")
        elif kind == "bullet":
            d.add_paragraph(text, style="List Bullet").paragraph_format.space_after = Pt(1)
        elif kind == "entry":
            p = d.add_paragraph()
            p.paragraph_format.space_before = Pt(3)
            p.add_run(text).bold = True
        elif kind == "group" and ": " in text:
            label, items = text.split(": ", 1)
            p = d.add_paragraph()
            p.add_run(label + ": ").bold = True
            p.add_run(items)
        else:
            d.add_paragraph(text)
    out = io.BytesIO()
    d.save(out)
    return out.getvalue()


def _fonts() -> None:
    if "Body" not in pdfmetrics.getRegisteredFontNames():
        pdfmetrics.registerFont(TTFont("Body", "Vera.ttf"))  # ships with ReportLab, free licence, embedded in the file
        pdfmetrics.registerFont(TTFont("Body-Bold", "VeraBd.ttf"))
        pdfmetrics.registerFontFamily("Body", normal="Body", bold="Body-Bold", italic="Body", boldItalic="Body-Bold")


def to_pdf(doc: dict) -> bytes:
    _fonts()
    body = ParagraphStyle("body", fontName="Body", fontSize=9.2, leading=12.4, spaceAfter=1.5)
    styles = {
        "name": ParagraphStyle("name", parent=body, fontName="Body-Bold", fontSize=17, leading=21, spaceAfter=2),
        "contact": body, "text": body, "group": body,
        "heading": ParagraphStyle("heading", parent=body, fontName="Body-Bold", fontSize=11, leading=14, spaceBefore=7, spaceAfter=1),
        "entry": ParagraphStyle("entry", parent=body, fontName="Body-Bold", spaceBefore=3),
        "bullet": ParagraphStyle("bullet", parent=body, leftIndent=10, bulletIndent=1, bulletFontName="Body", bulletFontSize=9.2),
    }
    story: list = []
    heading: list = []
    for kind, text in _blocks(doc):
        t = escape(_clean(text))
        if kind == "heading":
            heading = [Paragraph(t, styles["heading"]), HRFlowable(width="100%", thickness=0.6, color="#555555", spaceAfter=3)]
            continue
        if kind == "group" and ": " in t:
            label, items = t.split(": ", 1)
            t = f"<b>{label}:</b> {items}"
        p = Paragraph(t, styles[kind], bulletText="•" if kind == "bullet" else None)
        if heading:  # a heading never sits alone at the foot of a page
            story.append(KeepTogether([*heading, p]))
            heading = []
        else:
            story.append(p)
    out = io.BytesIO()
    SimpleDocTemplate(out, pagesize=A4, leftMargin=16 * mm, rightMargin=16 * mm, topMargin=13 * mm, bottomMargin=13 * mm,
                      title=f"{_clean(doc.get('name', ''))} resume").build(story)
    return out.getvalue()
