"""文档处理流水线：解析 → 清洗 → 分块 → 组装导入载荷 → 调用 Go。"""

from __future__ import annotations

import re
from dataclasses import dataclass
from datetime import date, datetime, timezone
from typing import Any

from app.chunkers.chunker import chunk_document
from app.cleaners.cleaner import clean_document
from app.clients.go_client import GoKnowledgeClient
from app.config import Settings
from app.models.document import Chunk, CleanedDocument, ParsedDocument
from app.parsers.base import parse_document
from app.utils.errors import invalid_param, no_content
from app.utils.hashing import is_sha256_hex

_DOC_KEY = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._-]{1,127}$")
_HTTP_URL = re.compile(r"^https?://[^\s]+$")
_SUPPORTED_SOURCE_TYPES = ("txt", "md", "pdf")


@dataclass
class Analysis:
    parsed: ParsedDocument
    cleaned: CleanedDocument
    chunks: list[Chunk]


@dataclass
class DocumentMeta:
    doc_key: str
    title: str
    category: str
    source_name: str
    source_url: str
    publisher: str
    license: str
    language: str = "zh-CN"
    published_at: str | None = None
    fetched_at: str | None = None


def _require_text(value: str | None, field: str, max_len: int) -> str:
    text = (value or "").strip()
    if not text:
        raise invalid_param(f"缺少必填字段：{field}")
    if len(text) > max_len:
        raise invalid_param(f"字段 {field} 超长（上限 {max_len} 字符）")
    return text


def validate_meta(
    *,
    doc_key: str | None,
    title: str | None,
    category: str | None,
    source_name: str | None,
    source_url: str | None,
    publisher: str | None,
    license_text: str | None,
    language: str | None,
    published_at: str | None,
) -> DocumentMeta:
    key = _require_text(doc_key, "doc_key", 128)
    if not _DOC_KEY.match(key):
        raise invalid_param("doc_key 只允许字母、数字、点、下划线、连字符，且不少于 2 位")
    url = _require_text(source_url, "source_url", 1000)
    if not _HTTP_URL.match(url):
        raise invalid_param("source_url 必须是 http(s) 地址")
    if published_at:
        try:
            date.fromisoformat(published_at)
        except ValueError as exc:
            raise invalid_param("published_at 必须是 YYYY-MM-DD") from exc
    return DocumentMeta(
        doc_key=key,
        title=_require_text(title, "title", 255),
        category=_require_text(category, "category", 50),
        source_name=_require_text(source_name, "source_name", 200),
        source_url=url,
        publisher=_require_text(publisher, "publisher", 200),
        license=_require_text(license_text, "license", 100),
        language=_require_text(language or "zh-CN", "language", 20),
        published_at=published_at or None,
        fetched_at=datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
    )


def analyze(filename: str, data: bytes, settings: Settings) -> Analysis:
    parsed = parse_document(filename, data, settings)
    cleaned = clean_document(parsed)
    chunks = chunk_document(
        cleaned,
        max_chars=settings.chunk_max_chars,
        overlap_chars=settings.chunk_overlap_chars,
        source_format=parsed.source_format,
        parser=parsed.parser,
    )
    if not chunks:
        raise no_content("分块后没有有效切片")
    if len(chunks) > settings.max_chunks:
        raise invalid_param(
            f"切片数量超过上限（{len(chunks)} > {settings.max_chunks}），请拆分文档后再导入"
        )
    return Analysis(parsed=parsed, cleaned=cleaned, chunks=chunks)


def build_import_payload(meta: DocumentMeta, analysis: Analysis) -> dict[str, Any]:
    chunks: list[dict[str, Any]] = []
    for chunk in analysis.chunks:
        if not chunk.content.strip():
            raise no_content("出现空切片")
        if not is_sha256_hex(chunk.content_hash):
            raise invalid_param("切片 content_hash 不合法")
        chunks.append(
            {
                "chunkIndex": chunk.chunk_index,
                "content": chunk.content,
                "contentHash": chunk.content_hash,
                "tokenCount": chunk.token_count,
                "headingPath": chunk.heading_path,
                "pageNo": chunk.page_no,
                "metadata": chunk.metadata,
            }
        )
    payload: dict[str, Any] = {
        "docKey": meta.doc_key,
        "title": meta.title,
        "category": meta.category,
        "sourceType": analysis.parsed.source_format,
        "sourceName": meta.source_name,
        "sourceUrl": meta.source_url,
        "publisher": meta.publisher,
        "license": meta.license,
        "language": meta.language,
        "contentHash": analysis.cleaned.clean_hash,
        "chunks": chunks,
    }
    if meta.published_at:
        payload["publishedAt"] = meta.published_at
    if meta.fetched_at:
        payload["fetchedAt"] = meta.fetched_at
    return payload


def process_document(
    *,
    filename: str,
    data: bytes,
    meta: DocumentMeta,
    settings: Settings,
    client: GoKnowledgeClient,
) -> dict[str, Any]:
    analysis = analyze(filename, data, settings)
    payload = build_import_payload(meta, analysis)
    result = client.import_document(payload)
    return {
        "documentKey": meta.doc_key,
        "documentId": result.get("documentId"),
        "version": result.get("version"),
        "createdNewVersion": result.get("createdNewVersion"),
        "chunkCount": result.get("chunkCount"),
        "documentContentHash": payload["contentHash"],
        "rawContentHash": analysis.cleaned.raw_hash,
        "cleanContentHash": analysis.cleaned.clean_hash,
        "removedHeaderFooterLines": analysis.cleaned.removed_lines,
        "format": analysis.parsed.source_format,
        "parser": analysis.parsed.parser,
        "pageCount": analysis.parsed.page_count,
        "chunkStrategy": {
            "maxChars": settings.chunk_max_chars,
            "overlapChars": settings.chunk_overlap_chars,
            "unit": "unicode-code-point",
        },
        "tokenCountMethod": "chars-estimate",
    }
