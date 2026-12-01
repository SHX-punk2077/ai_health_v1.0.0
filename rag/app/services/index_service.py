"""索引构建与检索编排（向量 / 关键词 / RRF 混合）。

职责边界：
- Go 负责数据库：创建/激活索引版本、按审核状态分页给出切片、校验命中切片是否仍有效；
- Python 负责索引与检索：编码向量、构建 FAISS+BM25、持久化产物、按 active 版本检索与融合。
Sidecar 不持有 MySQL 账号，也不接受调用方传入任何文件路径。
"""

from __future__ import annotations

import threading
import time
from typing import Any, Callable

from app.clients.go_client import GoKnowledgeClient
from app.config import Settings
from app.embeddings.encoder import EmbeddingEncoder, Encoder
from app.index.builder import BuildChunk, build_index
from app.index.registry import ActiveIndexCache, HybridCandidate
from app.utils.errors import (
    index_build_failed,
    index_unavailable,
    invalid_param,
    no_eligible_chunks,
)

SCOPE_PUBLIC = "public"
_PAGE_SIZE = 200
_MAX_PAGES = 500


class IndexService:
    """把「Go 数据库状态」与「Python 索引产物」串成一条可重放的链路。"""

    def __init__(
        self,
        settings: Settings,
        client: GoKnowledgeClient,
        *,
        encoder_factory: Callable[[], Encoder] | None = None,
    ) -> None:
        self._settings = settings
        self._client = client
        self._encoder_factory = encoder_factory or self._build_encoder
        self._encoder: Encoder | None = None
        self._cache: ActiveIndexCache | None = None
        self._lock = threading.Lock()

    # ---------- 懒加载：模型只在真正需要向量时加载 ----------

    def _build_encoder(self) -> Encoder:
        model_dir = self._settings.embedding_model_path or None
        return EmbeddingEncoder(
            model_name=self._settings.embedding_model,
            model_dir=model_dir,
            dimension=self._settings.embedding_dimension,
            batch_size=self._settings.embedding_batch_size,
            max_length=self._settings.embedding_max_length,
        )

    def _get_encoder(self) -> Encoder:
        with self._lock:
            if self._encoder is None:
                self._encoder = self._encoder_factory()
            return self._encoder

    def _get_cache(self) -> ActiveIndexCache:
        # 先取编码器（内部会拿锁），再进临界区，避免同一把非重入锁自死锁。
        encoder = self._get_encoder()
        with self._lock:
            if self._cache is None:
                self._cache = ActiveIndexCache(
                    self._settings.index_root_path,
                    encoder,
                    bm25_k1=self._settings.bm25_k1,
                    bm25_b=self._settings.bm25_b,
                )
            return self._cache

    # ---------- 构建 ----------

    def build_public_index(self) -> dict[str, Any]:
        """创建版本 → 拉取合格切片 → 建 FAISS+BM25 → 落盘 → 回写 → 激活。"""
        settings = self._settings
        started = time.perf_counter()
        version = self._client.create_index_version(
            embedding_model=settings.embedding_model,
            dimension=settings.embedding_dimension,
            config={
                "indexKind": "hybrid",
                "batchSize": settings.embedding_batch_size,
                "normalize": True,
                "metric": "cosine",
                "bm25": {"k1": settings.bm25_k1, "b": settings.bm25_b},
                "source": "rag-sidecar",
            },
        )
        version_id = int(version["indexVersionId"])
        try:
            chunks = self._collect_chunks(SCOPE_PUBLIC)
            if not chunks:
                raise no_eligible_chunks("数据库中没有 approved + active 的公共切片")

            result = build_index(
                root=settings.index_root_path,
                scope=SCOPE_PUBLIC,
                version_id=version_id,
                chunks=chunks,
                encoder=self._get_encoder(),
                bm25_k1=settings.bm25_k1,
                bm25_b=settings.bm25_b,
            )
            self._client.report_build_result(
                version_id,
                chunk_count=result.chunk_count,
                faiss_path=result.faiss_path,
                bm25_path=result.bm25_path,
                checksum=result.checksum,
            )
            active = self._client.activate_index_version(version_id)
        except Exception:
            # 失败即释放该版本，旧 active 不受影响；清理失败不掩盖原始错误。
            try:
                self._client.fail_index_version(version_id)
            except Exception:  # noqa: BLE001 - 构建失败的收尾失败无需覆盖主错误
                pass
            raise

        return {
            "scope": SCOPE_PUBLIC,
            "indexVersionId": str(active.get("indexVersionId") or version_id),
            "status": active.get("status"),
            "indexKind": "hybrid",
            "embeddingModel": result.embedding_model,
            "dimension": result.dimension,
            "metric": result.metric,
            "chunkCount": result.chunk_count,
            "faissPath": result.faiss_path,
            "bm25Path": result.bm25_path,
            "checksum": result.checksum,
            "builtAt": result.built_at,
            "embedSeconds": round(result.embed_seconds, 3),
            "bm25Seconds": round(result.bm25_seconds, 3),
            "buildSeconds": round(result.build_seconds, 3),
            "indexBytes": result.index_bytes,
            "bm25Bytes": result.bm25_bytes,
            "totalSeconds": round(time.perf_counter() - started, 3),
        }

    def _collect_chunks(self, scope: str) -> list[BuildChunk]:
        chunks: list[BuildChunk] = []
        after_id = 0
        for _ in range(_MAX_PAGES):
            page = self._client.list_build_chunks(scope=scope, after_id=after_id, limit=_PAGE_SIZE)
            items = page.get("items") or []
            for item in items:
                chunks.append(
                    BuildChunk(
                        chunk_id=int(item["chunkId"]),
                        document_id=int(item["documentId"]),
                        document_version=int(item["documentVersion"]),
                        content_hash=str(item["contentHash"]),
                        content=str(item["content"]),
                    )
                )
            if len(chunks) > self._settings.max_chunks:
                raise index_build_failed(
                    "可索引切片数量超过上限",
                    f"limit={self._settings.max_chunks}",
                )
            next_after = int(page.get("nextAfterId") or 0)
            if not items or next_after <= after_id:
                break
            after_id = next_after
        return chunks

    # ---------- 检索公共部分 ----------

    def _prepare(self, query: str, top_k: int) -> tuple[str, dict[str, Any]]:
        settings = self._settings
        text = (query or "").strip()
        if not text:
            raise invalid_param("query 不能为空")
        if len(text) > settings.retrieval_max_query_chars:
            raise invalid_param(
                f"query 超过长度上限（{settings.retrieval_max_query_chars} 字符）",
                f"length={len(text)}",
            )
        if not 1 <= top_k <= settings.retrieval_max_top_k:
            raise invalid_param(
                f"topK 必须在 1~{settings.retrieval_max_top_k} 之间", f"topK={top_k}"
            )
        active = self._client.get_active_index_version(SCOPE_PUBLIC)
        if active is None:
            raise index_unavailable("当前没有 active 的公共索引")
        dimension = int(active.get("embeddingDimension") or 0)
        model = str(active.get("embeddingModel") or "")
        if dimension != settings.embedding_dimension or model != settings.embedding_model:
            raise index_unavailable(
                "索引与当前 Embedding 模型不一致，拒绝检索",
                f"index={model}/{dimension} current={settings.embedding_model}/{settings.embedding_dimension}",
            )
        return text, active

    def _load(self, active: dict[str, Any]):
        return self._get_cache().get(
            {
                "id": int(active["indexVersionId"]),
                "status": active.get("status"),
                "checksum": str(active.get("checksum") or ""),
                "scope": str(active.get("scope") or SCOPE_PUBLIC),
                "faissPath": str(active.get("faissPath") or ""),
                "bm25Path": str(active.get("bm25Path") or ""),
            }
        )

    def _validate_refs(self, refs: list[dict[str, Any]]) -> dict[str, Any]:
        if not refs:
            return {"items": [], "rejectedCount": 0}
        return self._client.validate_chunks(scope=SCOPE_PUBLIC, refs=refs)

    # ---------- 向量检索 ----------

    def search(self, *, query: str, top_k: int) -> dict[str, Any]:
        text, active = self._prepare(query, top_k)
        loaded = self._load(active)
        vector = self._get_encoder().encode_query(text)
        hits = loaded.search(vector, top_k=top_k)

        refs = [
            {
                "chunkId": str(hit.chunk_id),
                "documentId": str(hit.document_id),
                "documentVersion": hit.document_version,
                "contentHash": hit.content_hash,
            }
            for hit in hits
        ]
        validated = self._validate_refs(refs)
        content_by_id = {int(item["chunkId"]): item for item in (validated.get("items") or [])}

        results: list[dict[str, Any]] = []
        for hit in hits:
            item = content_by_id.get(hit.chunk_id)
            if item is None:
                # Go 判定该切片已失效（文档下架、版本推进、软删），直接丢弃。
                continue
            results.append(
                {
                    "chunkId": str(hit.chunk_id),
                    "documentId": str(hit.document_id),
                    "documentKey": str(item.get("documentKey") or ""),
                    "documentVersion": int(item["documentVersion"]),
                    "chunkIndex": int(item["chunkIndex"]),
                    "contentHash": str(item["contentHash"]),
                    "score": round(float(hit.score), 6),
                    "content": str(item["content"]),
                }
            )

        return {
            "scope": SCOPE_PUBLIC,
            "indexVersionId": str(loaded.version_id),
            "embeddingModel": loaded.embedding_model,
            "dimension": loaded.dimension,
            "metric": "cosine",
            "query": text,
            "topK": top_k,
            "returned": len(results),
            "rejectedCount": int(validated.get("rejectedCount") or 0),
            "hits": results,
        }

    # ---------- BM25 关键词检索（评测/调试通道，同样受内部令牌保护） ----------

    def search_bm25(self, *, query: str, top_k: int) -> dict[str, Any]:
        text, active = self._prepare(query, top_k)
        loaded = self._load(active)
        hits = loaded.bm25_search(text, top_k=top_k)

        refs = [
            {
                "chunkId": str(hit.chunk_id),
                "documentId": str(hit.document_id),
                "documentVersion": hit.document_version,
                "contentHash": hit.content_hash,
            }
            for hit in hits
        ]
        validated = self._validate_refs(refs)
        content_by_id = {int(item["chunkId"]): item for item in (validated.get("items") or [])}

        results: list[dict[str, Any]] = []
        for rank, hit in enumerate(hits, start=1):
            item = content_by_id.get(hit.chunk_id)
            if item is None:
                continue
            results.append(
                {
                    "chunkId": str(hit.chunk_id),
                    "documentId": str(hit.document_id),
                    "documentKey": str(item.get("documentKey") or ""),
                    "documentVersion": int(item["documentVersion"]),
                    "chunkIndex": int(item["chunkIndex"]),
                    "contentHash": str(item["contentHash"]),
                    "bm25Rank": rank,
                    "bm25Score": round(float(hit.score), 6),
                    "content": str(item["content"]),
                }
            )

        return {
            "scope": SCOPE_PUBLIC,
            "indexVersionId": str(loaded.version_id),
            "embeddingModel": loaded.embedding_model,
            "dimension": loaded.dimension,
            "indexKind": loaded.index_kind,
            "query": text,
            "topK": top_k,
            "returned": len(results),
            "rejectedCount": int(validated.get("rejectedCount") or 0),
            "hits": results,
        }

    # ---------- RRF 混合检索 ----------

    def search_hybrid(self, *, query: str, top_k: int) -> dict[str, Any]:
        settings = self._settings
        text, active = self._prepare(query, top_k)
        loaded = self._load(active)
        vector = self._get_encoder().encode_query(text)
        candidates = loaded.search_hybrid(
            text,
            vector,
            faiss_top_n=settings.hybrid_faiss_top_n,
            bm25_top_n=settings.hybrid_bm25_top_n,
            rrf_k=settings.rrf_k,
            max_candidates=settings.hybrid_max_candidates,
        )

        refs = [
            {
                "chunkId": str(item.chunk_id),
                "documentId": str(item.document_id),
                "documentVersion": item.document_version,
                "contentHash": item.content_hash,
            }
            for item in candidates
        ]
        validated = self._validate_refs(refs)
        content_by_id = {int(item["chunkId"]): item for item in (validated.get("items") or [])}

        results: list[dict[str, Any]] = []
        for item in candidates:
            if len(results) >= top_k:
                break
            content = content_by_id.get(item.chunk_id)
            if content is None:
                continue
            results.append(_hybrid_hit(item, content))

        return {
            "scope": SCOPE_PUBLIC,
            "indexVersionId": str(loaded.version_id),
            "embeddingModel": loaded.embedding_model,
            "dimension": loaded.dimension,
            "indexKind": loaded.index_kind,
            "fingerprintStatus": loaded.fingerprint_status,
            "query": text,
            "topK": top_k,
            "rrfK": settings.rrf_k,
            "faissTopN": settings.hybrid_faiss_top_n,
            "bm25TopN": settings.hybrid_bm25_top_n,
            "candidateCount": len(candidates),
            "returned": len(results),
            "rejectedCount": int(validated.get("rejectedCount") or 0),
            "hits": results,
        }


def _hybrid_hit(item: HybridCandidate, content: dict[str, Any]) -> dict[str, Any]:
    """融合命中：保留两路原始名次/分数，未命中的通道为 null，不伪造数值。"""
    return {
        "chunkId": str(item.chunk_id),
        "documentId": str(item.document_id),
        "documentKey": str(content.get("documentKey") or ""),
        "documentVersion": int(content["documentVersion"]),
        "chunkIndex": int(content["chunkIndex"]),
        "contentHash": str(content["contentHash"]),
        "faissRank": item.faiss_rank,
        "faissScore": None if item.faiss_score is None else round(float(item.faiss_score), 6),
        "bm25Rank": item.bm25_rank,
        "bm25Score": None if item.bm25_score is None else round(float(item.bm25_score), 6),
        "rrfScore": round(float(item.rrf_score), 8),
        "content": str(content["content"]),
    }
