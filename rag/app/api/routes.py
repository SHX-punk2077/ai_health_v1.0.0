"""内部 HTTP 路由。

认证：除 /health 外全部要求 X-Internal-Token（常量时间比较，缺失令牌时 fail-closed）。
请求体：multipart 上传，只接受 .txt/.md/.pdf，先按上限读入再解析，绝不按路径读服务器文件。
"""

from __future__ import annotations

import hmac
import logging
from typing import Annotated

from fastapi import APIRouter, Depends, File, Form, Request, UploadFile

from app import __version__
from app.chunkers.chunker import chunk_document
from app.cleaners.cleaner import clean_document
from app.config import Settings
from app.clients.go_client import GoKnowledgeClient
from app.models.schemas import (
    Bm25SearchResponse,
    ChunkPreview,
    ChunkResponse,
    HealthResponse,
    HybridSearchRequest,
    HybridSearchResponse,
    IndexBuildResponse,
    ParsePreview,
    ProcessResponse,
    RerankHealth,
    RerankRequest,
    RerankResponse,
    RerankStatusResponse,
    VectorSearchRequest,
    VectorSearchResponse,
)
from app.parsers.base import parse_document
from app.rerank.service import RerankService
from app.services.index_service import IndexService
from app.services.pipeline import analyze, process_document, validate_meta
from app.utils.errors import auth_failed, empty_file, file_too_large
from app.utils.hashing import sha256_hex

logger = logging.getLogger(__name__)

router = APIRouter()


def get_settings(request: Request) -> Settings:
    return request.app.state.settings


def get_client(request: Request) -> GoKnowledgeClient:
    return request.app.state.go_client


def get_index_service(request: Request) -> IndexService:
    return request.app.state.index_service


def get_rerank_service(request: Request) -> RerankService:
    return request.app.state.rerank_service


def require_internal_token(
    request: Request, settings: Annotated[Settings, Depends(get_settings)]
) -> None:
    provided = request.headers.get("X-Internal-Token", "")
    expected = settings.internal_token
    if not expected:
        # 未配置令牌时拒绝一切内部请求，避免“忘记配置 = 匿名可写”
        logger.error("RAG_INTERNAL_TOKEN 未配置，内部接口拒绝服务")
        raise auth_failed("internal token not configured")
    if not provided or not hmac.compare_digest(provided, expected):
        raise auth_failed()


async def _read_upload(file: UploadFile, settings: Settings) -> bytes:
    limit = settings.max_file_bytes
    data = await file.read(limit + 1)
    if len(data) > limit:
        raise file_too_large(limit, len(data))
    if not data:
        raise empty_file()
    return data


@router.get("/health", response_model=HealthResponse)
async def health(request: Request) -> HealthResponse:
    import sys

    rerank = None
    service = getattr(request.app.state, "rerank_service", None)
    if isinstance(service, RerankService):
        state = service.status()
        rerank = RerankHealth(
            enabled=bool(state["enabled"]),
            ready=bool(state["ready"]),
            state=str(state["state"]),
        )
    return HealthResponse(
        status="ok",
        service="ai-health-rag-sidecar",
        version=__version__,
        python=f"{sys.version_info.major}.{sys.version_info.minor}.{sys.version_info.micro}",
        rerank=rerank,
    )


@router.post(
    "/internal/v1/documents/parse",
    response_model=ParsePreview,
    dependencies=[Depends(require_internal_token)],
)
async def parse_endpoint(
    file: Annotated[UploadFile, File(...)],
    settings: Annotated[Settings, Depends(get_settings)],
) -> ParsePreview:
    data = await _read_upload(file, settings)
    parsed = parse_document(file.filename or "", data, settings)
    text = parsed.raw_text()
    return ParsePreview(
        format=parsed.source_format,
        parser=parsed.parser,
        pageCount=parsed.page_count,
        blockCount=len(parsed.blocks),
        charCount=len(text),
        rawTextHash=sha256_hex(text),
        textPreview=text[:500],
        warnings=parsed.warnings,
    )


@router.post(
    "/internal/v1/documents/chunk",
    response_model=ChunkResponse,
    dependencies=[Depends(require_internal_token)],
)
async def chunk_endpoint(
    file: Annotated[UploadFile, File(...)],
    settings: Annotated[Settings, Depends(get_settings)],
) -> ChunkResponse:
    data = await _read_upload(file, settings)
    parsed = parse_document(file.filename or "", data, settings)
    cleaned = clean_document(parsed)
    chunks = chunk_document(
        cleaned,
        max_chars=settings.chunk_max_chars,
        overlap_chars=settings.chunk_overlap_chars,
        source_format=parsed.source_format,
        parser=parsed.parser,
    )
    return ChunkResponse(
        format=parsed.source_format,
        parser=parsed.parser,
        cleanContentHash=cleaned.clean_hash,
        chunkCount=len(chunks),
        maxChars=settings.chunk_max_chars,
        overlapChars=settings.chunk_overlap_chars,
        chunks=[
            ChunkPreview(
                chunkIndex=c.chunk_index,
                length=len(c.content),
                contentHash=c.content_hash,
                headingPath=c.heading_path,
                pageNo=c.page_no,
                contentPreview=c.content[:200],
            )
            for c in chunks[:10]
        ],
    )


@router.post(
    "/internal/v1/documents/process",
    response_model=ProcessResponse,
    dependencies=[Depends(require_internal_token)],
)
async def process_endpoint(
    file: Annotated[UploadFile, File(...)],
    settings: Annotated[Settings, Depends(get_settings)],
    client: Annotated[GoKnowledgeClient, Depends(get_client)],
    doc_key: Annotated[str, Form(...)],
    title: Annotated[str, Form(...)],
    category: Annotated[str, Form(...)],
    source_name: Annotated[str, Form(...)],
    source_url: Annotated[str, Form(...)],
    publisher: Annotated[str, Form(...)],
    license: Annotated[str, Form(...)],
    language: Annotated[str, Form()] = "zh-CN",
    published_at: Annotated[str | None, Form()] = None,
) -> ProcessResponse:
    data = await _read_upload(file, settings)
    meta = validate_meta(
        doc_key=doc_key,
        title=title,
        category=category,
        source_name=source_name,
        source_url=source_url,
        publisher=publisher,
        license_text=license,
        language=language,
        published_at=published_at,
    )
    # 先做一次完整分析，避免把明显无法分块的文档送给 Go
    analyze(file.filename or "", data, settings)
    result = process_document(
        filename=file.filename or "",
        data=data,
        meta=meta,
        settings=settings,
        client=client,
    )
    return ProcessResponse(**result)

@router.post(
    "/internal/v1/index/build",
    response_model=IndexBuildResponse,
    dependencies=[Depends(require_internal_token)],
)
def build_index_endpoint(
    service: Annotated[IndexService, Depends(get_index_service)],
) -> IndexBuildResponse:
    """按数据库当前审核状态重建 public 向量索引，并切换 active 版本。"""
    return IndexBuildResponse(**service.build_public_index())


@router.post(
    "/internal/v1/retrieval/vector",
    response_model=VectorSearchResponse,
    dependencies=[Depends(require_internal_token)],
)
def vector_search_endpoint(
    payload: VectorSearchRequest,
    service: Annotated[IndexService, Depends(get_index_service)],
) -> VectorSearchResponse:
    """公共知识库向量检索：命中切片必须经 Go 复核仍有效后才返回。"""
    return VectorSearchResponse(
        **service.search(query=payload.query, top_k=payload.topK)
    )


@router.post(
    "/internal/v1/retrieval/hybrid",
    response_model=HybridSearchResponse,
    dependencies=[Depends(require_internal_token)],
)
def hybrid_search_endpoint(
    payload: HybridSearchRequest,
    service: Annotated[IndexService, Depends(get_index_service)],
) -> HybridSearchResponse:
    """FAISS + BM25 双路召回 → RRF 融合 → Go 二次校验。

    两路分数含义不同，因此只按名次融合；返回体保留两路原始名次与分数供评测排查。
    """
    return HybridSearchResponse(
        **service.search_hybrid(query=payload.query, top_k=payload.topK)
    )


@router.post(
    "/internal/v1/retrieval/bm25",
    response_model=Bm25SearchResponse,
    dependencies=[Depends(require_internal_token)],
)
def bm25_search_endpoint(
    payload: HybridSearchRequest,
    service: Annotated[IndexService, Depends(get_index_service)],
) -> Bm25SearchResponse:
    """纯 BM25 关键词检索：仅用于评测与排障，与向量接口共用同一 active 版本。"""
    return Bm25SearchResponse(
        **service.search_bm25(query=payload.query, top_k=payload.topK)
    )


@router.post(
    "/internal/v1/retrieval/rerank",
    response_model=RerankResponse,
    dependencies=[Depends(require_internal_token)],
)
def rerank_endpoint(
    payload: RerankRequest,
    service: Annotated[RerankService, Depends(get_rerank_service)],
) -> RerankResponse:
    """对传入候选做 Cross-Encoder 重排。

    只做打分与排序：不访问数据库、不扩大召回、不修改索引；保留 RRF 原始名次与分数。
    """
    return RerankResponse(
        **service.rerank(
            query=payload.query,
            candidates=[candidate.model_dump() for candidate in payload.candidates],
            top_k=payload.topK,
        )
    )


@router.get(
    "/internal/v1/rerank/status",
    response_model=RerankStatusResponse,
    dependencies=[Depends(require_internal_token)],
)
def rerank_status_endpoint(
    service: Annotated[RerankService, Depends(get_rerank_service)],
) -> RerankStatusResponse:
    """观测模型加载状态：unloaded/loading/ready/failed/disabled。"""
    return RerankStatusResponse(**service.status())
