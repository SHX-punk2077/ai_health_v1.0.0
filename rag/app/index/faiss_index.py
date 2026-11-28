"""FAISS 索引的低层封装：IndexIDMap2(IndexFlatIP) + 真实 chunk.id 作为外部 ID。

相似度语义：向量已 L2 归一化，IndexFlatIP 的内积即余弦相似度（metric=cosine）。
不得混用 L2 距离或未归一化内积的分数含义。
"""

from __future__ import annotations

from pathlib import Path

import faiss
import numpy as np

from app.utils.errors import index_build_failed, index_unavailable

INDEX_TYPE = "IndexIDMap2(IndexFlatIP)"
METRIC = "cosine"


def create_faiss_index(ids: np.ndarray, vectors: np.ndarray, *, dimension: int) -> faiss.Index:
    """用真实 chunk.id 建立精确内积索引。"""
    ids_arr = np.asarray(ids, dtype=np.int64).reshape(-1)
    vec = np.asarray(vectors, dtype=np.float32)
    if vec.ndim != 2 or vec.shape[1] != dimension:
        raise index_build_failed(
            "向量矩阵维度非法", f"shape={vec.shape} expected_dim={dimension}"
        )
    if ids_arr.shape[0] != vec.shape[0]:
        raise index_build_failed("ID 数量与向量数量不一致", f"ids={ids_arr.shape[0]} vec={vec.shape[0]}")
    if ids_arr.size == 0:
        raise index_build_failed("空索引不允许构建")
    if (ids_arr <= 0).any():
        raise index_build_failed("FAISS ID 必须是正数 chunk.id")
    if np.unique(ids_arr).shape[0] != ids_arr.shape[0]:
        raise index_build_failed("FAISS ID 存在重复")
    if not np.isfinite(vec).all():
        raise index_build_failed("向量包含 NaN 或 Inf")

    base = faiss.IndexFlatIP(dimension)
    index = faiss.IndexIDMap2(base)
    index.add_with_ids(np.ascontiguousarray(vec, dtype=np.float32), ids_arr)
    if index.ntotal != ids_arr.shape[0]:
        raise index_build_failed("索引写入数量不一致", f"ntotal={index.ntotal}")
    return index


def write_faiss_index(index: faiss.Index, path: Path) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    faiss.write_index(index, str(path))


def read_faiss_index(path: Path) -> faiss.Index:
    if not path.is_file():
        raise index_unavailable("索引文件不存在", f"file={path.name}")
    try:
        index = faiss.read_index(str(path))
    except Exception as exc:  # noqa: BLE001 - 损坏文件显式报错
        raise index_unavailable("索引文件损坏，无法加载", f"{type(exc).__name__}") from exc
    if not isinstance(index, faiss.IndexIDMap2):
        raise index_unavailable("索引类型不是 IndexIDMap2", f"type={type(index).__name__}")
    return index


def validate_index(index: faiss.Index, *, dimension: int, expected_count: int) -> None:
    if index.d != dimension:
        raise index_unavailable(
            "索引维度与模型不一致", f"index_dim={index.d} model_dim={dimension}"
        )
    if expected_count and index.ntotal != expected_count:
        raise index_unavailable(
            "索引向量数与映射数量不一致", f"ntotal={index.ntotal} entries={expected_count}"
        )


def search_index(index: faiss.Index, vector: np.ndarray, *, top_k: int) -> list[tuple[int, float]]:
    """返回 (chunk_id, cosine_score) 列表，分数降序；FAISS 的 -1 占位结果被丢弃。"""
    query = np.asarray(vector, dtype=np.float32)
    if query.ndim == 1:
        query = query.reshape(1, -1)
    if query.shape[0] != 1 or query.shape[1] != index.d:
        raise index_unavailable("查询向量维度与索引不一致", f"shape={query.shape} index_dim={index.d}")
    if not np.isfinite(query).all():
        raise index_unavailable("查询向量包含 NaN 或 Inf")
    if top_k <= 0:
        raise index_unavailable("top_k 必须为正数")
    if index.ntotal == 0:
        return []
    scores, ids = index.search(np.ascontiguousarray(query), min(top_k, index.ntotal))
    hits: list[tuple[int, float]] = []
    for chunk_id, score in zip(ids[0].tolist(), scores[0].tolist()):
        if chunk_id < 0:
            continue
        hits.append((int(chunk_id), float(score)))
    return hits
