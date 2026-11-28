"""混合索引（FAISS + BM25）构建、持久化、校验与检索测试（不依赖真实模型与数据库）。"""

from __future__ import annotations

import json
import logging
from pathlib import Path

import pytest

from app.index import ActiveIndexCache, BuildChunk, build_index, load_index
from app.index.artifacts import BM25_FILE, FAISS_FILE, ID_MAP_FILE, MANIFEST_FILE
from app.index.bm25 import BM25_FILE as BM25_FILE_FROM_MODULE
from app.index.fingerprint import check_fingerprint
from app.index.paths import relative_bm25_path, relative_faiss_path, resolve_faiss_path
from app.utils.errors import RagError
from tests.fakes import FakeEncoder, build_legacy_vector_index


def _chunks(count: int = 3, base_id: int = 101) -> list[BuildChunk]:
    texts = [
        "高血压患者应低盐饮食，每天食盐不超过5克，并规律监测血压。",
        "空腹血糖和糖化血红蛋白是评估血糖控制的重要指标。",
        "运动强度可用心率判断，中等强度有氧运动每周至少150分钟。",
        "血脂异常与动脉粥样硬化相关，需要控制胆固醇和甘油三酯。",
        "低血糖表现为心慌、出汗、手抖，应及时补充含糖食物。",
    ]
    return [
        BuildChunk(
            chunk_id=base_id + i,
            document_id=7 + i // 2,
            document_version=2,
            content_hash=f"hash-{base_id + i}",
            content=texts[i % len(texts)],
        )
        for i in range(count)
    ]


def _build(tmp_path: Path, *, chunks: list[BuildChunk] | None = None, version_id: int = 3):
    encoder = FakeEncoder(dimension=8)
    result = build_index(
        root=tmp_path,
        scope="public",
        version_id=version_id,
        chunks=chunks or _chunks(),
        encoder=encoder,
    )
    return result, encoder


def _load(tmp_path: Path, result, encoder, **overrides):
    kwargs = {
        "version_id": result.index_version_id,
        "scope": "public",
        "stored_path": result.faiss_path,
        "dimension": encoder.dimension,
        "embedding_model": encoder.model_name,
        "expected_checksum": result.checksum,
        "stored_bm25_path": result.bm25_path,
        "current_fingerprint": encoder.fingerprint(),
    }
    kwargs.update(overrides)
    return load_index(tmp_path, **kwargs)


def _read_manifest(tmp_path: Path, version_id: int = 3) -> dict:
    return json.loads(
        (tmp_path / "public" / str(version_id) / MANIFEST_FILE).read_text(encoding="utf-8")
    )


def test_build_publishes_four_artifacts_and_hybrid_manifest(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    version_dir = tmp_path / "public" / str(result.index_version_id)

    assert (version_dir / FAISS_FILE).is_file()
    assert (version_dir / BM25_FILE).is_file()
    assert BM25_FILE == BM25_FILE_FROM_MODULE == "bm25.index"
    assert (version_dir / ID_MAP_FILE).is_file()
    assert (version_dir / MANIFEST_FILE).is_file()
    assert result.faiss_path == relative_faiss_path("public", 3) == "public/3/faiss.index"
    assert result.bm25_path == relative_bm25_path("public", 3) == "public/3/bm25.index"
    assert result.chunk_count == 3
    assert result.dimension == encoder.dimension
    assert result.metric == "cosine"
    assert len(result.checksum) == 64
    assert result.index_bytes > 0
    assert result.bm25_bytes > 0
    assert result.bm25_seconds >= 0

    manifest = _read_manifest(tmp_path)
    assert manifest["chunkCount"] == 3
    assert manifest["indexKind"] == "hybrid"
    assert manifest["metric"] == "cosine"
    assert manifest["indexType"] == "IndexIDMap2(IndexFlatIP)"
    assert manifest["embeddingModel"] == encoder.model_name
    assert manifest["checksum"] == result.checksum
    assert manifest["bm25File"] == "bm25.index"
    assert manifest["bm25"]["k1"] == 1.5
    assert manifest["bm25"]["b"] == 0.75
    assert manifest["bm25"]["tokenizerVersion"]
    assert manifest["fingerprint"]["modelSha256"] == "a" * 64
    assert manifest["fingerprint"]["dimension"] == encoder.dimension

    id_map = json.loads((version_dir / ID_MAP_FILE).read_text(encoding="utf-8"))
    assert [entry["chunkId"] for entry in id_map["entries"]] == [101, 102, 103]
    assert all(entry["faissId"] == entry["chunkId"] for entry in id_map["entries"])
    bm25 = json.loads((version_dir / BM25_FILE).read_text(encoding="utf-8"))
    assert [doc["chunkId"] for doc in bm25["documents"]] == [101, 102, 103]
    # 临时目录不得残留
    assert [p.name for p in (tmp_path / ".tmp").iterdir()] == []


def test_load_and_vector_search_returns_real_chunk_ids(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    loaded = _load(tmp_path, result, encoder)
    assert loaded.chunk_count == 3
    assert loaded.index_kind == "hybrid"
    assert loaded.fingerprint_status == "verified"

    query = encoder.encode_query("高血压患者为什么要低盐饮食？")
    hits = loaded.search(query, top_k=3)
    assert sorted(hit.chunk_id for hit in hits) == [101, 102, 103]
    assert [hit.score for hit in hits] == sorted((h.score for h in hits), reverse=True)
    by_id = {hit.chunk_id: hit for hit in hits}
    assert by_id[101].document_id == 7
    assert by_id[101].content_hash == "hash-101"
    assert all(hit.document_version == 2 for hit in hits)


def test_bm25_search_uses_same_chunk_set(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    loaded = _load(tmp_path, result, encoder)
    hits = loaded.bm25_search("低盐饮食", top_k=3)
    assert hits, "BM25 应能命中含关键词的切片"
    assert hits[0].chunk_id == 101
    assert hits[0].score > 0
    assert all(hit.chunk_id in {101, 102, 103} for hit in hits)
    # 无匹配词返回空列表而不是报错
    assert loaded.bm25_search("冠状动脉搭桥术后康复", top_k=3) == []


def test_hybrid_search_merges_channels_and_keeps_ranks(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    loaded = _load(tmp_path, result, encoder)
    query = "高血压低盐饮食"
    candidates = loaded.search_hybrid(
        query,
        encoder.encode_query(query),
        faiss_top_n=5,
        bm25_top_n=5,
        rrf_k=60,
        max_candidates=10,
    )
    assert candidates
    assert [c.rrf_score for c in candidates] == sorted((c.rrf_score for c in candidates), reverse=True)
    assert {c.chunk_id for c in candidates} <= {101, 102, 103}
    for candidate in candidates:
        if candidate.faiss_rank is None:
            assert candidate.faiss_score is None
        else:
            assert candidate.faiss_score is not None
        if candidate.bm25_rank is None:
            assert candidate.bm25_score is None
        else:
            assert candidate.bm25_score is not None
    # 同分时按 chunk_id 升序，保证稳定
    for left, right in zip(candidates, candidates[1:]):
        if left.rrf_score == right.rrf_score:
            assert left.chunk_id < right.chunk_id


def test_checksum_tamper_is_rejected(tmp_path: Path) -> None:
    for name in (FAISS_FILE, BM25_FILE):
        result, encoder = _build(tmp_path, version_id=3 if name == FAISS_FILE else 4)
        target = tmp_path / "public" / str(result.index_version_id) / name
        target.write_bytes(target.read_bytes() + b"tampered")
        with pytest.raises(RagError) as exc_info:
            _load(tmp_path, result, encoder)
        assert exc_info.value.code == "INDEX_UNAVAILABLE"


def test_bm25_file_missing_or_path_mismatch_is_rejected(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    (tmp_path / "public" / "3" / BM25_FILE).unlink()
    with pytest.raises(RagError) as exc_info:
        _load(tmp_path, result, encoder)
    assert exc_info.value.code == "INDEX_UNAVAILABLE"

    result2, encoder2 = _build(tmp_path, version_id=4)
    with pytest.raises(RagError):
        _load(tmp_path, result2, encoder2, stored_bm25_path=None)
    with pytest.raises(RagError):
        _load(tmp_path, result2, encoder2, stored_bm25_path="public/3/bm25.index")


def test_fingerprint_mismatch_is_rejected(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    # 模型权重变了
    changed = dict(encoder.fingerprint())
    changed["modelSha256"] = "c" * 64
    with pytest.raises(RagError) as exc_info:
        _load(tmp_path, result, encoder, current_fingerprint=changed)
    assert exc_info.value.code == "INDEX_UNAVAILABLE"
    assert "modelSha256" in str(exc_info.value.detail or "") or "指纹" in str(exc_info.value)

    # tokenizer 变了
    changed = dict(encoder.fingerprint())
    changed["tokenizerSha256"] = "d" * 64
    with pytest.raises(RagError):
        _load(tmp_path, result, encoder, current_fingerprint=changed)

    # 预处理版本变了
    changed = dict(encoder.fingerprint())
    changed["preprocessVersion"] = "v999"
    with pytest.raises(RagError):
        _load(tmp_path, result, encoder, current_fingerprint=changed)

    # 没有当前指纹时拒绝（不能静默放行）
    with pytest.raises(RagError):
        _load(tmp_path, result, encoder, current_fingerprint=None)


def test_legacy_manifest_without_fingerprint_is_marked_legacy() -> None:
    current = FakeEncoder(dimension=8).fingerprint()
    assert check_fingerprint(None, current) == "legacy"
    assert check_fingerprint(current, current) == "verified"


def test_legacy_vector_index_hybrid_search_degrades(
    tmp_path: Path, caplog: pytest.LogCaptureFixture
) -> None:
    encoder = FakeEncoder(dimension=8)
    items = [
        (101, "高血压患者应低盐饮食并规律监测血压。", 7, 2),
        (102, "血糖控制需要结合空腹与餐后指标。", 8, 2),
        (103, "运动强度可用心率区间判断。", 8, 2),
    ]
    legacy = build_legacy_vector_index(tmp_path, version_id=9, items=items, encoder=encoder)
    version_dir = tmp_path / "public" / "9"
    assert (version_dir / FAISS_FILE).is_file()
    assert (version_dir / ID_MAP_FILE).is_file()
    assert (version_dir / MANIFEST_FILE).is_file()
    assert not (version_dir / BM25_FILE).exists()
    manifest = json.loads((version_dir / MANIFEST_FILE).read_text("utf-8"))
    assert "indexKind" not in manifest
    assert "fingerprint" not in manifest

    loaded = load_index(
        tmp_path,
        version_id=9,
        scope="public",
        stored_path=str(legacy["faissPath"]),
        dimension=encoder.dimension,
        embedding_model=encoder.model_name,
        expected_checksum=str(legacy["checksum"]),
        stored_bm25_path=None,
        bm25_k1=1.5,
        bm25_b=0.75,
        current_fingerprint=encoder.fingerprint(),
    )
    assert loaded.index_kind == "vector"
    assert loaded.bm25_path is None
    assert loaded.fingerprint_status == "legacy"
    assert loaded.chunk_count == 3

    query = encoder.encode_query("高血压低盐饮食")
    vector_hits = loaded.search(query, top_k=40)
    with caplog.at_level(logging.WARNING, logger="app.index.registry"):
        candidates = loaded.search_hybrid(
            "高血压 低盐饮食", query, faiss_top_n=40, bm25_top_n=40, rrf_k=60, max_candidates=100
        )
        again = loaded.search_hybrid(
            "高血压 低盐饮食", query, faiss_top_n=40, bm25_top_n=40, rrf_k=60, max_candidates=100
        )

    # 单路 RRF 不改变向量名次：候选顺序与 FAISS 顺序一致
    assert [c.chunk_id for c in candidates] == [h.chunk_id for h in vector_hits]
    assert [c.chunk_id for c in again] == [c.chunk_id for c in candidates]
    assert len(candidates) == 3
    assert [c.faiss_rank for c in candidates] == [1, 2, 3]
    assert all(c.bm25_rank is None and c.bm25_score is None for c in candidates)
    assert all(c.rrf_score > 0 for c in candidates)
    assert [c.rrf_score for c in candidates] == sorted(
        (c.rrf_score for c in candidates), reverse=True
    )
    # 降级提示只记一次，避免每个请求刷日志
    warnings = [r.getMessage() for r in caplog.records if r.levelno == logging.WARNING]
    assert len(warnings) == 1 and "降级" in warnings[0]

    # 显式关键词检索接口仍然拒绝：降级不伪造 BM25 结果
    with pytest.raises(RagError) as exc_info:
        loaded.bm25_search("高血压", top_k=3)
    assert exc_info.value.code == "INDEX_UNAVAILABLE"


def test_manifest_and_id_map_mismatch_is_rejected(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    manifest_path = tmp_path / "public" / "3" / MANIFEST_FILE
    manifest = _read_manifest(tmp_path)
    manifest["chunkCount"] = 99
    manifest_path.write_text(json.dumps(manifest, ensure_ascii=False), encoding="utf-8")
    with pytest.raises(RagError):
        _load(tmp_path, result, encoder)


def test_dimension_or_model_mismatch_is_rejected(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    with pytest.raises(RagError) as exc_info:
        _load(tmp_path, result, encoder, dimension=encoder.dimension + 4)
    assert exc_info.value.code == "INDEX_UNAVAILABLE"

    with pytest.raises(RagError):
        _load(tmp_path, result, encoder, embedding_model="other-model")


def test_missing_faiss_artifact_is_rejected(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path)
    (tmp_path / "public" / "3" / FAISS_FILE).unlink()
    with pytest.raises(RagError) as exc_info:
        _load(tmp_path, result, encoder)
    assert exc_info.value.code == "INDEX_UNAVAILABLE"


def test_stored_path_traversal_is_rejected(tmp_path: Path) -> None:
    for stored in (
        "../evil/faiss.index",
        "public/../../etc/faiss.index",
        "C:/windows/faiss.index",
        "public\\3\\faiss.index",
        "/abs/faiss.index",
        "",
    ):
        with pytest.raises(RagError):
            resolve_faiss_path(tmp_path, stored)


def test_build_rejects_empty_and_duplicate_chunks(tmp_path: Path) -> None:
    encoder = FakeEncoder(dimension=8)
    with pytest.raises(RagError) as exc_info:
        build_index(root=tmp_path, scope="public", version_id=3, chunks=[], encoder=encoder)
    assert exc_info.value.code == "NO_ELIGIBLE_CHUNKS"

    duplicated = [_chunks()[0], _chunks()[0]]
    with pytest.raises(RagError):
        build_index(root=tmp_path, scope="public", version_id=3, chunks=duplicated, encoder=encoder)
    assert not (tmp_path / "public" / "3").exists()


def test_build_failure_leaves_no_partial_artifacts(tmp_path: Path) -> None:
    class BoomEncoder(FakeEncoder):
        def encode_documents(self, texts):
            raise RuntimeError("inference failed")

    with pytest.raises(RuntimeError):
        build_index(
            root=tmp_path,
            scope="public",
            version_id=4,
            chunks=_chunks(),
            encoder=BoomEncoder(dimension=8),
        )
    assert not (tmp_path / "public" / "4").exists()
    assert list((tmp_path / ".tmp").iterdir()) == []


def test_bm25_failure_aborts_whole_version(tmp_path: Path, monkeypatch) -> None:
    """FAISS 已成功但 BM25 失败时，整个版本必须失败且不发布任何产物。"""
    import app.index.builder as builder_module

    def boom(docs, *, k1=1.5, b=0.75):
        raise RuntimeError("bm25 build failed")

    monkeypatch.setattr(builder_module, "build_bm25", boom)
    with pytest.raises(RuntimeError):
        build_index(
            root=tmp_path,
            scope="public",
            version_id=6,
            chunks=_chunks(),
            encoder=FakeEncoder(dimension=8),
        )
    assert not (tmp_path / "public" / "6").exists()
    assert list((tmp_path / ".tmp").iterdir()) == []


def test_existing_version_directory_is_not_overwritten(tmp_path: Path) -> None:
    _build(tmp_path)
    with pytest.raises(RagError) as exc_info:
        _build(tmp_path)
    assert exc_info.value.code == "INDEX_CONFLICT"


def test_active_index_cache_reloads_on_checksum_change(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path, version_id=5)
    cache = ActiveIndexCache(tmp_path, encoder)
    version = {
        "id": 5,
        "scope": "public",
        "status": "active",
        "checksum": result.checksum,
        "faissPath": result.faiss_path,
        "bm25Path": result.bm25_path,
    }
    first = cache.get(version)
    assert cache.get(version) is first

    second_version = dict(version, checksum="0" * 64)
    with pytest.raises(RagError):
        cache.get(second_version)


def test_active_index_cache_requires_active_status(tmp_path: Path) -> None:
    result, encoder = _build(tmp_path, version_id=7)
    cache = ActiveIndexCache(tmp_path, encoder)
    with pytest.raises(RagError) as exc_info:
        cache.get(
            {
                "id": 7,
                "scope": "public",
                "status": "building",
                "checksum": result.checksum,
                "faissPath": result.faiss_path,
                "bm25Path": result.bm25_path,
            }
        )
    assert exc_info.value.code == "INDEX_UNAVAILABLE"
