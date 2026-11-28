"""Embedding 编码封装。

约束（Step 3A）：
- 只使用本地 ONNX 模型（fastembed），不调用任何第三方 Embedding API；
- 文档编码与查询编码走同一模型、同一预处理，向量统一 L2 归一化（cosine = 归一化内积）；
- 输出必须是 float32、维度固定、无 NaN/Inf、无零向量，否则明确失败，不降级、不换模型；
- 模型目录缺失或加载失败直接报错，绝不静默回退到其他模型或维度。
"""

from __future__ import annotations

import logging
from pathlib import Path
from typing import Protocol, Sequence

import numpy as np

from app.utils.errors import embedding_failed, embedding_unavailable

logger = logging.getLogger(__name__)

# rag/ 根目录：app/embeddings/encoder.py -> rag
RAG_ROOT = Path(__file__).resolve().parents[2]
DEFAULT_MODEL_DIR = RAG_ROOT / "data" / "models" / "bge-small-zh-v1.5"
DEFAULT_MODEL_NAME = "BAAI/bge-small-zh-v1.5"


class Encoder(Protocol):
    """编码器协议：索引构建与检索只依赖这三个成员，便于测试注入假实现。"""

    @property
    def model_name(self) -> str: ...

    @property
    def dimension(self) -> int: ...

    def encode_documents(self, texts: Sequence[str]) -> np.ndarray: ...

    def encode_query(self, text: str) -> np.ndarray: ...

    def fingerprint(self) -> dict[str, object]: ...


class EmbeddingEncoder:
    """fastembed ONNX 编码器。模型按需加载一次，失败后不缓存错误状态。"""

    def __init__(
        self,
        *,
        model_name: str = DEFAULT_MODEL_NAME,
        model_dir: str | Path | None = None,
        dimension: int = 512,
        batch_size: int = 16,
        max_length: int = 512,
    ) -> None:
        if dimension <= 0:
            raise ValueError("dimension 必须为正数")
        if batch_size <= 0:
            raise ValueError("batch_size 必须为正数")
        self._model_name = model_name
        self._model_dir = Path(model_dir) if model_dir else DEFAULT_MODEL_DIR
        self._dimension = dimension
        self._batch_size = batch_size
        self._max_length = max_length
        self._model: object | None = None
        self._actual_dimension = 0

    @property
    def model_name(self) -> str:
        return self._model_name

    @property
    def dimension(self) -> int:
        return self._dimension

    @property
    def model_dir(self) -> Path:
        return self._model_dir

    @property
    def max_length(self) -> int:
        # 延迟导入：app.index 包的初始化会反向依赖 app.embeddings，顶层导入会成环
        from app.index.fingerprint import model_max_length

        return model_max_length(self._model_dir, self._max_length)

    def fingerprint(self) -> dict[str, object]:
        """索引指纹：模型权重、tokenizer、预处理版本、最大长度、归一化策略。"""
        from app.index.fingerprint import compute_fingerprint

        return compute_fingerprint(
            embedding_model=self._model_name,
            dimension=self._dimension,
            model_dir=self._model_dir,
            max_length=self.max_length,
            normalize=True,
        )

    def _ensure_model(self) -> None:
        if self._model is not None:
            return
        if not self._model_dir.is_dir():
            raise embedding_unavailable(
                f"本地模型目录不存在：{self._model_dir.name}",
                "请先将 ONNX 模型文件下载到 rag/data/models/bge-small-zh-v1.5/",
            )
        # 延迟导入：未使用检索能力时不必承担 onnxruntime 的启动开销
        from fastembed import TextEmbedding

        try:
            model = TextEmbedding(
                model_name=self._model_name,
                specific_model_path=str(self._model_dir),
                lazy_load=False,
            )
        except Exception as exc:  # noqa: BLE001 - 模型加载失败一律显式报错
            raise embedding_unavailable(
                "Embedding 模型加载失败", f"{type(exc).__name__}: {exc}"
            ) from exc

        actual = int(getattr(model, "embedding_size", 0) or 0)
        if actual and actual != self._dimension:
            raise embedding_unavailable(
                "模型维度与配置不一致",
                f"model={self._model_name} actual={actual} configured={self._dimension}",
            )
        self._actual_dimension = actual or self._dimension
        self._model = model
        logger.info(
            "embedding model loaded name=%s dimension=%s dir=%s",
            self._model_name,
            self._actual_dimension,
            self._model_dir.name,
        )

    def _encode(self, texts: Sequence[str], *, is_query: bool) -> np.ndarray:
        cleaned = [_require_text(t) for t in texts]
        if not cleaned:
            raise embedding_failed("没有可编码的文本")
        self._ensure_model()
        model = self._model
        assert model is not None  # _ensure_model 保证
        try:
            if is_query and hasattr(model, "query_embed"):
                vectors = list(model.query_embed(cleaned, batch_size=self._batch_size))
            else:
                vectors = list(model.embed(cleaned, batch_size=self._batch_size))
        except Exception as exc:  # noqa: BLE001 - 推理失败显式抛出
            raise embedding_failed("向量生成失败", f"{type(exc).__name__}: {exc}") from exc
        return _validate_matrix(vectors, rows=len(cleaned), dimension=self._dimension)

    def encode_documents(self, texts: Sequence[str]) -> np.ndarray:
        return self._encode(texts, is_query=False)

    def encode_query(self, text: str) -> np.ndarray:
        return self._encode([text], is_query=True)


def _require_text(text: object) -> str:
    if not isinstance(text, str):
        raise embedding_failed("待编码文本必须是字符串")
    stripped = text.strip()
    if not stripped:
        raise embedding_failed("待编码文本不能为空")
    return stripped


def _validate_matrix(vectors: Sequence[object], *, rows: int, dimension: int) -> np.ndarray:
    """校验并归一化一批向量，任何异常都直接失败，不做猜测性修补。"""
    if len(vectors) != rows:
        raise embedding_failed("向量条数与输入不一致", f"expected={rows} actual={len(vectors)}")
    if not vectors:
        raise embedding_failed("没有生成任何向量")
    matrix = np.asarray(vectors, dtype=np.float32)
    if matrix.ndim != 2:
        raise embedding_failed("向量矩阵维度非法", f"ndim={matrix.ndim}")
    if matrix.shape[1] != dimension:
        raise embedding_failed(
            "向量维度与索引不一致",
            f"expected={dimension} actual={matrix.shape[1]}",
        )
    if not np.isfinite(matrix).all():
        raise embedding_failed("向量包含 NaN 或 Inf")
    norms = np.linalg.norm(matrix, axis=1)
    if not np.isfinite(norms).all() or (norms <= 1e-12).any():
        raise embedding_failed("向量存在零向量，拒绝写入索引")
    return (matrix / norms[:, None]).astype(np.float32, copy=False)
