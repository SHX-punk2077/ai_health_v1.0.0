"""解析器测试：TXT / Markdown / PDF 正常与异常路径。"""

from __future__ import annotations

from io import BytesIO

import pytest
from pypdf import PdfWriter

from app.config import Settings
from app.parsers.base import detect_format, parse_document
from app.utils.errors import RagError
from tests.conftest import build_pdf

SETTINGS = Settings()


def _code(exc_info: pytest.ExceptionInfo[RagError]) -> str:
    return exc_info.value.code


def test_detect_format_txt_and_md() -> None:
    assert detect_format("a.txt", "正文".encode()) == "txt"
    assert detect_format("a.MD", "# 标题".encode()) == "md"
    assert detect_format("dir\\a.pdf", build_pdf(["text"])) == "pdf"


def test_txt_parses_paragraphs_and_bom() -> None:
    data = "\ufeff第一段 500 mg。\r\n\r\n第二段：每日 3 次。\r\n".encode("utf-8")
    parsed = parse_document("guide.txt", data, SETTINGS)
    assert parsed.source_format == "txt"
    assert parsed.parser == "utf8-text-v1"
    assert len(parsed.blocks) == 2
    assert parsed.blocks[0].text.startswith("第一段 500 mg。")
    assert parsed.blocks[1].text == "第二段：每日 3 次。"
    assert all(block.page_no is None for block in parsed.blocks)


def test_txt_rejects_empty_file() -> None:
    with pytest.raises(RagError) as exc_info:
        parse_document("a.txt", b"", SETTINGS)
    assert _code(exc_info) == "EMPTY_FILE"


def test_txt_rejects_invalid_utf8() -> None:
    with pytest.raises(RagError) as exc_info:
        parse_document("a.txt", b"\xff\xfe\x00bad", SETTINGS)
    assert _code(exc_info) == "INVALID_TEXT_ENCODING"


def test_txt_rejects_nul_bytes() -> None:
    with pytest.raises(RagError) as exc_info:
        parse_document("a.txt", b"abc\x00def", SETTINGS)
    assert _code(exc_info) == "INVALID_TEXT_ENCODING"


def test_txt_rejects_whitespace_only() -> None:
    with pytest.raises(RagError) as exc_info:
        parse_document("a.txt", b" \n\n \t\n", SETTINGS)
    assert _code(exc_info) == "NO_CONTENT"


def test_markdown_keeps_heading_path() -> None:
    data = (
        "# 高血压\n\n"
        "## 概述\n\n"
        "高血压是以血压升高为主要表现的临床综合征。\n\n"
        "## 用药\n\n"
        "常用 5 mg，每日 1 次。\n"
    ).encode()
    parsed = parse_document("a.md", data, SETTINGS)
    assert parsed.source_format == "md"
    assert parsed.parser == "markdown-atx-v1"
    assert len(parsed.blocks) == 2
    first, second = parsed.blocks
    assert first.heading_path == ("高血压", "概述")
    assert first.text.startswith("## 概述")
    assert "高血压是以血压升高" in first.text
    assert second.heading_path == ("高血压", "用药")
    assert second.text.startswith("## 用药")


def test_markdown_without_body_reports_no_content() -> None:
    with pytest.raises(RagError) as exc_info:
        parse_document("a.md", b"\n\n", SETTINGS)
    assert _code(exc_info) == "NO_CONTENT"


def test_unsupported_extension_rejected() -> None:
    with pytest.raises(RagError) as exc_info:
        parse_document("a.docx", b"PK\x03\x04", SETTINGS)
    assert _code(exc_info) == "UNSUPPORTED_FORMAT"


def test_pdf_extension_with_non_pdf_content_rejected() -> None:
    with pytest.raises(RagError) as exc_info:
        parse_document("a.pdf", b"not a pdf", SETTINGS)
    assert _code(exc_info) == "PDF_PARSE_FAILED"


def test_pdf_parses_pages_and_page_numbers() -> None:
    data = build_pdf(["Blood pressure 120/80 mmHg", "Follow up after 3 days"])
    parsed = parse_document("a.pdf", data, SETTINGS)
    assert parsed.source_format == "pdf"
    assert parsed.page_count == 2
    assert [block.page_no for block in parsed.blocks] == [1, 2]
    assert "120/80 mmHg" in parsed.blocks[0].text
    assert "Follow up" in parsed.blocks[1].text


def test_pdf_without_text_reports_scan_hint() -> None:
    with pytest.raises(RagError) as exc_info:
        parse_document("scan.pdf", build_pdf([""]), SETTINGS)
    assert _code(exc_info) == "PDF_NO_TEXT"


def test_encrypted_pdf_without_password_rejected() -> None:
    writer = PdfWriter(clone_from=BytesIO(build_pdf(["secret"])))
    writer.encrypt("owner-secret")
    buffer = BytesIO()
    writer.write(buffer)
    with pytest.raises(RagError) as exc_info:
        parse_document("secret.pdf", buffer.getvalue(), SETTINGS)
    assert _code(exc_info) == "PDF_PARSE_FAILED"
