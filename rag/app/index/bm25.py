"""BM25 关键词索引：构建、持久化、加载校验与检索。

设计要点（Step 3B 任务书第 2、3 条）：
- 外部标识统一用 knowledge_chunk.id，和 FAISS 的 IndexIDMap2 外部 ID 是同一套 ID；
- 持久化格式是**纯 JSON**（禁止 pickle），带 format/formatVersion/indexVersionId/scope/
  tokenizer 指纹/k1/b/count 头，加载时逐项校验，任何不一致都拒绝加载而不是静默使用；
- k1 / b 集中配置并写入索引与 manifest：参数变化视为不兼容，必须重建索引；
- 打分公式：idf = ln(1 + (N - df + 0.5) / (df + 0.5))，
  score = idf * tf * (k1 + 1) / (tf + k1 * (1 - b + b * dl / avgdl))；
- 同分按 chunk_id 升序，保证结果稳定（便于测试与评测复现）。
"""

from __future__ import annotations

import json
import logging
import math
import os
from collections import Counter
from dataclasses import dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Iterable, Mapping

from app.index.tokenization import PREPROCESS_VERSION, tokenize, tokenizer_info
from app.utils.errors import index_build_failed, index_unavailable

logger = logging.getLogger(__name__)

BM25_FILE = "bm25.index"
BM25_FORMAT = "bm25-json"
BM25_FORMAT_VERSION = 1

# 集中配置的默认参数：改动会写进 manifest，旧索引因参数不一致被拒绝加载。
DEFAULT_K1 = 1.5
DEFAULT_B = 0.75

_PARAM_TOLERANCE = 1e-9


@dataclass(frozen=True)
class Bm25Doc:
    """构建输入：与 FAISS 完全相同的 chunk 集合。"""

    chunk_id: int
    content: str
    content_hash: str


@dataclass(frozen=True)
class Bm25Hit:
    chunk_id: int
    score: float


class Bm25Index:
    """内存中的 BM25 倒排索引；由 build_bm25 或 read_bm25 构造。"""

    def __init__(
        self,
        *,
        chunk_ids: tuple[int, ...],
        doc_lengths: Mapping[int, int],
        postings: Mapping[str, Mapping[int, int]],
        k1: float,
        b: float,
        index_version_id: int = 0,
        scope: str = "public",
        tokenizer: Mapping[str, str] | None = None,
        built_at: str = "",
    ) -> None:
        if len(chunk_ids) == 0:
            raise index_build_failed("BM25 索引没有任何文档")
        self.chunk_ids = tuple(chunk_ids)
        self.k1 = float(k1)
        self.b = float(b)
        self.index_version_id = int(index_version_id)
        self.scope = scope
        self.tokenizer = dict(tokenizer or tokenizer_info())
        self.built_at = built_at or datetime.now(timezone.utc).isoformat()
        self.doc_lengths = {int(cid): int(doc_lengths[cid]) for cid in self.chunk_ids}
        total = sum(self.doc_lengths.values())
        if total <= 0:
            raise index_build_failed("BM25 索引词项总数为 0，无法计算平均文档长度")
        self._n = len(self.chunk_ids)
        self.avg_doc_length = total / self._n
        # term -> (idf, {chunk_id: tf})；idf 在构造时算好，检索时只做累加。
        self._terms: dict[str, tuple[float, dict[int, int]]] = {}
        for term, posting in postings.items():
            ids = {int(cid): int(tf) for cid, tf in posting.items()}
            df = len(ids)
            idf = math.log(1.0 + (self._n - df + 0.5) / (df + 0.5))
            self._terms[str(term)] = (idf, ids)

    @property
    def chunk_count(self) -> int:
        return self._n

    @property
    def term_count(self) -> int:
        return len(self._terms)

    def search(self, query: str, *, top_k: int) -> list[Bm25Hit]:
        """返回按 BM25 分数降序的命中；同分按 chunk_id 升序。"""
        if top_k <= 0:
            raise ValueError("top_k 必须为正数")
        tokens = tokenize(query)
        if not tokens:
            return []
        # 同一查询里重复出现的词只累加一次，避免长查询因重复词放大分数。
        unique_terms = list(dict.fromkeys(tokens))
        k1, b = self.k1, self.b
        scores: dict[int, float] = {}
        for term in unique_terms:
            entry = self._terms.get(term)
            if entry is None:
                continue
            idf, posting = entry
            for chunk_id, tf in posting.items():
                dl = self.doc_lengths[chunk_id]
                denominator = tf + k1 * (1.0 - b + b * dl / self.avg_doc_length)
                if denominator <= 0:  # pragma: no cover - 参数校验已排除
                    continue
                scores[chunk_id] = scores.get(chunk_id, 0.0) + idf * tf * (k1 + 1.0) / denominator
        ranked = sorted(scores.items(), key=lambda item: (-item[1], item[0]))
        return [Bm25Hit(chunk_id=cid, score=score) for cid, score in ranked[:top_k] if score > 0.0]

    def to_payload(self, *, index_version_id: int, scope: str) -> dict[str, Any]:
        documents = [
            {"chunkId": cid, "length": self.doc_lengths[cid]} for cid in sorted(self.chunk_ids)
        ]
        terms = {
            term: [[cid, tf] for cid, tf in sorted(posting.items())]
            for term, (_idf, posting) in sorted(self._terms.items())
        }
        return {
            "format": BM25_FORMAT,
            "formatVersion": BM25_FORMAT_VERSION,
            "indexVersionId": int(index_version_id),
            "scope": scope,
            "k1": self.k1,
            "b": self.b,
            "tokenizer": dict(tokenizer_info()),
            "count": self._n,
            "avgDocLength": round(self.avg_doc_length, 6),
            "documents": documents,
            "terms": terms,
            "builtAt": self.built_at,
        }


def build_bm25(
    docs: Iterable[Bm25Doc],
    *,
    k1: float = DEFAULT_K1,
    b: float = DEFAULT_B,
) -> Bm25Index:
    """用与 FAISS 相同的 chunk 集合构建 BM25 倒排索引。"""
    if not 0.0 <= k1 <= 100.0:
        raise index_build_failed("BM25 k1 超出合理范围", f"k1={k1}")
    if not 0.0 <= b <= 1.0:
        raise index_build_failed("BM25 b 超出合理范围", f"b={b}")

    chunk_ids: list[int] = []
    doc_lengths: dict[int, int] = {}
    postings: dict[str, dict[int, int]] = {}
    seen: set[int] = set()
    for doc in docs:
        chunk_id = int(doc.chunk_id)
        if chunk_id <= 0:
            raise index_build_failed("chunk_id 必须为正数", f"chunk_id={chunk_id}")
        if chunk_id in seen:
            raise index_build_failed("构建输入存在重复 chunk_id", f"chunk_id={chunk_id}")
        seen.add(chunk_id)
        if not str(doc.content_hash or "").strip():
            raise index_build_failed("BM25 文档缺少 content_hash", f"chunk_id={chunk_id}")
        tokens = tokenize(doc.content)
        chunk_ids.append(chunk_id)
        doc_lengths[chunk_id] = len(tokens)
        for term, tf in Counter(tokens).items():
            postings.setdefault(term, {})[chunk_id] = int(tf)

    if not chunk_ids:
        raise index_build_failed("BM25 构建输入为空")
    if not postings:
        raise index_build_failed("所有切片都没有切出任何词项，无法构建 BM25 索引")
    return Bm25Index(
        chunk_ids=tuple(chunk_ids),
        doc_lengths=doc_lengths,
        postings=postings,
        k1=k1,
        b=b,
    )


def write_bm25(path: Path, index: Bm25Index, *, index_version_id: int, scope: str) -> None:
    """以原子方式写出 JSON 索引（同目录临时文件 + os.replace）。"""
    target = Path(path)
    payload = index.to_payload(index_version_id=index_version_id, scope=scope)
    data = json.dumps(payload, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
    target.parent.mkdir(parents=True, exist_ok=True)
    tmp = target.with_name(target.name + ".tmp")
    with tmp.open("w", encoding="utf-8", newline="\n") as handle:
        handle.write(data)
        handle.flush()
        os.fsync(handle.fileno())
    os.replace(tmp, target)


def read_bm25(
    path: Path,
    *,
    index_version_id: int,
    scope: str,
    k1: float = DEFAULT_K1,
    b: float = DEFAULT_B,
    expected_chunk_ids: Iterable[int] | None = None,
) -> Bm25Index:
    """加载并校验 BM25 索引；任何不一致都抛 INDEX_UNAVAILABLE，绝不静默降级。"""
    target = Path(path)
    if not target.is_file():
        raise index_unavailable("BM25 索引文件不存在", f"file={target.name}")
    try:
        payload = json.loads(target.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        raise index_unavailable("BM25 索引文件无法解析", f"file={target.name}") from exc
    if not isinstance(payload, Mapping):
        raise index_unavailable("BM25 索引格式非法：根节点必须是对象")

    if payload.get("format") != BM25_FORMAT:
        raise index_unavailable("BM25 索引格式标识不匹配", f"format={payload.get('format')!r}")
    if int(payload.get("formatVersion") or 0) != BM25_FORMAT_VERSION:
        raise index_unavailable(
            "BM25 索引格式版本不匹配",
            f"version={payload.get('formatVersion')!r} expected={BM25_FORMAT_VERSION}",
        )
    if int(payload.get("indexVersionId") or 0) != int(index_version_id):
        raise index_unavailable(
            "BM25 索引版本号与请求不一致",
            f"stored={payload.get('indexVersionId')!r} expected={index_version_id}",
        )
    if str(payload.get("scope") or "") != scope:
        raise index_unavailable("BM25 索引 scope 不匹配", f"stored={payload.get('scope')!r}")

    stored_k1 = float(payload.get("k1") or 0.0)
    stored_b = float(payload.get("b") or 0.0)
    if abs(stored_k1 - float(k1)) > _PARAM_TOLERANCE or abs(stored_b - float(b)) > _PARAM_TOLERANCE:
        raise index_unavailable(
            "BM25 参数与当前配置不一致，需重建索引",
            f"stored(k1={stored_k1},b={stored_b}) current(k1={k1},b={b})",
        )

    tokenizer = payload.get("tokenizer")
    if not isinstance(tokenizer, Mapping):
        raise index_unavailable("BM25 索引缺少分词器指纹")
    current = tokenizer_info()
    if str(tokenizer.get("version") or "") != current["version"]:
        raise index_unavailable(
            "BM25 索引的分词器版本与当前不一致，需重建索引",
            f"stored={tokenizer.get('version')!r} current={current['version']!r}",
        )
    if str(tokenizer.get("preprocessVersion") or "") != PREPROCESS_VERSION:
        raise index_unavailable(
            "BM25 索引的预处理版本与当前不一致，需重建索引",
            f"stored={tokenizer.get('preprocessVersion')!r} current={PREPROCESS_VERSION!r}",
        )
    if str(tokenizer.get("lexiconVersion") or "") != current["lexiconVersion"]:
        raise index_unavailable(
            "BM25 索引的词表指纹与当前不一致，需重建索引",
            f"stored={tokenizer.get('lexiconVersion')!r} current={current['lexiconVersion']!r}",
        )

    documents = payload.get("documents")
    if not isinstance(documents, list) or not documents:
        raise index_unavailable("BM25 索引没有文档")
    counted = int(payload.get("count") or 0)
    if counted != len(documents):
        raise index_unavailable(
            "BM25 索引 count 与文档数不一致", f"count={counted} documents={len(documents)}"
        )

    doc_lengths: dict[int, int] = {}
    for item in documents:
        if not isinstance(item, Mapping):
            raise index_unavailable("BM25 索引 documents 条目非法")
        chunk_id = int(item.get("chunkId") or 0)
        length = int(item.get("length") or 0)
        if chunk_id <= 0:
            raise index_unavailable("BM25 索引包含非法 chunk_id", f"chunk_id={chunk_id}")
        if chunk_id in doc_lengths:
            raise index_unavailable("BM25 索引 chunk_id 重复", f"chunk_id={chunk_id}")
        if length < 0:
            raise index_unavailable("BM25 索引文档长度非法", f"chunk_id={chunk_id} length={length}")
        doc_lengths[chunk_id] = length

    terms_payload = payload.get("terms")
    if not isinstance(terms_payload, Mapping):
        raise index_unavailable("BM25 索引缺少 terms 倒排表")
    postings: dict[str, dict[int, int]] = {}
    for term, entries in terms_payload.items():
        term_key = str(term)
        if not term_key:
            raise index_unavailable("BM25 倒排表存在空词项")
        if not isinstance(entries, list) or not entries:
            raise index_unavailable("BM25 倒排表的词项没有 posting", f"term={term_key!r}")
        posting: dict[int, int] = {}
        for entry in entries:
            if not isinstance(entry, list) or len(entry) != 2:
                raise index_unavailable("BM25 倒排表条目必须是 [chunkId, tf]", f"term={term_key!r}")
            chunk_id = int(entry[0])
            tf = int(entry[1])
            if chunk_id not in doc_lengths:
                raise index_unavailable(
                    "BM25 倒排表引用了未知 chunk_id", f"term={term_key!r} chunk_id={chunk_id}"
                )
            if tf <= 0:
                raise index_unavailable("BM25 倒排表 tf 必须为正数", f"term={term_key!r}")
            if chunk_id in posting:
                raise index_unavailable(
                    "BM25 倒排表同一 chunk 重复出现", f"term={term_key!r} chunk_id={chunk_id}"
                )
            posting[chunk_id] = tf
        postings[term_key] = posting

    if expected_chunk_ids is not None:
        expected = {int(cid) for cid in expected_chunk_ids}
        actual = set(doc_lengths)
        if expected != actual:
            missing = sorted(expected - actual)[:5]
            extra = sorted(actual - expected)[:5]
            raise index_unavailable(
                "BM25 索引的 chunk 集合与 id_map 不一致",
                f"missing={missing} extra={extra}",
            )

    return Bm25Index(
        chunk_ids=tuple(sorted(doc_lengths)),
        doc_lengths=doc_lengths,
        postings=postings,
        k1=stored_k1,
        b=stored_b,
        index_version_id=int(index_version_id),
        scope=scope,
        tokenizer=dict(tokenizer),
        built_at=str(payload.get("builtAt") or ""),
    )
