"""active 索引的加载与缓存。索引版本、checksum、维度、模型任一不一致都拒绝检索。

Step 3B 起一个版本同时装两路产物：FAISS（向量）与 BM25（关键词）。
加载时统一校验：
- manifest / id_map / checksum 三者自洽；
- manifest 声明的 BM25 文件存在，且 chunk_id 集合与 id_map 完全一致；
- 模型指纹（若 manifest 带）与当前模型文件、tokenizer、预处理版本一致。
"""

from __future__ import annotations

import logging
import threading
from dataclasses import dataclass, field
from pathlib import Path
from typing import Mapping

import numpy as np

from app.embeddings import Encoder
from app.index.artifacts import BM25_FILE, IdMapEntry, verify_artifacts
from app.index.bm25 import DEFAULT_B, DEFAULT_K1, Bm25Index, read_bm25
from app.index.faiss_index import read_faiss_index, search_index, validate_index
from app.index.fingerprint import check_fingerprint
from app.index.paths import resolve_bm25_path, resolve_faiss_path, validate_scope
from app.index.rrf import ChannelHit, fuse
from app.utils.errors import index_unavailable

logger = logging.getLogger(__name__)


@dataclass(frozen=True)
class SearchHit:
    chunk_id: int
    score: float
    document_id: int
    document_version: int
    content_hash: str


@dataclass(frozen=True)
class HybridCandidate:
    """融合后的候选：保留两路原始名次与分数，未命中的通道为 None。"""

    chunk_id: int
    document_id: int
    document_version: int
    content_hash: str
    rrf_score: float
    faiss_rank: int | None
    faiss_score: float | None
    bm25_rank: int | None
    bm25_score: float | None


@dataclass
class LoadedIndex:
    version_id: int
    checksum: str
    dimension: int
    embedding_model: str
    built_at: str
    faiss_path: str
    bm25_path: str | None
    fingerprint_status: str
    entries: dict[int, IdMapEntry] = field(default_factory=dict)
    _index: object = field(default=None, repr=False)
    _bm25: Bm25Index | None = field(default=None, repr=False)
    _degraded_warned: bool = field(default=False, repr=False)

    @property
    def chunk_count(self) -> int:
        return len(self.entries)

    @property
    def index_kind(self) -> str:
        return "hybrid" if self._bm25 is not None else "vector"

    def search(self, query_vector: np.ndarray, *, top_k: int) -> list[SearchHit]:
        hits = search_index(self._index, query_vector, top_k=top_k)  # type: ignore[arg-type]
        return [self._to_search_hit(chunk_id, score) for chunk_id, score in hits]

    def bm25_search(self, query: str, *, top_k: int) -> list[SearchHit]:
        if self._bm25 is None:
            raise index_unavailable("当前 active 索引不含 BM25 产物，无法做关键词检索")
        return [self._to_search_hit(hit.chunk_id, hit.score) for hit in self._bm25.search(query, top_k=top_k)]

    def search_hybrid(
        self,
        query: str,
        query_vector: np.ndarray,
        *,
        faiss_top_n: int,
        bm25_top_n: int,
        rrf_k: int,
        max_candidates: int,
    ) -> list[HybridCandidate]:
        """两路召回 → RRF 融合；去重、稳定排序、未命中通道不参与计分。

        legacy 纯向量版本（manifest 未声明 indexKind=hybrid，因而不含 bm25.index）
        没有关键词通道：此时降级为单路（向量）RRF，而不是让整个混合检索失败。
        产物声明为 hybrid 但 BM25 缺失/损坏属于索引完整性问题，已在 load_index
        阶段拒绝，不会走到这里，因此降级不会被用来掩盖损坏的混合索引。
        降级时 indexKind 会暴露为 vector，且 BM25 名次/分数字段保持 None。
        """
        vector_hits = self.search(query_vector, top_k=faiss_top_n)
        if self._bm25 is None:
            if not self._degraded_warned:
                logger.warning(
                    "active 索引版本 %s 为纯向量（legacy）索引，hybrid 检索降级为向量单路 RRF；indexKind=vector",
                    self.version_id,
                )
                self._degraded_warned = True
            keyword_hits: list[SearchHit] = []
        else:
            keyword_hits = self.bm25_search(query, top_k=bm25_top_n)
        fused = fuse(
            [ChannelHit(chunk_id=hit.chunk_id, score=hit.score) for hit in vector_hits],
            [ChannelHit(chunk_id=hit.chunk_id, score=hit.score) for hit in keyword_hits],
            k=rrf_k,
            max_candidates=max_candidates,
        )
        candidates: list[HybridCandidate] = []
        for item in fused:
            entry = self.entries.get(item.chunk_id)
            if entry is None:
                raise index_unavailable("融合结果中的 ID 不在 id_map 中", f"chunk_id={item.chunk_id}")
            candidates.append(
                HybridCandidate(
                    chunk_id=item.chunk_id,
                    document_id=entry.document_id,
                    document_version=entry.document_version,
                    content_hash=entry.content_hash,
                    rrf_score=item.rrf_score,
                    faiss_rank=item.faiss_rank,
                    faiss_score=item.faiss_score,
                    bm25_rank=item.bm25_rank,
                    bm25_score=item.bm25_score,
                )
            )
        return candidates

    def _to_search_hit(self, chunk_id: int, score: float) -> SearchHit:
        entry = self.entries.get(chunk_id)
        if entry is None:
            # 索引里出现映射外的 ID 说明产物被篡改，必须报错而不是跳过
            raise index_unavailable("索引命中的 ID 不在 id_map 中", f"chunk_id={chunk_id}")
        return SearchHit(
            chunk_id=chunk_id,
            score=score,
            document_id=entry.document_id,
            document_version=entry.document_version,
            content_hash=entry.content_hash,
        )


def load_index(
    root: Path,
    *,
    version_id: int,
    scope: str,
    stored_path: str,
    dimension: int,
    embedding_model: str,
    expected_checksum: str,
    stored_bm25_path: str | None = None,
    bm25_k1: float = DEFAULT_K1,
    bm25_b: float = DEFAULT_B,
    current_fingerprint: Mapping[str, object] | None = None,
) -> LoadedIndex:
    """按版本号加载索引：路径必须等于规范相对路径，产物必须自洽。"""
    validate_scope(scope)
    if not expected_checksum:
        raise index_unavailable("索引版本缺少 checksum，拒绝加载")
    faiss_path = resolve_faiss_path(Path(root), stored_path)
    expected = f"{scope}/{version_id}/faiss.index"
    if stored_path != expected:
        raise index_unavailable("索引路径与版本号不匹配", f"stored={stored_path} expected={expected}")

    directory = faiss_path.parent
    manifest, entries = verify_artifacts(
        directory,
        version_id=version_id,
        dimension=dimension,
        embedding_model=embedding_model,
        expected_checksum=expected_checksum,
    )
    fingerprint_status = check_fingerprint(manifest.get("fingerprint"), dict(current_fingerprint or {}))
    index = read_faiss_index(faiss_path)
    validate_index(index, dimension=dimension, expected_count=len(entries))
    entry_map = {entry.chunk_id: entry for entry in entries}
    if index.ntotal != len(entry_map):
        raise index_unavailable("索引向量数与映射数量不一致")

    bm25_index: Bm25Index | None = None
    if manifest.get("indexKind") == "hybrid":
        expected_bm25 = f"{scope}/{version_id}/bm25.index"
        if stored_bm25_path != expected_bm25:
            raise index_unavailable(
                "BM25 索引路径与版本号不匹配", f"stored={stored_bm25_path!r} expected={expected_bm25}"
            )
        bm25_file = resolve_bm25_path(Path(root), stored_bm25_path)
        if bm25_file.name != BM25_FILE:  # pragma: no cover - resolve 已校验文件名
            raise index_unavailable("BM25 文件名非法")
        bm25_index = read_bm25(
            bm25_file,
            index_version_id=version_id,
            scope=scope,
            k1=bm25_k1,
            b=bm25_b,
            expected_chunk_ids=entry_map.keys(),
        )

    return LoadedIndex(
        version_id=version_id,
        checksum=str(manifest["checksum"]),
        dimension=int(manifest["dimension"]),
        embedding_model=str(manifest["embeddingModel"]),
        built_at=str(manifest["builtAt"]),
        faiss_path=stored_path,
        bm25_path=stored_bm25_path if bm25_index is not None else None,
        fingerprint_status=fingerprint_status,
        entries=entry_map,
        _index=index,
        _bm25=bm25_index,
    )


class ActiveIndexCache:
    """只缓存当前 active 版本；版本、checksum 或 BM25 路径变化时自动重载。"""

    def __init__(
        self,
        root: Path,
        encoder: Encoder,
        *,
        bm25_k1: float = DEFAULT_K1,
        bm25_b: float = DEFAULT_B,
    ) -> None:
        self._root = Path(root)
        self._encoder = encoder
        self._bm25_k1 = bm25_k1
        self._bm25_b = bm25_b
        self._lock = threading.Lock()
        self._cached: LoadedIndex | None = None
        self._key: tuple[int, str, str] | None = None
        self._fingerprint: dict[str, object] | None = None

    def _current_fingerprint(self) -> dict[str, object]:
        if self._fingerprint is None:
            self._fingerprint = dict(self._encoder.fingerprint())
        return self._fingerprint

    def get(self, version: Mapping[str, object]) -> LoadedIndex:
        version_id = int(version["id"])
        checksum = str(version.get("checksum") or "")
        bm25_path = str(version.get("bm25Path") or "")
        if version.get("status") != "active":
            raise index_unavailable("索引版本不是 active 状态", f"status={version.get('status')!r}")
        key = (version_id, checksum, bm25_path)
        with self._lock:
            if self._key == key and self._cached is not None:
                return self._cached
            loaded = load_index(
                self._root,
                version_id=version_id,
                scope=str(version.get("scope") or "public"),
                stored_path=str(version.get("faissPath") or ""),
                dimension=self._encoder.dimension,
                embedding_model=self._encoder.model_name,
                expected_checksum=checksum,
                stored_bm25_path=bm25_path or None,
                bm25_k1=self._bm25_k1,
                bm25_b=self._bm25_b,
                current_fingerprint=self._current_fingerprint(),
            )
            self._cached = loaded
            self._key = key
            return loaded
