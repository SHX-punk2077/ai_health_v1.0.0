"""本地 Cross-Encoder 模型封装。

- 采用 fastembed 的 ONNX 交叉编码器（默认 BAAI/bge-reranker-base），模型目录可用
  RAG_RERANK_MODEL_PATH 指向离线副本，避免运行期访问网络。
- 只输出模型原始分数（logit），不做 sigmoid 归一化、不解释为概率或医学可信度。
- 模型文件在 rag/.gitignore 中排除（data/models/），不进入 Git。
"""

from __future__ import annotations

import logging
from pathlib import Path
from typing import Protocol, Sequence

from app.config import RAG_ROOT

logger = logging.getLogger(__name__)

DEFAULT_MODEL_NAME = "BAAI/bge-reranker-base"
# 与 Embedding 模型同放 rag/data/models/，离线副本可直接指定 RAG_RERANK_MODEL_PATH
DEFAULT_MODEL_DIR = RAG_ROOT / "data" / "models" / "bge-reranker-base"


class CrossEncoder(Protocol):
    """Rerank 模型最小接口，便于测试注入 Fake 实现。"""

    name: str

    def load(self) -> None: ...

    def score(self, query: str, documents: Sequence[str], *, batch_size: int) -> list[float]: ...


class FastEmbedCrossEncoder:
    """fastembed TextCrossEncoder 的薄封装：加载与打分分离。"""

    def __init__(
        self,
        model_name: str = DEFAULT_MODEL_NAME,
        model_dir: Path = DEFAULT_MODEL_DIR,
        *,
        threads: int = 0,
    ) -> None:
        self.name = model_name
        self.model_dir = Path(model_dir)
        self._threads = threads
        self._model: object | None = None

    def load(self) -> None:
        # 延迟 import：只在真正需要模型时付出 fastembed/onnxruntime 的导入成本。
        from fastembed.rerank.cross_encoder import TextCrossEncoder

        kwargs: dict[str, object] = {}
        if self._threads > 0:
            kwargs["threads"] = self._threads
        self._model = TextCrossEncoder(
            model_name=self.name,
            specific_model_path=str(self.model_dir),
            lazy_load=False,
            **kwargs,
        )

    def score(self, query: str, documents: Sequence[str], *, batch_size: int) -> list[float]:
        if self._model is None:
            raise RuntimeError("rerank model is not loaded")
        values = list(self._model.rerank(query, list(documents), batch_size=batch_size))  # type: ignore[attr-defined]
        return [float(value) for value in values]
