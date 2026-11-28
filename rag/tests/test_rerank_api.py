"""Rerank HTTP 接口测试：认证、参数校验、响应字段与降级错误码。"""

from __future__ import annotations

from pathlib import Path
from typing import Any

import pytest
from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.rerank.service import RerankService
from tests.fakes import FakeCrossEncoder

TOKEN = "test-internal-token"
HEADERS = {"X-Internal-Token": TOKEN}


def _settings(**overrides: Any) -> Settings:
    base: dict[str, Any] = {
        "internal_token": TOKEN,
        "rerank_max_candidates": 5,
        "rerank_default_top_k": 2,
        "rerank_max_top_k": 3,
    }
    base.update(overrides)
    return Settings(**base)


def _client(service: RerankService) -> TestClient:
    app = create_app(service._settings, client=object(), rerank_service=service)
    return TestClient(app)


def _candidate(chunk_id: str, content: str, *, rank: int = 1) -> dict[str, Any]:
    return {
        "chunkId": chunk_id,
        "content": content,
        "rrfRank": rank,
        "rrfScore": 0.5 / rank,
        "faissRank": rank,
        "faissScore": 0.6,
        "bm25Rank": None,
        "bm25Score": None,
    }


def _body(**overrides: Any) -> dict[str, Any]:
    payload: dict[str, Any] = {
        "query": "高血压患者日常运动需要注意什么",
        "candidates": [
            _candidate("11", "高血压患者应避免剧烈运动。", rank=1),
            _candidate("12", "糖尿病患者监测血糖。", rank=2),
        ],
        "topK": 2,
    }
    payload.update(overrides)
    return payload


@pytest.fixture()
def service() -> RerankService:
    scores = {"高血压患者应避免剧烈运动。": 4.2, "糖尿病患者监测血糖。": -1.5}
    model = FakeCrossEncoder(lambda _q, doc: scores.get(doc, 0.0))
    return RerankService(_settings(), model=model)


@pytest.fixture()
def client(service: RerankService) -> TestClient:
    return _client(service)


def test_rerank_requires_internal_token(client: TestClient) -> None:
    response = client.post("/internal/v1/retrieval/rerank", json=_body())

    assert response.status_code == 401
    assert response.json()["code"] == "AUTH_FAILED"
    assert "token" not in response.text.lower()


def test_rerank_rejects_wrong_token(client: TestClient) -> None:
    response = client.post(
        "/internal/v1/retrieval/rerank",
        json=_body(),
        headers={"X-Internal-Token": "wrong"},
    )

    assert response.status_code == 401
    assert response.json()["code"] == "AUTH_FAILED"


def test_rerank_returns_ranked_items_with_all_fields(client: TestClient) -> None:
    response = client.post("/internal/v1/retrieval/rerank", json=_body(), headers=HEADERS)

    assert response.status_code == 200
    payload = response.json()
    assert payload["model"] == "fake-reranker-v1"
    assert payload["candidateCount"] == 2
    assert payload["returnedCount"] == 2
    assert payload["scoringMode"] == "cross-encoder"
    assert payload["truncatedCount"] == 0
    assert isinstance(payload["rerankMs"], float)
    first, second = payload["items"]
    assert first["chunkId"] == "11"
    assert first["rerankRank"] == 1
    assert first["rerankScore"] == 4.2
    assert first["rrfRank"] == 1
    assert first["rrfScore"] == 0.5
    assert first["faissRank"] == 1
    assert first["bm25Rank"] is None
    assert second["chunkId"] == "12"
    assert second["rerankRank"] == 2
    assert second["rerankScore"] == -1.5


def test_rerank_empty_candidates_returns_empty(client: TestClient) -> None:
    response = client.post(
        "/internal/v1/retrieval/rerank", json=_body(candidates=[]), headers=HEADERS
    )

    assert response.status_code == 200
    assert response.json()["items"] == []
    assert response.json()["candidateCount"] == 0


def test_rerank_rejects_too_many_candidates(client: TestClient) -> None:
    candidates = [_candidate(str(i), "正文", rank=i) for i in range(1, 7)]

    response = client.post(
        "/internal/v1/retrieval/rerank", json=_body(candidates=candidates), headers=HEADERS
    )

    assert response.status_code == 400
    assert response.json()["code"] == "INVALID_PARAM"
    assert "候选数量超过上限" in response.json()["message"]


def test_rerank_rejects_top_k_out_of_range(client: TestClient) -> None:
    response = client.post(
        "/internal/v1/retrieval/rerank", json=_body(topK=9), headers=HEADERS
    )

    assert response.status_code == 400
    assert response.json()["code"] == "INVALID_PARAM"


def test_rerank_rejects_missing_query_field(client: TestClient) -> None:
    body = _body()
    body.pop("query")

    response = client.post("/internal/v1/retrieval/rerank", json=body, headers=HEADERS)

    assert response.status_code == 422


def test_rerank_returns_503_when_model_missing(tmp_path: Path) -> None:
    service = RerankService(_settings(), model_dir=tmp_path / "no-model")
    client = _client(service)

    response = client.post("/internal/v1/retrieval/rerank", json=_body(), headers=HEADERS)

    assert response.status_code == 503
    assert response.json()["code"] == "RERANK_UNAVAILABLE"
    status = client.get("/internal/v1/rerank/status", headers=HEADERS).json()
    assert status["state"] == "failed"
    assert status["ready"] is False


def test_rerank_returns_503_when_disabled() -> None:
    model = FakeCrossEncoder()
    service = RerankService(_settings(rerank_enabled=False), model=model)
    client = _client(service)

    response = client.post("/internal/v1/retrieval/rerank", json=_body(), headers=HEADERS)

    assert response.status_code == 503
    assert response.json()["code"] == "RERANK_UNAVAILABLE"


def test_status_endpoint_requires_token_and_reports_state(client: TestClient) -> None:
    assert client.get("/internal/v1/rerank/status").status_code == 401

    response = client.get("/internal/v1/rerank/status", headers=HEADERS)

    assert response.status_code == 200
    payload = response.json()
    assert payload["state"] == "ready"
    assert payload["ready"] is True
    assert payload["model"] == "fake-reranker-v1"
    assert payload["device"] == "cpu"
    assert payload["candidateLimit"] == 5
    assert payload["maxTopK"] == 3
    assert payload["maxDocumentChars"] == 1024
    assert payload["timeoutSeconds"] == 10.0


def test_health_reports_rerank_state(client: TestClient) -> None:
    payload = client.get("/health").json()

    assert payload["status"] == "ok"
    assert payload["rerank"] == {"enabled": True, "ready": True, "state": "ready"}


def test_health_reports_disabled_rerank() -> None:
    service = RerankService(_settings(rerank_enabled=False), model=FakeCrossEncoder())
    client = _client(service)

    payload = client.get("/health").json()

    assert payload["rerank"] == {"enabled": False, "ready": False, "state": "disabled"}
