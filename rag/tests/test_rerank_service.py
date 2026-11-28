"""RerankService 单测：用 FakeCrossEncoder，不加载真实模型。"""

from __future__ import annotations

import time
from pathlib import Path
from typing import Any

import pytest

from app.config import Settings
from app.rerank.service import (
    STATE_FAILED,
    STATE_READY,
    STATE_UNLOADED,
    RerankService,
    get_rerank_service,
    reset_rerank_singletons,
)
from app.utils.errors import RagError
from tests.fakes import FakeCrossEncoder


def _settings(**overrides: Any) -> Settings:
    base: dict[str, Any] = {
        "internal_token": "t",
        "rerank_max_candidates": 5,
        "rerank_default_top_k": 3,
        "rerank_max_top_k": 3,
        "rerank_max_document_chars": 16,
        "rerank_batch_size": 4,
        "rerank_timeout_seconds": 2.0,
    }
    base.update(overrides)
    return Settings(**base)


def _candidate(
    chunk_id: str,
    content: str,
    *,
    rrf_rank: int = 1,
    rrf_score: float = 0.03,
    **extra: Any,
) -> dict[str, Any]:
    payload: dict[str, Any] = {
        "chunkId": chunk_id,
        "content": content,
        "rrfRank": rrf_rank,
        "rrfScore": rrf_score,
    }
    payload.update(extra)
    return payload


def _service(model: FakeCrossEncoder, **overrides: Any) -> RerankService:
    return RerankService(_settings(**overrides), model=model)


def _expect(code: str, func: Any, *args: Any, **kwargs: Any) -> RagError:
    with pytest.raises(RagError) as excinfo:
        func(*args, **kwargs)
    assert excinfo.value.code == code, excinfo.value.message
    return excinfo.value


def test_rerank_sorts_by_score_and_keeps_original_ranks() -> None:
    scores = {"a": 1.0, "b": 5.0, "c": -2.0}
    model = FakeCrossEncoder(lambda _q, doc: scores[doc])
    service = _service(model)
    candidates = [
        _candidate("11", "a", rrf_rank=1, rrf_score=0.05, faissRank=1, bm25Rank=None, bm25Score=None),
        _candidate("12", "b", rrf_rank=2, rrf_score=0.04, faissRank=None, bm25Rank=1),
        _candidate("13", "c", rrf_rank=3, rrf_score=0.03),
    ]

    result = service.rerank(query="高血压怎么运动", candidates=candidates, top_k=3)

    assert [item["chunkId"] for item in result["items"]] == ["12", "11", "13"]
    assert [item["rerankRank"] for item in result["items"]] == [1, 2, 3]
    assert [item["rerankScore"] for item in result["items"]] == [5.0, 1.0, -2.0]
    # RRF 原始信息必须原样保留，便于对比排序变化
    assert [item["rrfRank"] for item in result["items"]] == [2, 1, 3]
    assert [item["rrfScore"] for item in result["items"]] == [0.04, 0.05, 0.03]
    by_id = {item["chunkId"]: item for item in result["items"]}
    assert by_id["11"]["faissRank"] == 1 and by_id["11"]["bm25Rank"] is None
    assert by_id["11"]["documentId"] is None and by_id["11"]["documentVersion"] is None
    assert by_id["12"]["faissRank"] is None and by_id["12"]["bm25Rank"] == 1
    assert result["model"] == "fake-reranker-v1"
    assert result["candidateCount"] == 3
    assert result["returnedCount"] == 3
    assert result["scoringMode"] == "cross-encoder"
    assert result["truncatedCount"] == 0
    assert model.calls[0]["query"] == "高血压怎么运动"
    assert model.calls[0]["batch_size"] == 4


def test_rerank_returns_top_k_only() -> None:
    model = FakeCrossEncoder(lambda _q, doc: float(len(doc)))
    service = _service(model)
    candidates = [_candidate(str(i), "x" * i, rrf_rank=i) for i in (1, 2, 3, 4)]

    result = service.rerank(query="q", candidates=candidates, top_k=2)

    assert result["returnedCount"] == 2
    assert [item["chunkId"] for item in result["items"]] == ["4", "3"]
    assert result["candidateCount"] == 4


def test_rerank_truncates_only_model_input_but_returns_full_content() -> None:
    model = FakeCrossEncoder(lambda _q, _doc: 0.5)
    service = _service(model, rerank_max_document_chars=16)
    long_text = "高血压" * 40

    result = service.rerank(
        query="q", candidates=[_candidate("7", long_text)], top_k=1
    )

    assert result["truncatedCount"] == 1
    assert len(model.calls[0]["documents"][0]) == 16
    assert result["items"][0]["content"] == long_text


def test_rerank_is_stable_on_equal_scores_and_prefers_rrf_rank() -> None:
    model = FakeCrossEncoder(lambda _q, _doc: 0.0)
    service = _service(model)
    candidates = [
        _candidate("21", "a", rrf_rank=3),
        _candidate("22", "b", rrf_rank=1),
        _candidate("23", "c", rrf_rank=2),
    ]

    result = service.rerank(query="q", candidates=candidates, top_k=3)

    assert [item["chunkId"] for item in result["items"]] == ["22", "23", "21"]


def test_rerank_empty_candidates_returns_empty_without_loading_model() -> None:
    model = FakeCrossEncoder()
    service = _service(model)

    result = service.rerank(query="q", candidates=[], top_k=3)

    assert result["items"] == []
    assert result["candidateCount"] == 0
    assert result["returnedCount"] == 0
    assert model.load_calls == 0
    assert model.calls == []


@pytest.mark.parametrize(
    ("query", "top_k", "candidates", "message"),
    [
        ("   ", 1, [_candidate("1", "a")], "query 不能为空"),
        ("q" * 501, 1, [_candidate("1", "a")], "query 超过长度上限"),
        ("q", 0, [_candidate("1", "a")], "topK 必须在"),
        ("q", 4, [_candidate("1", "a")], "topK 必须在"),
        ("q", 2, [_candidate("1", "a", rrf_rank=1)], "topK 不能超过候选数量"),
        (
            "q",
            1,
            [_candidate(str(i), "a", rrf_rank=i) for i in range(1, 7)],
            "候选数量超过上限",
        ),
        ("q", 1, [_candidate("0", "a")], "候选 chunkId 必须是正整数"),
        ("q", 1, [_candidate("x1", "a")], "候选 chunkId 必须是正整数"),
        ("q", 2, [_candidate("1", "a"), _candidate("01", "b", rrf_rank=2)], "不能重复"),
        ("q", 1, [_candidate("1", "   ")], "候选正文不能为空"),
        ("q", 1, [_candidate("1", "a", rrf_rank=0)], "rrfRank 必须从 1 开始"),
    ],
)
def test_rerank_rejects_invalid_params(
    query: str, top_k: int, candidates: list[dict[str, Any]], message: str
) -> None:
    model = FakeCrossEncoder()
    service = _service(model)

    error = _expect("INVALID_PARAM", service.rerank, query=query, candidates=candidates, top_k=top_k)

    assert message in error.message
    assert model.calls == []


def test_rerank_rejects_score_count_mismatch() -> None:
    model = FakeCrossEncoder(outputs=[1.0])
    service = _service(model)

    error = _expect(
        "RERANK_FAILED",
        service.rerank,
        query="q",
        candidates=[_candidate("1", "a"), _candidate("2", "b", rrf_rank=2)],
        top_k=1,
    )

    assert "数量" in error.message
    assert service.status()["state"] == STATE_READY


@pytest.mark.parametrize("bad", [float("nan"), float("inf"), float("-inf")])
def test_rerank_rejects_non_finite_scores(bad: float) -> None:
    model = FakeCrossEncoder(outputs=[bad])
    service = _service(model)

    _expect(
        "RERANK_FAILED",
        service.rerank,
        query="q",
        candidates=[_candidate("1", "a")],
        top_k=1,
    )


def test_rerank_wraps_model_error_as_failed() -> None:
    model = FakeCrossEncoder(score_error=RuntimeError("onnx boom"))
    service = _service(model)

    error = _expect(
        "RERANK_FAILED", service.rerank, query="q", candidates=[_candidate("1", "a")], top_k=1
    )

    assert "onnx boom" in (error.detail or "")


def test_rerank_timeout_is_reported_and_state_stays_ready() -> None:
    model = FakeCrossEncoder(lambda _q, _d: 1.0, delay=0.4)
    service = _service(model, rerank_timeout_seconds=0.05)

    started = time.perf_counter()
    _expect("RERANK_TIMEOUT", service.rerank, query="q", candidates=[_candidate("1", "a")], top_k=1)
    assert time.perf_counter() - started < 0.35
    assert service.status()["state"] == STATE_READY


def test_rerank_disabled_rejects_requests() -> None:
    model = FakeCrossEncoder()
    service = _service(model, rerank_enabled=False)

    _expect("RERANK_UNAVAILABLE", service.rerank, query="q", candidates=[_candidate("1", "a")], top_k=1)
    assert service.status()["enabled"] is False
    assert service.status()["state"] == "disabled"
    assert model.calls == []


def test_rerank_missing_model_dir_marks_state_failed(tmp_path: Path) -> None:
    service = RerankService(_settings(), model_dir=tmp_path / "missing")

    error = _expect(
        "RERANK_UNAVAILABLE", service.rerank, query="q", candidates=[_candidate("1", "a")], top_k=1
    )

    assert "模型目录不存在" in (error.detail or "")
    status = service.status()
    assert status["state"] == STATE_FAILED
    assert status["ready"] is False
    assert "FileNotFoundError" in (status["lastError"] or "")


def test_rerank_model_loaded_once_across_requests(monkeypatch: pytest.MonkeyPatch) -> None:
    fake = FakeCrossEncoder(lambda _q, _d: 1.0)
    service = RerankService(_settings())
    monkeypatch.setattr(service, "_create_model", lambda: fake)

    for _ in range(3):
        service.rerank(query="q", candidates=[_candidate("1", "a")], top_k=1)

    assert fake.load_calls == 1
    assert service.status()["state"] == STATE_READY
    assert service.status()["loadSeconds"] >= 0.0


def test_preload_async_failure_does_not_raise(monkeypatch: pytest.MonkeyPatch) -> None:
    service = RerankService(_settings())

    def boom() -> Any:
        raise RuntimeError("disk gone")

    monkeypatch.setattr(service, "_create_model", boom)
    service.preload_async()

    deadline = time.perf_counter() + 3.0
    while service.status()["state"] != STATE_FAILED and time.perf_counter() < deadline:
        time.sleep(0.01)
    status = service.status()
    assert status["state"] == STATE_FAILED
    assert "disk gone" in (status["lastError"] or "")


def test_get_rerank_service_reuses_instance_by_config() -> None:
    reset_rerank_singletons()
    try:
        first = get_rerank_service(_settings())
        second = get_rerank_service(_settings())
        other = get_rerank_service(_settings(rerank_model="BAAI/other"))
        assert first is second
        assert first is not other
    finally:
        reset_rerank_singletons()


def test_status_reports_configurable_limits() -> None:
    service = RerankService(_settings())

    status = service.status()

    assert status["state"] == STATE_UNLOADED
    assert status["model"] == "BAAI/bge-reranker-base"
    assert status["candidateLimit"] == 5
    assert status["defaultTopK"] == 3
    assert status["maxTopK"] == 3
    assert status["maxDocumentChars"] == 16
    assert status["timeoutSeconds"] == 2.0
