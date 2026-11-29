"""BM25 索引与中文分词单元测试（Step 3B 批次 2/7）。

覆盖：中文分词、中英数字混合、否定词保留、BM25 匹配与排序、无匹配、空查询、
持久化与加载、chunk_id 映射、以及各类篡改/不兼容必须拒绝加载。
"""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from app.index.bm25 import (
    BM25_FILE,
    BM25_FORMAT,
    BM25_FORMAT_VERSION,
    DEFAULT_B,
    DEFAULT_K1,
    Bm25Doc,
    build_bm25,
    read_bm25,
    write_bm25,
)
from app.index.tokenization import NEGATION_TOKENS, PREPROCESS_VERSION, tokenize, tokenizer_info
from app.utils.errors import RagError

DOCS = [
    Bm25Doc(chunk_id=11, content="高血压患者不建议剧烈运动，推荐中等强度有氧运动。", content_hash="h11"),
    Bm25Doc(chunk_id=12, content="空腹血糖与糖化血红蛋白是评估血糖控制的核心指标。", content_hash="h12"),
    Bm25Doc(chunk_id=13, content="运动强度可以用心率来估算，最大心率约为 220 减年龄。", content_hash="h13"),
]


def _index():
    return build_bm25(DOCS)


def _write(tmp_path: Path, index=None, *, version_id: int = 7, scope: str = "public") -> Path:
    target = tmp_path / BM25_FILE
    write_bm25(target, index or _index(), index_version_id=version_id, scope=scope)
    return target


# ---------------------------------------------------------------- 分词


def test_tokenize_required_medical_terms() -> None:
    """任务书点名的 10 个词必须能被稳定切出（作为整体或其中的关键 token）。"""
    for text in ("高血压", "空腹血糖", "糖化血红蛋白", "心率", "运动强度", "收缩压", "舒张压", "胸痛", "低血糖"):
        tokens = tokenize(text)
        assert tokens, f"{text} 不能切出任何词"
        assert all(token.strip() for token in tokens)
    assert tokenize("糖化血红蛋白") == ["糖化血红蛋白"]
    assert tokenize("空腹血糖") == ["空腹血糖"]
    assert tokenize("运动强度") == ["运动强度"]


def test_tokenize_preserves_negation() -> None:
    """否定词必须保留，否则「不建议剧烈运动」会退化成「剧烈运动」。"""
    tokens = tokenize("不建议剧烈运动")
    assert "剧烈运动" in tokens
    kept = [token for token in tokens if token in NEGATION_TOKENS]
    assert kept, f"否定词被删掉了：{tokens}"
    assert any("不" in token for token in kept)

    for phrase in ("不能剧烈运动", "避免突然发力", "不要自行停药"):
        tokens = tokenize(phrase)
        assert any(token in NEGATION_TOKENS for token in tokens), f"{phrase} -> {tokens}"


def test_tokenize_mixed_english_and_numbers() -> None:
    tokens = tokenize("HbA1c 7.0% 与 BMI 24.5")
    assert "hba1c" in tokens
    assert "bmi" in tokens
    assert any("7.0" in token for token in tokens)
    assert any("24.5" in token for token in tokens)


def test_tokenize_stopwords_but_not_medical_words() -> None:
    tokens = tokenize("高血压的饮食和运动")
    assert "的" not in tokens and "和" not in tokens
    assert "高血压" in tokens
    # 不做过度的子串删除：有氧运动 不能被 有/运动 之类的规则拆掉
    assert "有氧运动" in tokenize("有氧运动")


def test_tokenize_empty_and_whitespace() -> None:
    assert tokenize("") == []
    assert tokenize("   \n\t ") == []
    assert tokenize("！！！？？？") == []


# ---------------------------------------------------------------- 构建与检索


def test_build_bm25_covers_same_chunk_ids() -> None:
    index = _index()
    assert index.chunk_count == 3
    assert set(index.chunk_ids) == {11, 12, 13}
    assert index.term_count > 0
    assert index.avg_doc_length > 0
    assert index.k1 == DEFAULT_K1 and index.b == DEFAULT_B


def test_bm25_search_matches_exact_terms() -> None:
    index = _index()
    hits = index.search("糖化血红蛋白", top_k=3)
    assert hits
    assert hits[0].chunk_id == 12
    assert hits[0].score > 0
    assert [hit.chunk_id for hit in hits] == [12], "只有 chunk 12 含该词，不应命中其他切片"


def test_bm25_search_ranks_more_matches_higher() -> None:
    index = build_bm25(
        [
            Bm25Doc(chunk_id=1, content="高血压 高血压 高血压 饮食", content_hash="a"),
            Bm25Doc(chunk_id=2, content="高血压 饮食", content_hash="b"),
            Bm25Doc(chunk_id=3, content="血糖 饮食", content_hash="c"),
        ]
    )
    hits = index.search("高血压", top_k=3)
    assert [hit.chunk_id for hit in hits] == [1, 2]
    assert hits[0].score > hits[1].score


def test_bm25_search_no_match_returns_empty() -> None:
    assert _index().search("完全无关的外星词汇", top_k=5) == []


def test_bm25_search_empty_query_returns_empty() -> None:
    assert _index().search("", top_k=5) == []
    assert _index().search("，，，", top_k=5) == []


def test_bm25_search_respects_top_k_and_stable_tie_break() -> None:
    index = build_bm25(
        [
            Bm25Doc(chunk_id=5, content="心率 心率", content_hash="e"),
            Bm25Doc(chunk_id=3, content="心率 心率", content_hash="c"),
            Bm25Doc(chunk_id=9, content="心率 心率", content_hash="i"),
        ]
    )
    hits = index.search("心率", top_k=10)
    # 三篇文档词频完全一致 → 分数相同 → 按 chunk_id 升序
    assert [hit.chunk_id for hit in hits] == [3, 5, 9]
    assert len(index.search("心率", top_k=2)) == 2
    with pytest.raises(ValueError):
        index.search("心率", top_k=0)


def test_build_bm25_rejects_invalid_input() -> None:
    with pytest.raises(RagError) as excinfo:
        build_bm25([])
    assert excinfo.value.code == "INDEX_BUILD_FAILED"

    with pytest.raises(RagError):
        build_bm25([Bm25Doc(chunk_id=0, content="高血压", content_hash="x")])
    with pytest.raises(RagError):
        build_bm25(
            [
                Bm25Doc(chunk_id=1, content="高血压", content_hash="x"),
                Bm25Doc(chunk_id=1, content="血糖", content_hash="y"),
            ]
        )
    with pytest.raises(RagError):
        build_bm25([Bm25Doc(chunk_id=2, content="高血压", content_hash="")])
    with pytest.raises(RagError):
        build_bm25([Bm25Doc(chunk_id=3, content="，，，！！！", content_hash="z")])


# ---------------------------------------------------------------- 持久化


def test_write_and_read_bm25_roundtrip(tmp_path: Path) -> None:
    index = _index()
    path = _write(tmp_path, index)
    raw = json.loads(path.read_text("utf-8"))

    assert raw["format"] == BM25_FORMAT
    assert raw["formatVersion"] == BM25_FORMAT_VERSION
    assert raw["indexVersionId"] == 7
    assert raw["scope"] == "public"
    assert raw["count"] == 3
    assert raw["tokenizer"]["lexiconVersion"] == tokenizer_info()["lexiconVersion"]
    assert sorted(doc["chunkId"] for doc in raw["documents"]) == [11, 12, 13]
    assert all(len(entry) == 2 for entries in raw["terms"].values() for entry in entries)
    # 禁止 pickle：文件必须是可读 JSON 文本
    assert not path.read_bytes().startswith(b"\x80")

    loaded = read_bm25(
        path,
        index_version_id=7,
        scope="public",
        k1=DEFAULT_K1,
        b=DEFAULT_B,
        expected_chunk_ids=[11, 12, 13],
    )
    assert loaded.chunk_count == 3
    assert set(loaded.chunk_ids) == {11, 12, 13}
    assert [h.chunk_id for h in loaded.search("糖化血红蛋白", top_k=3)] == [12]
    assert [h.score for h in loaded.search("心率", top_k=3)] == pytest.approx(
        [h.score for h in index.search("心率", top_k=3)]
    )


def test_read_bm25_rejects_missing_or_broken_file(tmp_path: Path) -> None:
    with pytest.raises(RagError) as excinfo:
        read_bm25(tmp_path / "nope.index", index_version_id=1, scope="public")
    assert excinfo.value.code == "INDEX_UNAVAILABLE"

    broken = tmp_path / BM25_FILE
    broken.write_text("{not json", "utf-8")
    with pytest.raises(RagError):
        read_bm25(broken, index_version_id=1, scope="public")


def _mutate(tmp_path: Path, **changes) -> Path:
    path = _write(tmp_path)
    payload = json.loads(path.read_text("utf-8"))
    for key, value in changes.items():
        if key == "tokenizer":
            payload["tokenizer"].update(value)
        else:
            payload[key] = value
    path.write_text(json.dumps(payload, ensure_ascii=False), "utf-8")
    return path


def test_read_bm25_rejects_incompatible_metadata(tmp_path: Path) -> None:
    cases = [
        {"format": "bm25-pickle"},
        {"formatVersion": 99},
        {"indexVersionId": 8},
        {"scope": "user"},
        {"k1": 2.0},
        {"b": 0.5},
        {"tokenizer": {"version": "jieba-0.0.0"}},
        {"tokenizer": {"preprocessVersion": "v0"}},
        {"tokenizer": {"lexiconVersion": "ffffffffffffffff"}},
        {"count": 99},
    ]
    for changes in cases:
        path = _mutate(tmp_path, **changes)
        with pytest.raises(RagError) as excinfo:
            read_bm25(path, index_version_id=7, scope="public")
        assert excinfo.value.code == "INDEX_UNAVAILABLE", changes


def test_read_bm25_rejects_corrupted_documents_and_terms(tmp_path: Path) -> None:
    def tamper(mutator) -> Path:
        path = _write(tmp_path)
        payload = json.loads(path.read_text("utf-8"))
        mutator(payload)
        path.write_text(json.dumps(payload, ensure_ascii=False), "utf-8")
        return path

    def duplicate_chunk(payload):
        payload["documents"].append({"chunkId": 11, "length": 3})

    def unknown_chunk(payload):
        term = next(iter(payload["terms"]))
        payload["terms"][term].append([999, 1])

    def bad_tf(payload):
        term = next(iter(payload["terms"]))
        payload["terms"][term][0][1] = 0

    def bad_entry(payload):
        term = next(iter(payload["terms"]))
        payload["terms"][term] = [[11]]

    for mutator in (duplicate_chunk, unknown_chunk, bad_tf, bad_entry):
        path = tamper(mutator)
        with pytest.raises(RagError) as excinfo:
            read_bm25(path, index_version_id=7, scope="public")
        assert excinfo.value.code == "INDEX_UNAVAILABLE"


def test_read_bm25_rejects_chunk_set_mismatch(tmp_path: Path) -> None:
    path = _write(tmp_path)
    with pytest.raises(RagError) as excinfo:
        read_bm25(
            path,
            index_version_id=7,
            scope="public",
            expected_chunk_ids=[11, 12],
        )
    assert excinfo.value.code == "INDEX_UNAVAILABLE"
    assert "extra" in (excinfo.value.detail or "")


def test_read_bm25_reports_tokenizer_fingerprint(tmp_path: Path) -> None:
    path = _write(tmp_path)
    loaded = read_bm25(path, index_version_id=7, scope="public")
    assert loaded.tokenizer["version"].startswith("jieba-")
    assert loaded.tokenizer["preprocessVersion"] == PREPROCESS_VERSION
