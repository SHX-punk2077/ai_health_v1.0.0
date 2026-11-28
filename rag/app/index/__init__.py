"""FAISS 向量索引：构建、持久化、完整性校验与加载。"""

from app.index.builder import BuildChunk, BuildResult, build_index
from app.index.registry import ActiveIndexCache, LoadedIndex, load_index

__all__ = [
    "ActiveIndexCache",
    "BuildChunk",
    "BuildResult",
    "LoadedIndex",
    "build_index",
    "load_index",
]
