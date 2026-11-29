"""RRF（Reciprocal Rank Fusion）倒数排名融合。

FAISS 返回余弦相似度、BM25 返回关键词相关性分数，两者量纲不同，不能直接相加；
RRF 只使用「在各自结果列表中的名次」：

    RRF(d) = Σ_i 1 / (k + rank_i(d))        rank 从 1 开始，k 默认 60

某一路未召回该切片时，该路不参与计算（不是 rank=0，也不是贡献 0 分以外的任何假设），
因此单路命中的切片只得到 1/(k+rank) 一份贡献。

RRF 分数只是排序依据，不代表医学可信度、诊断概率或回答正确率。
"""

from __future__ import annotations

from dataclasses import dataclass

DEFAULT_RRF_K = 60


@dataclass(frozen=True)
class ChannelHit:
    """某一路检索的原始命中：chunk_id 与原始分数（分数含义由该路自己定义）。"""

    chunk_id: int
    score: float


@dataclass(frozen=True)
class FusedHit:
    chunk_id: int
    rrf_score: float
    faiss_rank: int | None
    faiss_score: float | None
    bm25_rank: int | None
    bm25_score: float | None


def fuse(
    faiss_hits: list[ChannelHit],
    bm25_hits: list[ChannelHit],
    *,
    k: int = DEFAULT_RRF_K,
    max_candidates: int | None = None,
) -> list[FusedHit]:
    """按 RRF 合并两路候选；同分按 chunk_id 升序，保证结果稳定可复现。"""
    if k < 1:
        raise ValueError("RRF 平滑常数 k 必须 >= 1")
    if max_candidates is not None and max_candidates < 1:
        raise ValueError("max_candidates 必须 >= 1")

    faiss_rank, faiss_score = _rank_map(faiss_hits)
    bm25_rank, bm25_score = _rank_map(bm25_hits)

    fused: list[FusedHit] = []
    for chunk_id in set(faiss_rank) | set(bm25_rank):
        score = 0.0
        if chunk_id in faiss_rank:
            score += 1.0 / (k + faiss_rank[chunk_id])
        if chunk_id in bm25_rank:
            score += 1.0 / (k + bm25_rank[chunk_id])
        fused.append(
            FusedHit(
                chunk_id=chunk_id,
                rrf_score=score,
                faiss_rank=faiss_rank.get(chunk_id),
                faiss_score=faiss_score.get(chunk_id),
                bm25_rank=bm25_rank.get(chunk_id),
                bm25_score=bm25_score.get(chunk_id),
            )
        )

    fused.sort(key=lambda hit: (-hit.rrf_score, hit.chunk_id))
    if max_candidates is not None:
        return fused[:max_candidates]
    return fused


def _rank_map(hits: list[ChannelHit]) -> tuple[dict[int, int], dict[int, float]]:
    """把一路结果转成 {chunk_id: 名次} / {chunk_id: 分数}；重复切片只保留首次（最好名次）。"""
    ranks: dict[int, int] = {}
    scores: dict[int, float] = {}
    for position, hit in enumerate(hits, start=1):
        if hit.chunk_id <= 0:
            raise ValueError(f"chunk_id 必须为正数: {hit.chunk_id}")
        if hit.chunk_id in ranks:
            continue
        ranks[hit.chunk_id] = position
        scores[hit.chunk_id] = float(hit.score)
    return ranks, scores
