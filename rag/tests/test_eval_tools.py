"""评测工具的 docKey 身份逻辑单测（不访问网络、不调用模型）。"""

from __future__ import annotations

import importlib.util
from pathlib import Path

import pytest

EVAL_DIR = Path(__file__).resolve().parents[1] / "eval"


def load_module(name: str):
    spec = importlib.util.spec_from_file_location(name, EVAL_DIR / f"{name}.py")
    module = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(module)
    return module


qa_eval = load_module("run_qa_eval")
retrieval_eval = load_module("run_retrieval_eval")
calibration = load_module("run_relevance_calibration")


def test_qa_eval_matches_dockey_and_chunk_index():
    item = {
        "id": "qa10",
        "question": "血脂四项包括哪些指标？",
        "type": "terminology",
        "expectedDocKeys": ["public-blood-lipid"],
        "expectedChunks": [{"docKey": "public-blood-lipid", "chunkIndex": 0}],
        "keywordGroups": [["总胆固醇"], ["低密度脂蛋白"]],
    }
    data = {
        "answer": "血脂四项包括总胆固醇、甘油三酯、高密度脂蛋白和低密度脂蛋白。",
        "citations": [
            {
                "chunkId": "101",
                "documentId": "24",
                "documentKey": "public-blood-lipid",
                "chunkIndex": 0,
                "documentTitle": "血脂异常与动脉粥样硬化",
                "snippet": "血脂是血液中胆固醇……",
            }
        ],
        "retrieval": {"strategy": "rrf"},
    }
    row = qa_eval.evaluate(item, data, 12.5)
    assert row["outOfScope"] is False
    assert row["citationDocHit"] == 1
    assert row["citationChunkHit"] == 1
    assert row["citationDocKeys"] == ["public-blood-lipid"]
    assert row["keywordCoverage"] == 1.0


def test_qa_eval_does_not_fall_back_to_document_id():
    item = {
        "id": "qa02",
        "question": "什么是高血压？",
        "type": "semantic",
        "expectedDocKeys": ["public-hypertension-basics"],
        "expectedChunks": [{"docKey": "public-hypertension-basics", "chunkIndex": 0}],
        "keywordGroups": [],
    }
    data = {
        "answer": "答案",
        # 只有自增 id、没有 docKey：不得误判为命中。
        "citations": [{"chunkId": "1", "documentId": "1"}],
        "retrieval": {},
    }
    row = qa_eval.evaluate(item, data, 1.0)
    assert row["citationDocHit"] == 0
    assert row["citationChunkHit"] == 0


def test_qa_eval_out_of_scope_without_citations():
    item = {
        "id": "oos01",
        "question": "汽车轮胎多久需要更换一次？",
        "type": "out_of_scope",
        "expectedDocKeys": [],
        "expectedChunks": [],
        "keywordGroups": [],
    }
    row = qa_eval.evaluate(item, {"answer": "资料不足", "citations": [], "retrieval": {}}, 1.0)
    assert row["outOfScope"] is True
    assert row["refused"] == 1


def test_retrieval_eval_requires_document_key():
    assert retrieval_eval.document_of({"documentKey": "public-blood-lipid"}) == "public-blood-lipid"
    with pytest.raises(ValueError):
        retrieval_eval.document_of({"documentId": "5"})


def test_retrieval_eval_rerank_candidates_keep_dockey():
    candidates = retrieval_eval.to_candidates(
        [
            {
                "chunkId": "73",
                "documentId": "24",
                "documentKey": "public-blood-lipid",
                "documentVersion": 1,
                "contentHash": "abc",
                "content": "血脂四项……",
                "rrfScore": 0.03,
                "faissScore": 0.746,
            }
        ]
    )
    assert candidates[0]["documentKey"] == "public-blood-lipid"


def test_retrieval_eval_rank_uses_document_keys():
    hits = [
        {"documentKey": "public-hypertension-basics"},
        {"documentKey": "public-blood-lipid"},
    ]
    metrics = retrieval_eval.evaluate_query(["public-blood-lipid"], hits)
    assert metrics["rank"] == 2
    assert metrics["top1"] == 0
    assert metrics["top3"] == 1
    assert metrics["rr"] == 0.5


def test_calibration_classifies_false_kill_and_false_admit():
    assert calibration.classify({"public-blood-lipid"}, []) == "false_kill"
    assert calibration.classify(set(), ["public-blood-glucose"]) == "false_admit"
    assert calibration.classify(set(), []) == "correct_no_evidence"
    assert calibration.classify({"public-blood-lipid"}, ["public-blood-lipid"]) == "hit"
