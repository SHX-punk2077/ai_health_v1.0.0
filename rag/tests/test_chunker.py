"""规则分块测试：边界、重叠、顺序、Hash 与元数据。"""

from __future__ import annotations

import pytest

from app.chunkers.chunker import chunk_document
from app.cleaners.cleaner import clean_document
from app.models.document import ParsedBlock, ParsedDocument
from app.utils.errors import RagError
from app.utils.hashing import sha256_hex


def _cleaned(text: str, *, heading: tuple[str, ...] = (), page_no: int | None = None):
    parsed = ParsedDocument(
        blocks=[ParsedBlock(text=text, heading_path=heading, page_no=page_no, order=0)],
        source_format="txt",
        parser="utf8-text-v1",
    )
    return clean_document(parsed)


def test_long_chinese_paragraph_is_split_within_max_chars() -> None:
    text = "".join(chr(0x4E00 + i) for i in range(600))
    cleaned = _cleaned(text)
    chunks = chunk_document(
        cleaned, max_chars=200, overlap_chars=40, source_format="txt", parser="utf8-text-v1"
    )
    assert len(chunks) >= 3
    assert all(len(chunk.content) <= 200 for chunk in chunks)
    assert [chunk.chunk_index for chunk in chunks] == list(range(len(chunks)))
    # 首片是原文连续子串，保证可追溯
    assert chunks[0].content == text[: len(chunks[0].content)]


def test_overlap_between_adjacent_chunks() -> None:
    text = "".join(chr(0x4E00 + i) for i in range(300))
    cleaned = _cleaned(text)
    chunks = chunk_document(
        cleaned, max_chars=100, overlap_chars=20, source_format="txt", parser="utf8-text-v1"
    )
    assert len(chunks) >= 3
    assert chunks[0].content == text[:100]
    assert chunks[1].content == text[80:180]
    assert len(chunks[0].content) + len(chunks[0].content) <= 200  # 参数确实生效


def test_repeated_paragraph_text_is_not_deduplicated() -> None:
    text = "段落。" * 500
    cleaned = _cleaned(text)
    chunks = chunk_document(
        cleaned, max_chars=200, overlap_chars=0, source_format="txt", parser="utf8-text-v1"
    )
    assert len(chunks) == 8
    assert "".join(chunk.content for chunk in chunks) == text


def test_sentence_boundary_preferred_over_hard_cut() -> None:
    text = "甲" * 70 + "。" + "乙" * 100
    cleaned = _cleaned(text)
    chunks = chunk_document(
        cleaned, max_chars=100, overlap_chars=0, source_format="txt", parser="utf8-text-v1"
    )
    assert chunks[0].content.endswith("。")
    assert len(chunks[0].content) == 71


def test_tail_shorter_than_overlap_does_not_cascade() -> None:
    text = "甲" * 150
    cleaned = _cleaned(text)
    chunks = chunk_document(
        cleaned, max_chars=100, overlap_chars=20, source_format="txt", parser="utf8-text-v1"
    )
    assert len(chunks) == 2
    assert chunks[0].content == text[:100]
    assert chunks[1].content == text[80:]


def test_heading_path_and_page_no_propagated() -> None:
    parsed = ParsedDocument(
        blocks=[
            ParsedBlock(
                text="第一节内容。" * 10,
                heading_path=("指南", "用药"),
                page_no=2,
                order=0,
            ),
            ParsedBlock(
                text="第二节内容。" * 10,
                heading_path=("指南", "随访"),
                page_no=3,
                order=1,
            ),
        ],
        source_format="pdf",
        parser="pypdf-5.1.0",
        page_count=3,
    )
    cleaned = clean_document(parsed)
    chunks = chunk_document(
        cleaned, max_chars=200, overlap_chars=20, source_format="pdf", parser="pypdf-5.1.0"
    )
    assert {chunk.heading_path for chunk in chunks} == {"指南 > 用药", "指南 > 随访"}
    assert {chunk.page_no for chunk in chunks} == {2, 3}
    for chunk in chunks:
        assert chunk.metadata["format"] == "pdf"
        assert chunk.metadata["chunker"] == "rule-v1"
        assert chunk.metadata["tokenCountMethod"] == "chars"
        assert chunk.token_count == len(chunk.content)


def test_chunk_hash_and_order_are_stable() -> None:
    text = "高血压患者应低盐饮食。" * 40
    cleaned = _cleaned(text)
    first = chunk_document(
        cleaned, max_chars=300, overlap_chars=50, source_format="txt", parser="utf8-text-v1"
    )
    second = chunk_document(
        cleaned, max_chars=300, overlap_chars=50, source_format="txt", parser="utf8-text-v1"
    )
    assert [c.content for c in first] == [c.content for c in second]
    assert [c.content_hash for c in first] == [c.content_hash for c in second]
    for chunk in first:
        assert chunk.content_hash == sha256_hex(chunk.content)


def test_blank_block_yields_no_chunks_and_invalid_max_rejected() -> None:
    cleaned = _cleaned("占位")
    cleaned.blocks[0] = ParsedBlock(text="   ", order=0)
    assert (
        chunk_document(
            cleaned, max_chars=200, overlap_chars=0, source_format="txt", parser="utf8-text-v1"
        )
        == []
    )
    with pytest.raises(RagError) as exc_info:
        chunk_document(
            cleaned, max_chars=0, overlap_chars=0, source_format="txt", parser="utf8-text-v1"
        )
    assert exc_info.value.code == "INTERNAL_ERROR"
