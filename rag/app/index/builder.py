"""索引构建：临时目录内产出 FAISS + BM25 → 校验 → 原子发布到正式版本目录。

Step 3B 起，一个索引版本必须同时包含：
    faiss.index   向量通道
    bm25.index    关键词通道
    id_map.json   两路共用的 chunk_id → 业务字段映射
    manifest.json 版本、模型指纹、BM25 参数、checksum

任何一路失败都整体失败：临时目录被删除，正式目录只在三件产物全部自洽后一次性出现，
由上层把索引版本标记为 failed；旧 active 版本不受影响。
"""

from __future__ import annotations

import logging
import os
import shutil
import time
from dataclasses import dataclass
from pathlib import Path
from uuid import uuid4

import numpy as np

from app.embeddings import Encoder
from app.index.artifacts import (
    BM25_FILE,
    FAISS_FILE,
    ID_MAP_FILE,
    MANIFEST_FILE,
    IdMapEntry,
    build_manifest,
    compute_checksum,
    verify_artifacts,
    write_id_map,
    write_manifest,
)
from app.index.bm25 import (
    BM25_FORMAT,
    BM25_FORMAT_VERSION,
    DEFAULT_B,
    DEFAULT_K1,
    Bm25Doc,
    build_bm25,
    read_bm25,
    write_bm25,
)
from app.index.faiss_index import METRIC, create_faiss_index, read_faiss_index, write_faiss_index
from app.index.paths import relative_bm25_path, relative_faiss_path, validate_scope, version_dir
from app.index.tokenization import tokenizer_info
from app.utils.errors import index_build_failed, index_conflict, no_eligible_chunks

logger = logging.getLogger(__name__)


@dataclass(frozen=True)
class BuildChunk:
    """构建输入：只允许来自 Go 校验过的 public/approved/active 当前版本切片。"""

    chunk_id: int
    document_id: int
    document_version: int
    content_hash: str
    content: str


@dataclass(frozen=True)
class BuildResult:
    index_version_id: int
    scope: str
    chunk_count: int
    dimension: int
    embedding_model: str
    metric: str
    faiss_path: str
    bm25_path: str
    checksum: str
    built_at: str
    embed_seconds: float
    bm25_seconds: float
    build_seconds: float
    index_bytes: int
    bm25_bytes: int


def build_index(
    *,
    root: Path,
    scope: str,
    version_id: int,
    chunks: list[BuildChunk],
    encoder: Encoder,
    bm25_k1: float = DEFAULT_K1,
    bm25_b: float = DEFAULT_B,
) -> BuildResult:
    validate_scope(scope)
    if not chunks:
        raise no_eligible_chunks()
    _validate_chunks(chunks)

    target = version_dir(root, scope, version_id)
    if target.exists():
        raise index_conflict("索引版本目录已存在，拒绝覆盖", f"version_id={version_id}")
    tmp = Path(root) / ".tmp" / f"{scope}-{version_id}-{uuid4().hex}"
    tmp.mkdir(parents=True, exist_ok=False)
    started = time.perf_counter()
    try:
        # ---------- 通道 1：向量 ----------
        texts = [chunk.content for chunk in chunks]
        embed_started = time.perf_counter()
        vectors = encoder.encode_documents(texts)
        embed_seconds = time.perf_counter() - embed_started
        if vectors.shape[0] != len(chunks):
            raise index_build_failed(
                "向量条数与切片数不一致", f"vectors={vectors.shape[0]} chunks={len(chunks)}"
            )

        ids = np.asarray([chunk.chunk_id for chunk in chunks], dtype=np.int64)
        index = create_faiss_index(ids, vectors, dimension=encoder.dimension)
        write_faiss_index(index, tmp / FAISS_FILE)

        # ---------- 通道 2：关键词（与向量使用完全相同的 chunk 集合） ----------
        bm25_started = time.perf_counter()
        bm25 = build_bm25(
            [
                Bm25Doc(
                    chunk_id=chunk.chunk_id,
                    content=chunk.content,
                    content_hash=chunk.content_hash,
                )
                for chunk in chunks
            ],
            k1=bm25_k1,
            b=bm25_b,
        )
        write_bm25(tmp / BM25_FILE, bm25, index_version_id=version_id, scope=scope)
        bm25_seconds = time.perf_counter() - bm25_started
        _require_same_chunk_set(
            chunk_ids=[chunk.chunk_id for chunk in chunks],
            bm25_ids=list(bm25.chunk_ids),
        )

        # ---------- 共用映射与 manifest ----------
        entries = [
            IdMapEntry(
                faiss_id=chunk.chunk_id,
                chunk_id=chunk.chunk_id,
                document_id=chunk.document_id,
                document_version=chunk.document_version,
                content_hash=chunk.content_hash,
            )
            for chunk in chunks
        ]
        write_id_map(
            tmp / ID_MAP_FILE,
            index_version_id=version_id,
            scope=scope,
            embedding_model=encoder.model_name,
            dimension=encoder.dimension,
            entries=entries,
        )
        checksum = compute_checksum(tmp / FAISS_FILE, tmp / ID_MAP_FILE, tmp / BM25_FILE)
        info = tokenizer_info()
        manifest = build_manifest(
            index_version_id=version_id,
            scope=scope,
            embedding_model=encoder.model_name,
            dimension=encoder.dimension,
            chunk_count=len(entries),
            checksum=checksum,
            fingerprint=encoder.fingerprint(),
            bm25_info={
                "format": BM25_FORMAT,
                "formatVersion": BM25_FORMAT_VERSION,
                "k1": bm25_k1,
                "b": bm25_b,
                "tokenizerVersion": info["version"],
                "preprocessVersion": info["preprocessVersion"],
            },
        )
        write_manifest(tmp / MANIFEST_FILE, manifest)

        # ---------- 发布前校验：数量、维度、checksum、两路 chunk 集合一致 ----------
        verify_artifacts(
            tmp,
            version_id=version_id,
            dimension=encoder.dimension,
            embedding_model=encoder.model_name,
            expected_checksum=checksum,
        )
        _verify_channels(tmp, version_id=version_id, scope=scope, chunk_ids=[c.chunk_id for c in chunks],
                         k1=bm25_k1, b=bm25_b, expected_count=len(entries))

        _flush_directory(tmp)
        target.parent.mkdir(parents=True, exist_ok=True)
        tmp.rename(target)

        # ---------- 发布后再校验一次，确认正式目录内容与校验值一致 ----------
        verify_artifacts(
            target,
            version_id=version_id,
            dimension=encoder.dimension,
            embedding_model=encoder.model_name,
            expected_checksum=checksum,
        )
        _verify_channels(target, version_id=version_id, scope=scope, chunk_ids=[c.chunk_id for c in chunks],
                         k1=bm25_k1, b=bm25_b, expected_count=len(entries))
    except Exception:
        shutil.rmtree(tmp, ignore_errors=True)
        raise

    build_seconds = time.perf_counter() - started
    index_bytes = (target / FAISS_FILE).stat().st_size
    bm25_bytes = (target / BM25_FILE).stat().st_size
    logger.info(
        "index built version=%s chunks=%s dim=%s embed=%.3fs bm25=%.3fs total=%.3fs checksum=%s",
        version_id,
        len(chunks),
        encoder.dimension,
        embed_seconds,
        bm25_seconds,
        build_seconds,
        checksum[:12],
    )
    return BuildResult(
        index_version_id=version_id,
        scope=scope,
        chunk_count=len(chunks),
        dimension=encoder.dimension,
        embedding_model=encoder.model_name,
        metric=METRIC,
        faiss_path=relative_faiss_path(scope, version_id),
        bm25_path=relative_bm25_path(scope, version_id),
        checksum=checksum,
        built_at=str(manifest["builtAt"]),
        embed_seconds=round(embed_seconds, 3),
        bm25_seconds=round(bm25_seconds, 3),
        build_seconds=round(build_seconds, 3),
        index_bytes=index_bytes,
        bm25_bytes=bm25_bytes,
    )


def _require_same_chunk_set(*, chunk_ids: list[int], bm25_ids: list[int]) -> None:
    """两路索引必须覆盖完全相同的 chunk 集合，否则拒绝发布。"""
    expected = set(chunk_ids)
    actual = set(bm25_ids)
    if expected != actual:
        missing = sorted(expected - actual)[:5]
        extra = sorted(actual - expected)[:5]
        raise index_build_failed(
            "FAISS 与 BM25 的 chunk_id 集合不一致",
            f"missing={missing} extra={extra}",
        )
    if len(bm25_ids) != len(expected):
        raise index_build_failed("BM25 索引存在重复 chunk_id")


def _verify_channels(
    directory: Path,
    *,
    version_id: int,
    scope: str,
    chunk_ids: list[int],
    k1: float,
    b: float,
    expected_count: int,
) -> None:
    """重新加载两路索引并复核数量与集合；发布前后各调一次。"""
    faiss_index = read_faiss_index(directory / FAISS_FILE)
    if faiss_index.ntotal != expected_count:
        raise index_build_failed("向量数不一致", f"ntotal={faiss_index.ntotal} expected={expected_count}")
    bm25_index = read_bm25(
        directory / BM25_FILE,
        index_version_id=version_id,
        scope=scope,
        k1=k1,
        b=b,
        expected_chunk_ids=chunk_ids,
    )
    if bm25_index.chunk_count != expected_count:
        raise index_build_failed(
            "BM25 文档数与切片数不一致", f"count={bm25_index.chunk_count} expected={expected_count}"
        )


def _validate_chunks(chunks: list[BuildChunk]) -> None:
    seen: set[int] = set()
    for chunk in chunks:
        if chunk.chunk_id <= 0 or chunk.document_id <= 0:
            raise index_build_failed("chunk_id/document_id 必须为正数")
        if chunk.chunk_id in seen:
            raise index_build_failed("构建输入存在重复 chunk_id", f"chunk_id={chunk.chunk_id}")
        seen.add(chunk.chunk_id)
        if not chunk.content_hash:
            raise index_build_failed("chunk 缺少 content_hash", f"chunk_id={chunk.chunk_id}")
        if not chunk.content.strip():
            raise index_build_failed("chunk 内容为空", f"chunk_id={chunk.chunk_id}")
        if chunk.document_version <= 0:
            raise index_build_failed("document_version 必须为正数", f"chunk_id={chunk.chunk_id}")


def _flush_directory(directory: Path) -> None:
    """尽力把数据刷到磁盘；Windows 不支持目录 fsync 时忽略。"""
    for name in (FAISS_FILE, BM25_FILE, ID_MAP_FILE, MANIFEST_FILE):
        try:
            # Windows 上只读句柄不能 fsync，需要用读写模式打开
            with (directory / name).open("r+b") as handle:
                os.fsync(handle.fileno())
        except OSError:  # pragma: no cover - 平台差异
            logger.warning("fsync 失败 file=%s", name)
