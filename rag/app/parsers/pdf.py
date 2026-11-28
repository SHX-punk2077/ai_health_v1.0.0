"""PDF 解析：pypdf 逐页提取文本并保留页码。

- 加密 PDF：如果没有空密码，报告 PDF_PARSE_FAILED；
- 所有页都没有可提取文本：报告 PDF_NO_TEXT（扫描件，当前版本无 OCR）；
- 不做 OCR，不伪造文本。
"""

from __future__ import annotations

from io import BytesIO

from pypdf import PdfReader
from pypdf.errors import PdfReadError

from app.models.document import ParsedBlock, ParsedDocument
from app.parsers.text import split_paragraphs
from app.utils.errors import empty_file, pdf_no_text, pdf_parse_failed


def parse_pdf(data: bytes) -> ParsedDocument:
    if not data:
        raise empty_file()
    try:
        reader = PdfReader(BytesIO(data))
    except (PdfReadError, ValueError, KeyError) as exc:
        raise pdf_parse_failed(f"reader init: {type(exc).__name__}") from exc

    if reader.is_encrypted:
        try:
            if not reader.decrypt(""):
                raise pdf_parse_failed("encrypted pdf requires password")
        except PdfReadError as exc:
            raise pdf_parse_failed("decrypt failed") from exc

    blocks: list[ParsedBlock] = []
    page_count = len(reader.pages)
    for page_no, page in enumerate(reader.pages, start=1):
        try:
            raw = page.extract_text() or ""
        except Exception as exc:  # pypdf 对损坏页面可能抛任何异常
            raise pdf_parse_failed(f"page {page_no}: {type(exc).__name__}") from exc
        text = raw.replace("\r\n", "\n").replace("\r", "\n")
        for paragraph in split_paragraphs(text):
            blocks.append(ParsedBlock(text=paragraph, page_no=page_no, order=len(blocks)))

    if not blocks:
        raise pdf_no_text(f"pages={page_count}")
    return ParsedDocument(
        blocks=blocks,
        source_format="pdf",
        parser="pypdf-5.1.0",
        page_count=page_count,
    )
