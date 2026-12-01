"""Rerank 服务：候选校验、截断、推理、稳定排序与状态观测。

边界：
- 只对调用方传入的候选打分，不访问数据库、不扩大召回、不修改索引；
- 模型分数是原始 logit，只用于本次候选内部排序，不是概率、不是医学可信度；
- 推理超时/模型不可用抛稳定错误码，由 Go 层降级回 RRF 结果（返回 RRF 原始顺序）。
"""

from __future__ import annotations

import logging
import math
import threading
import time
from concurrent.futures import ThreadPoolExecutor
from concurrent.futures import TimeoutError as FutureTimeoutError
from pathlib import Path
from typing import Any, Sequence

from app.config import Settings
from app.rerank.model import DEFAULT_MODEL_DIR, CrossEncoder, FastEmbedCrossEncoder
from app.utils.errors import (
    RagError,
    invalid_param,
    rerank_failed,
    rerank_timeout,
    rerank_unavailable,
)

logger = logging.getLogger(__name__)

STATE_DISABLED = "disabled"
STATE_UNLOADED = "unloaded"
STATE_LOADING = "loading"
STATE_READY = "ready"
STATE_FAILED = "failed"

_MAX_ERROR_CHARS = 200


class RerankService:
    """进程内单例使用；模型懒加载，失败只影响 Rerank 通道。"""

    def __init__(
        self,
        settings: Settings,
        *,
        model: CrossEncoder | None = None,
        model_dir: Path | None = None,
    ) -> None:
        self._settings = settings
        self._model = model
        # 注入的模型（测试或自定义实现）以自身 name 上报，避免响应里写错模型
        self._model_name = (
            (getattr(model, "name", "") or settings.rerank_model)
            if model is not None
            else settings.rerank_model
        )
        if model_dir is not None:
            self._model_dir = Path(model_dir)
        elif settings.rerank_model_path.strip():
            self._model_dir = Path(settings.rerank_model_path)
        else:
            self._model_dir = DEFAULT_MODEL_DIR
        self._state = STATE_DISABLED if not settings.rerank_enabled else STATE_UNLOADED
        if model is not None and settings.rerank_enabled:
            self._state = STATE_READY
        self._last_error: str | None = None
        self._load_seconds = 0.0
        self._load_lock = threading.Lock()
        # 单线程池：既能对单次推理施加超时，也避免并发请求把 CPU 打满
        self._executor = ThreadPoolExecutor(max_workers=1, thread_name_prefix="rerank")

    # ---------- 状态与加载 ----------

    def status(self) -> dict[str, Any]:
        return {
            "enabled": bool(self._settings.rerank_enabled),
            "model": self._model_name,
            "state": self._state,
            "ready": self._state == STATE_READY,
            "loadSeconds": round(self._load_seconds, 3),
            "device": self._settings.rerank_device,
            "lastError": self._last_error,
            "candidateLimit": self._settings.rerank_max_candidates,
            "defaultTopK": self._settings.rerank_default_top_k,
            "maxTopK": self._settings.rerank_max_top_k,
            "maxQueryChars": self._settings.rerank_max_query_chars,
            "maxDocumentChars": self._settings.rerank_max_document_chars,
            "timeoutSeconds": self._settings.rerank_timeout_seconds,
        }

    def preload_async(self) -> None:
        """后台预加载：启动不被模型加载阻塞，失败只记录状态。"""
        if not self._settings.rerank_enabled or self._state != STATE_UNLOADED:
            return
        thread = threading.Thread(target=self._preload, name="rerank-preload", daemon=True)
        thread.start()

    def _preload(self) -> None:
        try:
            self._ensure_model()
        except RagError as exc:  # 预加载失败不影响 Sidecar 启动
            logger.warning("rerank 预加载失败：%s", exc)

    def _create_model(self) -> CrossEncoder:
        if not self._model_dir.is_dir():
            raise FileNotFoundError(f"模型目录不存在：{self._model_dir}")
        return FastEmbedCrossEncoder(
            self._model_name,
            self._model_dir,
            threads=self._settings.rerank_threads,
        )

    def _ensure_model(self) -> CrossEncoder:
        if self._model is not None and self._state == STATE_READY:
            return self._model
        with self._load_lock:
            if self._model is not None and self._state == STATE_READY:
                return self._model
            if not self._settings.rerank_enabled:
                raise rerank_unavailable("Rerank 未启用")
            self._state = STATE_LOADING
            started = time.perf_counter()
            try:
                model = self._create_model()
                model.load()
            except Exception as exc:  # noqa: BLE001 - 任何加载失败都收敛为 503
                self._state = STATE_FAILED
                self._last_error = f"{type(exc).__name__}: {exc}"[:_MAX_ERROR_CHARS]
                logger.warning("rerank 模型加载失败：%s", self._last_error)
                raise rerank_unavailable("Rerank 模型不可用", self._last_error) from exc
            self._model = model
            self._load_seconds = time.perf_counter() - started
            self._state = STATE_READY
            self._last_error = None
            logger.info(
                "rerank 模型加载完成 model=%s seconds=%.3f", self._model_name, self._load_seconds
            )
            return model

    # ---------- 推理 ----------

    def rerank(
        self,
        *,
        query: str,
        candidates: Sequence[dict[str, Any]],
        top_k: int,
    ) -> dict[str, Any]:
        settings = self._settings
        if not settings.rerank_enabled:
            raise rerank_unavailable("Rerank 未启用")

        text = (query or "").strip()
        query_limit = min(settings.retrieval_max_query_chars, settings.rerank_max_query_chars)
        if not text:
            raise invalid_param("query 不能为空")
        if len(text) > query_limit:
            raise invalid_param(
                f"query 超过长度上限（{query_limit} 字符）", f"length={len(text)}"
            )
        if not 1 <= top_k <= settings.rerank_max_top_k:
            raise invalid_param(
                f"topK 必须在 1~{settings.rerank_max_top_k} 之间", f"topK={top_k}"
            )
        if len(candidates) > settings.rerank_max_candidates:
            raise invalid_param(
                f"候选数量超过上限（{settings.rerank_max_candidates}）",
                f"count={len(candidates)}",
            )
        if not candidates:
            return self._empty_result()

        prepared = self._prepare_candidates(candidates)
        if top_k > len(prepared):
            raise invalid_param(
                "topK 不能超过候选数量", f"topK={top_k} candidates={len(prepared)}"
            )

        model = self._ensure_model()
        documents = [item["text"] for item in prepared]
        started = time.perf_counter()
        future = self._executor.submit(
            model.score, text, documents, batch_size=settings.rerank_batch_size
        )
        try:
            scores = future.result(timeout=settings.rerank_timeout_seconds)
        except FutureTimeoutError as exc:
            # 超时后工作线程仍可能在算，但本次结果直接丢弃，由调用方降级
            raise rerank_timeout(
                "Rerank 推理超时",
                f"timeout={settings.rerank_timeout_seconds}s candidates={len(documents)}",
            ) from exc
        except RagError:
            raise
        except Exception as exc:  # noqa: BLE001
            raise rerank_failed("Rerank 推理失败", f"{type(exc).__name__}: {exc}") from exc
        elapsed_ms = (time.perf_counter() - started) * 1000

        self._validate_scores(scores, len(prepared))
        # 同分保持原始 RRF 顺序（rrfRank 升序），再按 chunkId 稳定兜底
        order = sorted(
            range(len(prepared)),
            key=lambda index: (-scores[index], prepared[index]["rrfRank"], index),
        )
        items: list[dict[str, Any]] = []
        for rank, index in enumerate(order[:top_k], start=1):
            item = prepared[index]
            items.append(
                {
                    "chunkId": item["chunkId"],
                    "documentId": item["documentId"],
                    "documentKey": item.get("documentKey"),
                    "documentVersion": item["documentVersion"],
                    "contentHash": item["contentHash"],
                    "content": item["content"],
                    "rrfRank": item["rrfRank"],
                    "rrfScore": item["rrfScore"],
                    "faissRank": item["faissRank"],
                    "faissScore": item["faissScore"],
                    "bm25Rank": item["bm25Rank"],
                    "bm25Score": item["bm25Score"],
                    "rerankRank": rank,
                    "rerankScore": round(float(scores[index]), 6),
                }
            )

        return {
            "items": items,
            "model": self._model_name,
            "candidateCount": len(prepared),
            "returnedCount": len(items),
            "rerankMs": round(elapsed_ms, 2),
            "truncatedCount": sum(1 for item in prepared if item["truncated"]),
            "scoringMode": "cross-encoder",
        }

    def _empty_result(self) -> dict[str, Any]:
        return {
            "items": [],
            "model": self._model_name,
            "candidateCount": 0,
            "returnedCount": 0,
            "rerankMs": 0.0,
            "truncatedCount": 0,
            "scoringMode": "cross-encoder",
        }

    def _prepare_candidates(
        self, candidates: Sequence[dict[str, Any]]
    ) -> list[dict[str, Any]]:
        settings = self._settings
        seen: set[str] = set()
        prepared: list[dict[str, Any]] = []
        for raw in candidates:
            chunk_id = str(raw.get("chunkId") or "").strip()
            if not chunk_id.isdigit() or int(chunk_id) <= 0:
                raise invalid_param("候选 chunkId 必须是正整数", f"chunkId={chunk_id!r}")
            chunk_id = str(int(chunk_id))  # 归一化，避免 "012" 与 "12" 被当成两个切片
            if chunk_id in seen:
                raise invalid_param("候选 chunkId 不能重复", f"chunkId={chunk_id}")
            seen.add(chunk_id)

            content = str(raw.get("content") or "").strip()
            if not content:
                raise invalid_param("候选正文不能为空", f"chunkId={chunk_id}")

            rrf_rank = int(raw.get("rrfRank") or 0)
            if rrf_rank < 1:
                raise invalid_param("候选 rrfRank 必须从 1 开始", f"chunkId={chunk_id}")

            truncated = len(content) > settings.rerank_max_document_chars
            text = content[: settings.rerank_max_document_chars] if truncated else content
            prepared.append(
                {
                    "chunkId": chunk_id,
                    "documentId": raw.get("documentId"),
                    "documentKey": raw.get("documentKey"),
                    "documentVersion": raw.get("documentVersion"),
                    "contentHash": raw.get("contentHash"),
                    "content": content,
                    "text": text,
                    "truncated": truncated,
                    "rrfRank": rrf_rank,
                    "rrfScore": float(raw.get("rrfScore") or 0.0),
                    "faissRank": raw.get("faissRank"),
                    "faissScore": raw.get("faissScore"),
                    "bm25Rank": raw.get("bm25Rank"),
                    "bm25Score": raw.get("bm25Score"),
                }
            )
        return prepared

    @staticmethod
    def _validate_scores(scores: Sequence[float], expected: int) -> None:
        if len(scores) != expected:
            raise rerank_failed(
                "Rerank 输出数量与候选不一致", f"expected={expected} actual={len(scores)}"
            )
        for value in scores:
            if isinstance(value, bool) or not isinstance(value, (int, float)):
                raise rerank_failed("Rerank 输出包含非法分数")
            if not math.isfinite(float(value)):
                raise rerank_failed("Rerank 输出包含非有限数值")


_singleton_lock = threading.Lock()
_singletons: dict[tuple[Any, ...], RerankService] = {}


def get_rerank_service(settings: Settings) -> RerankService:
    """按配置复用同一实例，避免每个请求重复加载模型。"""
    key = (
        settings.rerank_enabled,
        settings.rerank_model,
        settings.rerank_model_path,
        settings.rerank_device,
        settings.rerank_threads,
    )
    with _singleton_lock:
        service = _singletons.get(key)
        if service is None:
            service = RerankService(settings)
            _singletons[key] = service
        return service


def reset_rerank_singletons() -> None:
    """仅供测试清理进程级缓存。"""
    with _singleton_lock:
        _singletons.clear()
