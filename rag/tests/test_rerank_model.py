"""真实 Cross-Encoder 模型测试：模型文件缺失时自动 skip，避免 CI 依赖网络。

模型目录由 RAG_RERANK_MODEL_PATH 或默认 rag/data/models/bge-reranker-base 提供，
文件不进入 Git（见 rag/.gitignore 的 data/models/）。
"""

from __future__ import annotations

import math
from pathlib import Path

import pytest

from app.rerank.model import DEFAULT_MODEL_DIR, DEFAULT_MODEL_NAME, FastEmbedCrossEncoder

MODEL_FILE = DEFAULT_MODEL_DIR / "onnx" / "model.onnx"
requires_model = pytest.mark.skipif(
    not MODEL_FILE.is_file(), reason="本地未安装 bge-reranker-base 模型"
)

QUERY = "高血压患者日常运动需要注意什么"
RELEVANT = "高血压患者应避免剧烈运动，建议每周进行中等强度有氧运动。"
UNRELATED = "糖尿病患者需要定期监测空腹血糖与糖化血红蛋白。"


@pytest.fixture(scope="module")
def encoder() -> FastEmbedCrossEncoder:
    model = FastEmbedCrossEncoder(DEFAULT_MODEL_NAME, DEFAULT_MODEL_DIR)
    model.load()
    return model


def test_default_model_constants() -> None:
    assert DEFAULT_MODEL_NAME == "BAAI/bge-reranker-base"
    assert DEFAULT_MODEL_DIR.name == "bge-reranker-base"


def test_score_before_load_raises() -> None:
    model = FastEmbedCrossEncoder(DEFAULT_MODEL_NAME, DEFAULT_MODEL_DIR)

    with pytest.raises(RuntimeError):
        model.score(QUERY, [RELEVANT], batch_size=1)


@requires_model
def test_real_model_scores_relevant_above_unrelated(encoder: FastEmbedCrossEncoder) -> None:
    scores = encoder.score(QUERY, [RELEVANT, UNRELATED], batch_size=2)

    assert len(scores) == 2
    assert all(math.isfinite(value) for value in scores)
    assert scores[0] > scores[1]
    assert scores[0] > 0 > scores[1]


@requires_model
def test_real_model_is_deterministic_and_batch_independent(encoder: FastEmbedCrossEncoder) -> None:
    docs = [RELEVANT, UNRELATED, "高血压患者每天食盐摄入量应少于 5 克。"]
    together = encoder.score(QUERY, docs, batch_size=8)
    singles = [encoder.score(QUERY, [doc], batch_size=1)[0] for doc in docs]

    assert together == encoder.score(QUERY, docs, batch_size=8)
    assert all(abs(a - b) < 1e-5 for a, b in zip(together, singles))


@requires_model
def test_real_model_pairs_query_with_document(encoder: FastEmbedCrossEncoder) -> None:
    assert encoder.score(QUERY, [RELEVANT], batch_size=1)[0] > encoder.score(
        "如何判断运动强度是否合适", [RELEVANT], batch_size=1
    )[0]


@requires_model
def test_real_model_accepts_long_document_without_error(encoder: FastEmbedCrossEncoder) -> None:
    long_doc = RELEVANT * 200

    scores = encoder.score(QUERY, [long_doc], batch_size=1)

    assert len(scores) == 1
    assert math.isfinite(scores[0])


@requires_model
def test_real_model_dir_is_a_directory() -> None:
    assert Path(DEFAULT_MODEL_DIR).is_dir()
    assert (DEFAULT_MODEL_DIR / "tokenizer.json").is_file()
