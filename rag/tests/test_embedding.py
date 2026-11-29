"""Embedding 编码测试：真实 ONNX 模型（BAAI/bge-small-zh-v1.5），无网络、无第三方 API。"""

from __future__ import annotations

from pathlib import Path

import numpy as np
import pytest

from app.embeddings import EmbeddingEncoder
from app.embeddings.encoder import DEFAULT_MODEL_DIR
from app.utils.errors import RagError

pytestmark = pytest.mark.skipif(
    not (DEFAULT_MODEL_DIR / "model_optimized.onnx").is_file(),
    reason="本地 ONNX 模型未下载",
)


@pytest.fixture(scope="module")
def encoder() -> EmbeddingEncoder:
    enc = EmbeddingEncoder(dimension=512)
    enc.encode_query("预热")
    return enc


def test_single_text_vector(encoder: EmbeddingEncoder) -> None:
    vec = encoder.encode_documents(["高血压患者每日食盐摄入应少于5克。"])
    assert vec.shape == (1, 512)
    assert vec.dtype == np.float32
    assert np.isfinite(vec).all()
    assert float(np.linalg.norm(vec[0])) == pytest.approx(1.0, abs=1e-5)


def test_batch_vectors_are_dimension_stable(encoder: EmbeddingEncoder) -> None:
    texts = ["糖尿病饮食控制", "空腹血糖 6.1 mmol/L", "Heart rate during exercise", "BMI 计算"]
    vec = encoder.encode_documents(texts)
    assert vec.shape == (4, 512)
    norms = np.linalg.norm(vec, axis=1)
    assert np.allclose(norms, 1.0, atol=1e-5)
    assert np.isfinite(vec).all()


def test_chinese_medical_units_and_mixed_text(encoder: EmbeddingEncoder) -> None:
    texts = [
        "血压 140/90 mmHg 属于高血压范围。",
        "建议每周进行 150 分钟中等强度有氧运动，如快走、游泳。",
        "HbA1c ≥ 6.5% 可作为糖尿病诊断参考。",
        "Take 500 mg paracetamol every 6 hours if needed.",
    ]
    vec = encoder.encode_documents(texts)
    assert vec.shape == (4, 512)
    # 语义相近与非相近文本应当有区分度，但这里只断言分数范围，不做医学结论
    sims = vec @ vec.T
    assert np.allclose(np.diag(sims), 1.0, atol=1e-5)
    assert np.all(sims <= 1.0001) and np.all(sims >= -1.0001)


def test_query_and_document_encoding_are_comparable(encoder: EmbeddingEncoder) -> None:
    docs = encoder.encode_documents(["高血压患者应减少钠盐摄入并规律测量血压。"])
    query = encoder.encode_query("高血压日常饮食要注意什么？")
    assert query.shape == (1, 512)
    score = float(docs[0] @ query[0])
    assert -1.0 <= score <= 1.0
    assert score > 0.3  # 相关性方向正确，非医学判断


def test_empty_text_is_rejected(encoder: EmbeddingEncoder) -> None:
    for text in ("", "   ", "\n\t "):
        with pytest.raises(RagError) as exc_info:
            encoder.encode_query(text)
        assert exc_info.value.code == "EMBEDDING_FAILED"


def test_overlong_text_is_truncated_not_crashed(encoder: EmbeddingEncoder) -> None:
    long_text = "高血压患者应坚持低盐饮食与规律运动。" * 400  # 远超 512 token
    vec = encoder.encode_documents([long_text])
    assert vec.shape == (1, 512)
    assert np.isfinite(vec).all()


def test_encoding_is_deterministic(encoder: EmbeddingEncoder) -> None:
    text = "规律有氧运动有助于降低静息血压。"
    first = encoder.encode_documents([text])
    second = encoder.encode_documents([text])
    assert np.allclose(first, second, atol=1e-6)


def test_missing_model_directory_fails_loudly(tmp_path: Path) -> None:
    enc = EmbeddingEncoder(model_dir=tmp_path / "absent", dimension=512)
    with pytest.raises(RagError) as exc_info:
        enc.encode_query("高血压")
    assert exc_info.value.code == "EMBEDDING_UNAVAILABLE"


def test_dimension_mismatch_fails_loudly() -> None:
    enc = EmbeddingEncoder(dimension=768)
    with pytest.raises(RagError) as exc_info:
        enc.encode_query("高血压")
    assert exc_info.value.code == "EMBEDDING_UNAVAILABLE"
