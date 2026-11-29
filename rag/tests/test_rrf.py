"""RRF 融合单元测试（Step 3B 批次 4/7）。"""

from __future__ import annotations

import pytest

from app.index.rrf import DEFAULT_RRF_K, ChannelHit, fuse


def _hits(*pairs: tuple[int, float]) -> list[ChannelHit]:
    return [ChannelHit(chunk_id=cid, score=score) for cid, score in pairs]


def test_rrf_formula_matches_definition() -> None:
    fused = fuse(_hits((11, 0.9), (12, 0.8)), _hits((12, 5.0), (13, 3.0)), k=60)
    by_id = {hit.chunk_id: hit for hit in fused}

    assert by_id[11].rrf_score == pytest.approx(1 / 61)
    assert by_id[12].rrf_score == pytest.approx(1 / 62 + 1 / 61)
    assert by_id[13].rrf_score == pytest.approx(1 / 62)
    # 两路都命中的文档必然排最前
    assert fused[0].chunk_id == 12
    assert DEFAULT_RRF_K == 60


def test_rrf_keeps_original_ranks_and_scores() -> None:
    fused = fuse(_hits((11, 0.9), (12, 0.5)), _hits((12, 7.5)), k=60)
    first = fused[0]
    assert first.chunk_id == 12
    assert first.faiss_rank == 2 and first.faiss_score == pytest.approx(0.5)
    assert first.bm25_rank == 1 and first.bm25_score == pytest.approx(7.5)


def test_rrf_missing_channel_is_none_not_zero() -> None:
    fused = fuse(_hits((11, 0.9)), _hits((12, 4.0)), k=60)
    by_id = {hit.chunk_id: hit for hit in fused}
    assert by_id[11].bm25_rank is None and by_id[11].bm25_score is None
    assert by_id[12].faiss_rank is None and by_id[12].faiss_score is None
    # 两路各命中一条、名次都是 1 → 同分，按 chunk_id 升序
    assert [hit.chunk_id for hit in fused] == [11, 12]
    assert by_id[11].rrf_score == pytest.approx(by_id[12].rrf_score)


def test_rrf_deduplicates_within_channel() -> None:
    fused = fuse(_hits((11, 0.9), (11, 0.1), (12, 0.5)), [], k=60)
    assert [hit.chunk_id for hit in fused] == [11, 12]
    assert fused[0].faiss_rank == 1
    assert fused[0].rrf_score == pytest.approx(1 / 61)


def test_rrf_tie_break_by_chunk_id_ascending() -> None:
    # 两条在两路的名次互为镜像（1/2 与 2/1），RRF 分数完全相同 → 按 chunk_id 升序
    fused = fuse(_hits((9, 0.9), (5, 0.7)), _hits((5, 1.0), (9, 3.0)), k=60)
    scores = {hit.chunk_id: hit.rrf_score for hit in fused}
    assert scores[5] == pytest.approx(scores[9])
    assert [hit.chunk_id for hit in fused] == [5, 9]


def test_rrf_respects_max_candidates() -> None:
    fused = fuse(_hits((1, 1.0), (2, 0.9), (3, 0.8)), [], k=60, max_candidates=2)
    assert [hit.chunk_id for hit in fused] == [1, 2]


def test_rrf_rejects_invalid_arguments() -> None:
    with pytest.raises(ValueError):
        fuse([], [], k=0)
    with pytest.raises(ValueError):
        fuse([], [], max_candidates=0)
    with pytest.raises(ValueError):
        fuse([ChannelHit(chunk_id=0, score=1.0)], [], k=60)


def test_rrf_higher_rank_wins_at_same_depth() -> None:
    one = fuse(_hits((11, 1.0), (12, 0.9)), _hits((12, 9.0), (11, 8.0)), k=60)
    assert [hit.chunk_id for hit in one] == [11, 12]
    assert one[0].rrf_score == pytest.approx(1 / 61 + 1 / 62)
