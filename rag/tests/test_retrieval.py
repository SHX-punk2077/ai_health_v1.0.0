"""索引编排与向量检索测试：Go 用内存假客户端，编码器用 FakeEncoder。"""

from __future__ import annotations

import json
from pathlib import Path
from typing import Any

import pytest
from fastapi.testclient import TestClient

from app.config import Settings
from app.main import create_app
from app.services.index_service import IndexService
from app.utils.errors import RagError
from tests.fakes import FakeEncoder, build_legacy_vector_index

TOKEN = "test-internal-token"
HEADERS = {"X-Internal-Token": TOKEN}
MODEL = "fake-encoder-v1"
DIMENSION = 8


def _chunk(chunk_id: int, text: str, *, document_id: int = 1, version: int = 1) -> dict[str, Any]:
    import hashlib

    return {
        "chunkId": str(chunk_id),
        "documentId": str(document_id),
        "documentVersion": version,
        "chunkIndex": chunk_id - 1,
        "content": text,
        "contentHash": hashlib.sha256(text.encode("utf-8")).hexdigest(),
        "tokenCount": len(text),
    }


class FakeGoClient:
    """模拟 Go 侧索引版本与切片校验，行为与内部接口契约一致。"""

    def __init__(self, chunks: list[dict[str, Any]] | None = None) -> None:
        self.chunks: dict[int, dict[str, Any]] = {
            int(item["chunkId"]): dict(item) for item in (chunks or [])
        }
        self.versions: dict[int, dict[str, Any]] = {}
        self.active_id: int | None = None
        self.next_id = 1
        self.fail_calls: list[int] = []
        self.report_calls: list[dict[str, Any]] = []

    def create_index_version(
        self, *, embedding_model: str, dimension: int, config: dict[str, Any]
    ) -> dict[str, Any]:
        version_id = self.next_id
        self.next_id += 1
        self.versions[version_id] = {
            "indexVersionId": str(version_id),
            "scope": "public",
            "status": "building",
            "embeddingModel": embedding_model,
            "embeddingDimension": dimension,
            "chunkCount": 0,
            "faissPath": "",
            "bm25Path": "",
            "checksum": "",
            "config": dict(config),
        }
        return self.versions[version_id]

    def list_build_chunks(self, *, scope: str, after_id: int, limit: int) -> dict[str, Any]:
        ids = sorted(self.chunks)
        page = [i for i in ids if i > after_id][:limit]
        return {
            "items": [self.chunks[i] for i in page],
            "nextAfterId": str(page[-1]) if len(page) == limit else "0",
        }

    def report_build_result(
        self,
        version_id: int,
        *,
        chunk_count: int,
        faiss_path: str,
        bm25_path: str,
        checksum: str,
    ) -> dict[str, Any]:
        version = self.versions[version_id]
        if version["status"] != "building":
            raise RagError("PERSIST_FAILED", 502, "版本不是 building")
        if faiss_path != f"public/{version_id}/faiss.index":
            raise RagError("PERSIST_FAILED", 502, "索引路径不合法")
        if bm25_path != f"public/{version_id}/bm25.index":
            raise RagError("PERSIST_FAILED", 502, "BM25 路径不合法")
        if len(checksum) != 64:
            raise RagError("PERSIST_FAILED", 502, "checksum 不合法")
        version.update(
            {
                "chunkCount": chunk_count,
                "faissPath": faiss_path,
                "bm25Path": bm25_path,
                "checksum": checksum,
            }
        )
        self.report_calls.append(dict(version))
        return version

    def activate_index_version(self, version_id: int) -> dict[str, Any]:
        version = self.versions[version_id]
        if not version["faissPath"] or not version["bm25Path"] or not version["checksum"]:
            raise RagError("PERSIST_FAILED", 502, "产物未就绪：必须同时具备 faiss/bm25/checksum")
        if self.active_id is not None and self.active_id != version_id:
            self.versions[self.active_id]["status"] = "retired"
        version["status"] = "active"
        self.active_id = version_id
        return version

    def fail_index_version(self, version_id: int) -> dict[str, Any]:
        self.fail_calls.append(version_id)
        version = self.versions[version_id]
        if version["status"] == "building":
            version["status"] = "failed"
        return version

    def get_active_index_version(self, scope: str) -> dict[str, Any] | None:
        return self.versions[self.active_id] if self.active_id else None

    def validate_chunks(self, *, scope: str, refs: list[dict[str, Any]]) -> dict[str, Any]:
        items: list[dict[str, Any]] = []
        rejected: list[str] = []
        for ref in refs:
            current = self.chunks.get(int(ref["chunkId"]))
            if (
                current is None
                or current["documentVersion"] != ref["documentVersion"]
                or current["contentHash"] != ref["contentHash"]
            ):
                rejected.append(ref["chunkId"])
                continue
            items.append(current)
        return {
            "items": items,
            "rejectedCount": len(rejected),
            "rejectedIds": rejected,
        }


def _settings(tmp_path: Path, **overrides: Any) -> Settings:
    base: dict[str, Any] = {
        "internal_token": TOKEN,
        "embedding_model": MODEL,
        "embedding_dimension": DIMENSION,
        "embedding_batch_size": 2,
        "index_root": str(tmp_path / "indexes"),
        "retrieval_max_query_chars": 100,
        "retrieval_max_top_k": 20,
    }
    base.update(overrides)
    return Settings(**base)


def _service(
    tmp_path: Path, client: FakeGoClient, **overrides: Any
) -> tuple[IndexService, Settings]:
    settings = _settings(tmp_path, **overrides)
    encoder = FakeEncoder(dimension=DIMENSION, model_name=MODEL)
    return IndexService(settings, client, encoder_factory=lambda: encoder), settings


def _sample_chunks() -> list[dict[str, Any]]:
    return [
        _chunk(11, "高血压患者应减少钠盐摄入并规律监测血压。"),
        _chunk(12, "规律的有氧运动有助于降低收缩压。"),
        _chunk(13, "血糖指标需要结合空腹与餐后数值综合理解。", document_id=2),
    ]


def test_build_public_index_activates_version(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, settings = _service(tmp_path, client)

    summary = service.build_public_index()

    assert summary["scope"] == "public"
    assert summary["status"] == "active"
    assert summary["indexVersionId"] == "1"
    assert summary["chunkCount"] == 3
    assert summary["dimension"] == DIMENSION
    assert summary["metric"] == "cosine"
    assert summary["embedSeconds"] >= 0
    assert summary["buildSeconds"] >= 0
    assert summary["indexBytes"] > 0
    assert client.active_id == 1
    assert client.report_calls[0]["faissPath"] == "public/1/faiss.index"
    assert client.report_calls[0]["bm25Path"] == "public/1/bm25.index"
    assert summary["indexKind"] == "hybrid"
    assert summary["bm25Path"] == "public/1/bm25.index"
    assert summary["bm25Bytes"] > 0

    folder = settings.index_root_path / "public" / "1"
    assert (folder / "faiss.index").is_file()
    assert (folder / "bm25.index").is_file()
    assert (folder / "id_map.json").is_file()
    manifest = json.loads((folder / "manifest.json").read_text("utf-8"))
    assert manifest["indexVersionId"] == 1
    assert manifest["chunkCount"] == 3
    assert manifest["embeddingModel"] == MODEL
    assert manifest["dimension"] == DIMENSION
    assert manifest["metric"] == "cosine"
    assert manifest["indexType"] == "IndexIDMap2(IndexFlatIP)"
    assert manifest["indexKind"] == "hybrid"
    assert manifest["bm25File"] == "bm25.index"
    assert manifest["bm25"]["k1"] == 1.5
    assert manifest["fingerprint"]["modelSha256"] == "a" * 64


def test_build_without_eligible_chunks_marks_version_failed(tmp_path: Path) -> None:
    client = FakeGoClient([])
    service, settings = _service(tmp_path, client)

    with pytest.raises(RagError) as excinfo:
        service.build_public_index()
    assert excinfo.value.code == "NO_ELIGIBLE_CHUNKS"
    assert client.fail_calls == [1]
    assert client.versions[1]["status"] == "failed"
    assert client.active_id is None
    assert not (settings.index_root_path / "public" / "1").exists()


def test_build_report_failure_marks_version_failed(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, settings = _service(tmp_path, client)
    client.report_build_result = lambda *args, **kwargs: (_ for _ in ()).throw(  # type: ignore[method-assign]
        RagError("PERSIST_FAILED", 502, "Go 拒绝回写")
    )

    with pytest.raises(RagError) as excinfo:
        service.build_public_index()
    assert excinfo.value.code == "PERSIST_FAILED"
    assert client.fail_calls == [1]
    assert client.active_id is None
    # 已生成的产物留在版本目录中，但版本未激活，检索不会加载它。
    assert (settings.index_root_path / "public" / "1" / "faiss.index").is_file()


def test_search_returns_validated_hits_sorted_by_score(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    service.build_public_index()

    result = service.search(query="高血压日常注意什么？", top_k=3)

    assert result["indexVersionId"] == "1"
    assert result["metric"] == "cosine"
    assert result["topK"] == 3
    assert result["returned"] == 3
    assert result["rejectedCount"] == 0
    scores = [hit["score"] for hit in result["hits"]]
    assert scores == sorted(scores, reverse=True)
    assert {hit["chunkId"] for hit in result["hits"]} == {"11", "12", "13"}
    assert all(hit["content"] for hit in result["hits"])


def test_search_drops_chunks_go_rejects(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    service.build_public_index()

    # 文档下架 / 版本推进：Go 侧切片表已更新，索引仍是旧产物。
    client.chunks.pop(11)

    result = service.search(query="高血压", top_k=3)

    assert {hit["chunkId"] for hit in result["hits"]} == {"12", "13"}
    assert result["returned"] == 2
    assert result["rejectedCount"] == 1


def test_search_without_active_index_is_unavailable(tmp_path: Path) -> None:
    service, _ = _service(tmp_path, FakeGoClient(_sample_chunks()))
    with pytest.raises(RagError) as excinfo:
        service.search(query="高血压", top_k=3)
    assert excinfo.value.code == "INDEX_UNAVAILABLE"


def test_search_rejects_parameter_errors(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    service.build_public_index()

    for query, top_k in (("   ", 3), ("高血压", 0), ("高血压", 21), ("长" * 101, 3)):
        with pytest.raises(RagError) as excinfo:
            service.search(query=query, top_k=top_k)
        assert excinfo.value.code == "INVALID_PARAM"


def test_search_rejects_dimension_mismatch(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    service.build_public_index()

    other = IndexService(
        _settings(tmp_path, embedding_dimension=16),
        client,
        encoder_factory=lambda: FakeEncoder(dimension=16, model_name=MODEL),
    )
    with pytest.raises(RagError) as excinfo:
        other.search(query="高血压", top_k=3)
    assert excinfo.value.code == "INDEX_UNAVAILABLE"


def test_search_rejects_tampered_artifacts(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, settings = _service(tmp_path, client)
    service.build_public_index()

    id_map = settings.index_root_path / "public" / "1" / "id_map.json"
    payload = json.loads(id_map.read_text("utf-8"))
    payload["entries"][0]["contentHash"] = "0" * 64
    id_map.write_text(json.dumps(payload), "utf-8")

    with pytest.raises(RagError) as excinfo:
        service.search(query="高血压", top_k=3)
    assert excinfo.value.code == "INDEX_UNAVAILABLE"


def test_search_hybrid_keeps_both_channels(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    service.build_public_index()

    result = service.search_hybrid(query="高血压 低盐饮食", top_k=3)

    assert result["indexVersionId"] == "1"
    assert result["indexKind"] == "hybrid"
    assert result["fingerprintStatus"] == "verified"
    assert result["rrfK"] == 60
    assert result["faissTopN"] == 40
    assert result["bm25TopN"] == 40
    assert result["topK"] == 3
    assert result["candidateCount"] >= 1
    assert len(result["hits"]) <= 3
    hit = result["hits"][0]
    # 关键词通道只命中 chunk 11（其余切片没有这些词），因此它两路都有名次且排第一
    assert hit["chunkId"] == "11"
    assert hit["bm25Rank"] is not None and hit["bm25Score"] > 0
    assert hit["faissRank"] is not None
    assert hit["rrfScore"] > 0
    assert hit["content"]
    # 只被向量通道命中的切片，关键词通道字段必须是 None 而不是 0
    for other in result["hits"][1:]:
        assert other["bm25Rank"] is None and other["bm25Score"] is None


def test_search_hybrid_drops_chunks_go_rejects(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    service.build_public_index()
    client.chunks.pop(11)

    result = service.search_hybrid(query="高血压 低盐饮食", top_k=3)

    assert all(hit["chunkId"] != "11" for hit in result["hits"])
    assert result["rejectedCount"] >= 1


def test_search_bm25_returns_keyword_ranks(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    service.build_public_index()

    result = service.search_bm25(query="血压", top_k=3)

    assert result["indexKind"] == "hybrid"
    assert result["returned"] == len(result["hits"])
    assert result["hits"], "BM25 应命中含「血压」的切片"
    ranks = [hit["bm25Rank"] for hit in result["hits"]]
    assert ranks == sorted(ranks)
    assert result["hits"][0]["bm25Score"] > 0


def test_http_build_and_vector_search(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    app = create_app(
        _settings(tmp_path), client=client, index_service=service
    )
    http = TestClient(app)

    assert http.post("/internal/v1/index/build").status_code == 401

    built = http.post("/internal/v1/index/build", headers=HEADERS)
    assert built.status_code == 200
    body = built.json()
    assert body["status"] == "active"
    assert body["chunkCount"] == 3
    assert body["checksum"]

    found = http.post(
        "/internal/v1/retrieval/vector",
        headers=HEADERS,
        json={"query": "高血压患者如何运动？", "topK": 2},
    )
    assert found.status_code == 200
    payload = found.json()
    assert payload["returned"] == 2
    assert len(payload["hits"]) == 2
    assert payload["hits"][0]["score"] >= payload["hits"][1]["score"]

    empty = http.post(
        "/internal/v1/retrieval/vector",
        headers=HEADERS,
        json={"query": "", "topK": 2},
    )
    assert empty.status_code == 400
    assert empty.json()["code"] == "INVALID_PARAM"


def test_http_hybrid_and_bm25_endpoints(tmp_path: Path) -> None:
    client = FakeGoClient(_sample_chunks())
    service, _ = _service(tmp_path, client)
    app = create_app(_settings(tmp_path), client=client, index_service=service)
    http = TestClient(app)
    http.post("/internal/v1/index/build", headers=HEADERS)

    # 未带内部令牌一律 401（fail-closed）
    assert http.post("/internal/v1/retrieval/hybrid", json={"query": "x"}).status_code == 401
    assert http.post("/internal/v1/retrieval/bm25", json={"query": "x"}).status_code == 401

    hybrid = http.post(
        "/internal/v1/retrieval/hybrid",
        headers=HEADERS,
        json={"query": "高血压 低盐饮食", "topK": 2},
    )
    assert hybrid.status_code == 200
    body = hybrid.json()
    assert body["indexKind"] == "hybrid"
    assert body["hits"][0]["rrfScore"] > 0
    assert body["rrfK"] == 60

    bm25 = http.post(
        "/internal/v1/retrieval/bm25",
        headers=HEADERS,
        json={"query": "血压", "topK": 2},
    )
    assert bm25.status_code == 200
    assert bm25.json()["hits"][0]["bm25Rank"] == 1

    bad = http.post(
        "/internal/v1/retrieval/hybrid",
        headers=HEADERS,
        json={"query": "高血压", "topK": 0},
    )
    assert bad.status_code == 400
    assert bad.json()["code"] == "INVALID_PARAM"


def test_hybrid_search_degrades_for_legacy_vector_index(tmp_path: Path) -> None:
    """legacy 纯向量 active 索引：hybrid 检索降级为向量单路，HTTP 返回 200 而不是 503。"""
    chunks = [
        _chunk(21, "高血压患者应减少钠盐摄入并规律监测血压。", document_id=3, version=2),
        _chunk(22, "规律的有氧运动有助于降低收缩压。", document_id=3, version=2),
        _chunk(23, "血糖指标需要结合空腹与餐后数值综合理解。", document_id=4, version=2),
    ]
    client = FakeGoClient(chunks)
    service, settings = _service(tmp_path, client)
    legacy = build_legacy_vector_index(
        settings.index_root_path,
        version_id=1,
        items=[
            (int(chunk["chunkId"]), chunk["content"], int(chunk["documentId"]), chunk["documentVersion"])
            for chunk in chunks
        ],
        encoder=FakeEncoder(dimension=DIMENSION, model_name=MODEL),
    )
    client.versions[1] = {
        "indexVersionId": "1",
        "scope": "public",
        "status": "active",
        "embeddingModel": MODEL,
        "embeddingDimension": DIMENSION,
        "chunkCount": 3,
        "faissPath": legacy["faissPath"],
        "bm25Path": None,
        "checksum": legacy["checksum"],
        "config": {},
    }
    client.active_id = 1

    result = service.search_hybrid(query="高血压 低盐饮食", top_k=2)

    assert result["indexVersionId"] == "1"
    assert result["indexKind"] == "vector"
    assert result["fingerprintStatus"] == "legacy"
    assert result["candidateCount"] >= 1
    assert 1 <= len(result["hits"]) <= 2
    for hit in result["hits"]:
        assert hit["bm25Rank"] is None and hit["bm25Score"] is None
        assert hit["faissRank"] is not None and hit["faissScore"] is not None
        assert hit["rrfScore"] > 0
        assert hit["content"]

    app = create_app(_settings(tmp_path), client=client, index_service=service)
    http = TestClient(app)
    resp = http.post(
        "/internal/v1/retrieval/hybrid",
        headers=HEADERS,
        json={"query": "高血压", "topK": 2},
    )
    assert resp.status_code == 200
    assert resp.json()["indexKind"] == "vector"
