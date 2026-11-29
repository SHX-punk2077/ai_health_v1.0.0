"""Cross-Encoder 重排序（Step 3C）：只做候选重排，不扩大召回、不改知识库。"""

from app.rerank.model import DEFAULT_MODEL_DIR, DEFAULT_MODEL_NAME, CrossEncoder, FastEmbedCrossEncoder
from app.rerank.service import (
    RerankService,
    get_rerank_service,
    reset_rerank_singletons,
)

__all__ = [
    "DEFAULT_MODEL_DIR",
    "DEFAULT_MODEL_NAME",
    "CrossEncoder",
    "FastEmbedCrossEncoder",
    "RerankService",
    "get_rerank_service",
    "reset_rerank_singletons",
]
