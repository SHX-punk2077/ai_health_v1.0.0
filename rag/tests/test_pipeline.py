"""流水线测试：元数据校验、载荷结构、内容变化可识别。"""

from __future__ import annotations

import pytest

from app.config import Settings
from app.services.pipeline import (
    analyze,
    build_import_payload,
    process_document,
    validate_meta,
)
from app.utils.errors import RagError
from app.utils.hashing import sha256_hex

SETTINGS = Settings(chunk_max_chars=300, chunk_overlap_chars=40)


def _meta(**overrides):
    base = dict(
        doc_key="who-hypertension-2024",
        title="高血压健康科普",
        category="慢性病",
        source_name="WHO",
        source_url="https://www.who.int/health-topics/hypertension",
        publisher="World Health Organization",
        license_text="CC BY-NC-SA 3.0 IGO",
        language="zh-CN",
        published_at="2024-05-01",
    )
    base.update(overrides)
    return validate_meta(**base)


def test_validate_meta_normalizes_and_builds_fetched_at() -> None:
    meta = _meta()
    assert meta.doc_key == "who-hypertension-2024"
    assert meta.fetched_at is not None
    assert meta.fetched_at.endswith("Z")


@pytest.mark.parametrize(
    "override",
    [
        {"doc_key": "bad key!"},
        {"source_url": "ftp://example.com/a"},
        {"published_at": "2024-13-01"},
        {"title": ""},
        {"license_text": "x" * 101},
    ],
)
def test_validate_meta_rejects_invalid_fields(override) -> None:
    with pytest.raises(RagError) as exc_info:
        _meta(**override)
    assert exc_info.value.code == "INVALID_PARAM"


def test_analyze_and_payload_are_consistent() -> None:
    text = ("高血压患者应减少钠盐摄入，每日食盐不超过 5 g。" * 30).encode()
    analysis = analyze("guide.txt", text, SETTINGS)
    meta = _meta()
    payload = build_import_payload(meta, analysis)

    assert payload["docKey"] == meta.doc_key
    assert payload["sourceType"] == "txt"
    assert payload["contentHash"] == analysis.cleaned.clean_hash
    assert payload["chunks"], "至少一个切片"
    for index, chunk in enumerate(payload["chunks"]):
        assert chunk["chunkIndex"] == index
        assert chunk["contentHash"] == sha256_hex(chunk["content"])
        assert chunk["tokenCount"] == len(chunk["content"])
        assert chunk["metadata"]["format"] == "txt"
        assert "path" not in chunk["metadata"]
    assert payload["fetchedAt"] == meta.fetched_at


def test_same_content_same_hash_and_changed_content_new_hash() -> None:
    first = analyze("guide.txt", ("每日 5 g 食盐。" * 20).encode(), SETTINGS)
    again = analyze("guide.txt", ("每日 5 g 食盐。" * 20).encode(), SETTINGS)
    changed = analyze("guide.txt", ("每日 6 g 食盐。" * 20).encode(), SETTINGS)
    assert first.cleaned.clean_hash == again.cleaned.clean_hash
    assert first.cleaned.clean_hash != changed.cleaned.clean_hash
    assert [c.content_hash for c in first.chunks] == [c.content_hash for c in again.chunks]


class _FakeClient:
    def __init__(self, result: dict[str, object]) -> None:
        self.result = result
        self.payload: dict[str, object] | None = None

    def import_document(self, payload: dict[str, object]) -> dict[str, object]:
        self.payload = payload
        return self.result


def test_process_document_calls_go_and_returns_trace_fields() -> None:
    client = _FakeClient(
        {
            "documentId": "42",
            "version": 2,
            "createdNewVersion": True,
            "chunkCount": 2,
        }
    )
    result = process_document(
        filename="guide.md",
        data=("# 标题\n\n" + "正文内容。" * 50).encode(),
        meta=_meta(),
        settings=SETTINGS,
        client=client,
    )
    assert client.payload is not None
    assert result["documentKey"] == "who-hypertension-2024"
    assert result["documentId"] == "42"
    assert result["version"] == 2
    assert result["cleanContentHash"] == client.payload["contentHash"]
    assert result["rawContentHash"] != result["cleanContentHash"]
    assert result["chunkStrategy"]["unit"] == "unicode-code-point"
    assert result["tokenCountMethod"] == "chars-estimate"
    assert result["parser"] == "markdown-atx-v1"


def test_analyze_rejects_document_over_chunk_limit() -> None:
    with pytest.raises(RagError) as exc_info:
        analyze(
            "big.txt",
            ("段落。" * 500).encode(),
            Settings(chunk_max_chars=200, chunk_overlap_chars=0, max_chunks=2),
        )
    assert exc_info.value.code == "INVALID_PARAM"
