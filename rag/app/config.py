"""Sidecar 运行期配置：只从环境变量读取，不落盘、不返回给调用方。

安全约束：
- 内部接口令牌缺失时服务不拒绝启动，但所有内部请求都会被拒绝（fail-closed）；
- Sidecar 不持有 MySQL 凭据，只持有 Go 内部接口地址与令牌。
"""

from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path

_MIN_CHUNK_CHARS = 200
_MAX_CHUNK_CHARS = 2000
_MIN_OVERLAP = 0
_MAX_OVERLAP_RATIO = 0.5
_MIN_FILE_BYTES = 1024
_MAX_FILE_BYTES_CAP = 64 * 1024 * 1024

# rag/ 根目录（app/config.py 的上一级）
RAG_ROOT = Path(__file__).resolve().parents[1]


# P2-10-R6-D：敏感配置支持 "_FILE" 形式的只读文件注入。
_MAX_SECRET_BYTES = 64 * 1024
_SECRET_FILE_SUFFIX = "_FILE"


class SecretConfigError(RuntimeError):
    """敏感配置解析失败；错误信息只含变量名与路径，绝不含密钥内容。"""


def _read_secret_file(file_var: str, path: str) -> str:
    """读取密钥文件；缺失/为空/不可读/超限一律 fail-closed。"""
    target = Path(path)
    try:
        if target.is_dir():
            raise SecretConfigError(f"{file_var}: 路径是目录，必须是普通文件: {path}")
        size = target.stat().st_size
    except FileNotFoundError as exc:
        raise SecretConfigError(f"{file_var}: 密钥文件不存在: {path}") from exc
    except OSError as exc:
        raise SecretConfigError(f"{file_var}: 无法读取密钥文件: {path}: {exc.strerror}") from exc
    if size <= 0:
        raise SecretConfigError(f"{file_var}: 密钥文件内容为空: {path}")
    if size > _MAX_SECRET_BYTES:
        raise SecretConfigError(f"{file_var}: 密钥文件过大（上限 {_MAX_SECRET_BYTES} 字节）: {path}")
    try:
        raw = target.read_text(encoding="utf-8")
    except (OSError, UnicodeDecodeError) as exc:
        raise SecretConfigError(f"{file_var}: 无法读取密钥文件: {path}: {exc}") from exc
    value = raw.rstrip("\r\n")
    if not value.strip():
        raise SecretConfigError(f"{file_var}: 密钥文件内容为空: {path}")
    return value


def _env_secret(name: str, default: str = "") -> str:
    """按「NAME_FILE → NAME」的确定性顺序解析敏感配置。

    规则（fail-closed，禁止静默回退）：
    1. NAME 与 NAME_FILE 同时非空 → 冲突错误；
    2. 仅 NAME_FILE → 读文件；缺失/为空/不可读一律报错，绝不回退到 NAME；
    3. 仅 NAME → 使用环境变量（开发与既有部署兼容）；
    4. 都为空 → 返回 default。
    """
    file_var = name + _SECRET_FILE_SUFFIX
    file_path = os.environ.get(file_var, "").strip()
    env_value = os.environ.get(name, "")

    if file_path and env_value:
        raise SecretConfigError(
            f"{name} 与 {file_var} 不能同时设置（请二选一；生产推荐只用 {file_var}）"
        )
    if file_path:
        return _read_secret_file(file_var, file_path)
    return env_value or default


def _env_str(name: str, default: str) -> str:
    value = os.environ.get(name, "").strip()
    return value or default


def _env_int(name: str, default: int) -> int:
    raw = os.environ.get(name, "").strip()
    if not raw:
        return default
    try:
        return int(raw)
    except ValueError as exc:  # pragma: no cover - 启动期配置错误
        raise ValueError(f"环境变量 {name} 必须是整数") from exc


def _env_bool(name: str, default: bool) -> bool:
    raw = os.environ.get(name, "").strip().lower()
    if not raw:
        return default
    if raw in {"1", "true", "yes", "on"}:
        return True
    if raw in {"0", "false", "no", "off"}:
        return False
    raise ValueError(f"环境变量 {name} 必须是布尔值（true/false）")


def _env_float(name: str, default: float) -> float:
    raw = os.environ.get(name, "").strip()
    if not raw:
        return default
    try:
        return float(raw)
    except ValueError as exc:  # pragma: no cover - 启动期配置错误
        raise ValueError(f"环境变量 {name} 必须是数字") from exc


@dataclass(frozen=True)
class Settings:
    """不可变配置，测试可显式构造。"""

    internal_token: str = ""
    go_base_url: str = "http://127.0.0.1:8080"
    go_internal_token: str = ""
    go_timeout_seconds: float = 30.0
    max_file_bytes: int = 10 * 1024 * 1024
    chunk_max_chars: int = 700
    chunk_overlap_chars: int = 80
    max_chunks: int = 2000
    # Embedding：本地 ONNX 模型，维度必须与已建索引一致
    embedding_model: str = "BAAI/bge-small-zh-v1.5"
    embedding_model_path: str = ""
    embedding_dimension: int = 512
    embedding_batch_size: int = 16
    embedding_max_length: int = 512
    # 索引根目录：相对路径以 rag/ 为基准；数据库中只保存其下相对路径
    index_root: str = "data/indexes"
    retrieval_max_query_chars: int = 500
    retrieval_max_top_k: int = 50
    # BM25 关键词检索参数（集中配置，改动需重建索引：参数会写入 manifest）
    bm25_k1: float = 1.5
    bm25_b: float = 0.75
    # 混合检索：两路各自召回上限、RRF 平滑常数、融合候选上限
    hybrid_faiss_top_n: int = 40
    hybrid_bm25_top_n: int = 40
    rrf_k: int = 60
    hybrid_max_candidates: int = 100
    # Cross-Encoder Rerank：本地 ONNX 模型，失败/超时由 Go 层降级回 RRF
    rerank_enabled: bool = True
    rerank_model: str = "BAAI/bge-reranker-base"
    rerank_model_path: str = ""
    rerank_device: str = "cpu"
    rerank_max_candidates: int = 30
    rerank_default_top_k: int = 5
    rerank_max_top_k: int = 10
    rerank_max_query_chars: int = 500
    rerank_max_document_chars: int = 1024
    rerank_batch_size: int = 8
    rerank_timeout_seconds: float = 10.0
    rerank_threads: int = 0
    rerank_preload: bool = False

    def __post_init__(self) -> None:
        if not _MIN_CHUNK_CHARS <= self.chunk_max_chars <= _MAX_CHUNK_CHARS:
            raise ValueError(f"chunk_max_chars 必须在 {_MIN_CHUNK_CHARS}~{_MAX_CHUNK_CHARS} 之间")
        if (
            not _MIN_OVERLAP
            <= self.chunk_overlap_chars
            <= int(self.chunk_max_chars * _MAX_OVERLAP_RATIO)
        ):
            raise ValueError("chunk_overlap_chars 必须 >=0 且不超过最大长度的 50%")
        if not _MIN_FILE_BYTES <= self.max_file_bytes <= _MAX_FILE_BYTES_CAP:
            raise ValueError(f"max_file_bytes 必须在 {_MIN_FILE_BYTES}~{_MAX_FILE_BYTES_CAP} 之间")
        if not 1 <= self.max_chunks <= 10000:
            raise ValueError("max_chunks 必须在 1~10000 之间")
        if self.go_timeout_seconds <= 0:
            raise ValueError("go_timeout_seconds 必须为正数")
        if not 8 <= self.embedding_dimension <= 4096:
            raise ValueError("embedding_dimension 必须在 8~4096 之间")
        if not 1 <= self.embedding_batch_size <= 256:
            raise ValueError("embedding_batch_size 必须在 1~256 之间")
        if not 16 <= self.embedding_max_length <= 4096:
            raise ValueError("embedding_max_length 必须在 16~4096 之间")
        if not 0.1 <= self.bm25_k1 <= 10:
            raise ValueError("bm25_k1 必须在 0.1~10 之间")
        if not 0.0 <= self.bm25_b <= 1.0:
            raise ValueError("bm25_b 必须在 0~1 之间")
        if not 1 <= self.rrf_k <= 1000:
            raise ValueError("rrf_k 必须在 1~1000 之间")
        if not 1 <= self.hybrid_faiss_top_n <= 200:
            raise ValueError("hybrid_faiss_top_n 必须在 1~200 之间")
        if not 1 <= self.hybrid_bm25_top_n <= 200:
            raise ValueError("hybrid_bm25_top_n 必须在 1~200 之间")
        if not 1 <= self.hybrid_max_candidates <= 200:
            raise ValueError("hybrid_max_candidates 必须在 1~200 之间")
        if not self.embedding_model:
            raise ValueError("embedding_model 不能为空")
        if not 1 <= self.retrieval_max_query_chars <= 2000:
            raise ValueError("retrieval_max_query_chars 必须在 1~2000 之间")
        if not 1 <= self.retrieval_max_top_k <= 200:
            raise ValueError("retrieval_max_top_k 必须在 1~200 之间")
        if not self.index_root.strip():
            raise ValueError("index_root 不能为空")
        if not 1 <= self.rerank_max_candidates <= 100:
            raise ValueError("rerank_max_candidates 必须在 1~100 之间")
        if not 1 <= self.rerank_default_top_k <= 50:
            raise ValueError("rerank_default_top_k 必须在 1~50 之间")
        if not self.rerank_default_top_k <= self.rerank_max_top_k <= 50:
            raise ValueError("rerank_max_top_k 必须在 default_top_k~50 之间")
        if not 1 <= self.rerank_max_query_chars <= 2000:
            raise ValueError("rerank_max_query_chars 必须在 1~2000 之间")
        if not 16 <= self.rerank_max_document_chars <= 8192:
            raise ValueError("rerank_max_document_chars 必须在 16~8192 之间")
        if not 1 <= self.rerank_batch_size <= 64:
            raise ValueError("rerank_batch_size 必须在 1~64 之间")
        if self.rerank_timeout_seconds <= 0:
            raise ValueError("rerank_timeout_seconds 必须为正数")
        if self.rerank_threads < 0:
            raise ValueError("rerank_threads 不能为负数")
        if not self.rerank_model.strip():
            raise ValueError("rerank_model 不能为空")
        if self.rerank_device not in {"cpu", "cuda"}:
            raise ValueError("rerank_device 只能是 cpu 或 cuda")

    @property
    def index_root_path(self) -> Path:
        """索引根目录绝对路径；相对路径一律以 rag/ 为基准。"""
        root = Path(self.index_root)
        return root if root.is_absolute() else (RAG_ROOT / root)

    @property
    def effective_go_token(self) -> str:
        return self.go_internal_token or self.internal_token

    @classmethod
    def from_env(cls) -> "Settings":
        internal_token = _env_secret("RAG_INTERNAL_TOKEN", "")
        return cls(
            internal_token=internal_token,
            go_base_url=_env_str("RAG_GO_BASE_URL", "http://127.0.0.1:8080").rstrip("/"),
            go_internal_token=_env_secret("RAG_GO_INTERNAL_TOKEN", ""),
            go_timeout_seconds=_env_float("RAG_GO_TIMEOUT_SECONDS", 30.0),
            max_file_bytes=_env_int("RAG_MAX_FILE_BYTES", 10 * 1024 * 1024),
            chunk_max_chars=_env_int("RAG_CHUNK_MAX_CHARS", 700),
            chunk_overlap_chars=_env_int("RAG_CHUNK_OVERLAP_CHARS", 80),
            max_chunks=_env_int("RAG_MAX_CHUNKS", 2000),
            embedding_model=_env_str("RAG_EMBEDDING_MODEL", "BAAI/bge-small-zh-v1.5"),
            embedding_model_path=_env_str("RAG_EMBEDDING_MODEL_PATH", ""),
            embedding_dimension=_env_int("RAG_EMBEDDING_DIMENSION", 512),
            embedding_batch_size=_env_int("RAG_EMBEDDING_BATCH_SIZE", 16),
            embedding_max_length=_env_int("RAG_EMBEDDING_MAX_LENGTH", 512),
            index_root=_env_str("RAG_INDEX_ROOT", "data/indexes"),
            retrieval_max_query_chars=_env_int("RAG_RETRIEVAL_MAX_QUERY_CHARS", 500),
            retrieval_max_top_k=_env_int("RAG_RETRIEVAL_MAX_TOP_K", 50),
            bm25_k1=_env_float("RAG_BM25_K1", 1.5),
            bm25_b=_env_float("RAG_BM25_B", 0.75),
            hybrid_faiss_top_n=_env_int("RAG_HYBRID_FAISS_TOP_N", 40),
            hybrid_bm25_top_n=_env_int("RAG_HYBRID_BM25_TOP_N", 40),
            rrf_k=_env_int("RAG_RRF_K", 60),
            hybrid_max_candidates=_env_int("RAG_HYBRID_MAX_CANDIDATES", 100),
            rerank_enabled=_env_bool("RAG_RERANK_ENABLED", True),
            rerank_model=_env_str("RAG_RERANK_MODEL", "BAAI/bge-reranker-base"),
            rerank_model_path=_env_str("RAG_RERANK_MODEL_PATH", ""),
            rerank_device=_env_str("RAG_RERANK_DEVICE", "cpu"),
            rerank_max_candidates=_env_int("RAG_RERANK_MAX_CANDIDATES", 30),
            rerank_default_top_k=_env_int("RAG_RERANK_DEFAULT_TOP_K", 5),
            rerank_max_top_k=_env_int("RAG_RERANK_MAX_TOP_K", 10),
            rerank_max_query_chars=_env_int("RAG_RERANK_MAX_QUERY_CHARS", 500),
            rerank_max_document_chars=_env_int("RAG_RERANK_MAX_DOCUMENT_CHARS", 1024),
            rerank_batch_size=_env_int("RAG_RERANK_BATCH_SIZE", 8),
            rerank_timeout_seconds=_env_float("RAG_RERANK_TIMEOUT_SECONDS", 10.0),
            rerank_threads=_env_int("RAG_RERANK_THREADS", 0),
            rerank_preload=_env_bool("RAG_RERANK_PRELOAD", False),
        )