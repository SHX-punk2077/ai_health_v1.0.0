"""测试替身：确定性假编码器与假 Cross-Encoder，避免常规测试加载真实 ONNX 模型。"""

from __future__ import annotations

import hashlib
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Callable, Sequence

import numpy as np

from app.index.artifacts import (
    FAISS_FILE,
    ID_MAP_FILE,
    MANIFEST_FILE,
    IdMapEntry,
    compute_checksum,
    write_id_map,
    write_manifest,
)
from app.index.faiss_index import INDEX_TYPE, METRIC, create_faiss_index, write_faiss_index
from app.index.tokenization import PREPROCESS_VERSION


class FakeEncoder:
    """按文本 sha256 生成确定性向量，已 L2 归一化，语义无关但维度与排序稳定。"""

    def __init__(self, dimension: int = 8, model_name: str = "fake-encoder-v1") -> None:
        self._dimension = dimension
        self._model_name = model_name
        self.calls: list[list[str]] = []

    @property
    def model_name(self) -> str:
        return self._model_name

    @property
    def dimension(self) -> int:
        return self._dimension

    def encode_documents(self, texts: Sequence[str]) -> np.ndarray:
        self.calls.append(list(texts))
        return self._encode(texts)

    def encode_query(self, text: str) -> np.ndarray:
        return self._encode([text])

    def fingerprint(self) -> dict[str, object]:
        """与真实编码器同结构的假指纹，测试可覆盖字段做不兼容场景。"""
        return {
            "version": 1,
            "embeddingModel": self._model_name,
            "dimension": self._dimension,
            "maxLength": 512,
            "normalize": True,
            "preprocessVersion": PREPROCESS_VERSION,
            "modelFile": "model_optimized.onnx",
            "modelSha256": "a" * 64,
            "tokenizerFile": "tokenizer.json",
            "tokenizerSha256": "b" * 64,
        }

    def _encode(self, texts: Sequence[str]) -> np.ndarray:
        rows = [self._vector(text) for text in texts]
        return np.asarray(rows, dtype=np.float32)

    def _vector(self, text: str) -> np.ndarray:
        seed = hashlib.sha256(text.encode("utf-8")).digest()
        raw = np.frombuffer(seed, dtype=np.uint8).astype(np.float32) + 1.0
        vec = raw[: self._dimension].copy()
        return vec / np.linalg.norm(vec)


class FakeCrossEncoder:
    """可编排的假重排模型：记录调用、可控延迟/异常/输出，避免真实推理。"""

    def __init__(
        self,
        scorer: Callable[[str, str], float] | None = None,
        *,
        delay: float = 0.0,
        outputs: Sequence[float] | None = None,
        load_error: Exception | None = None,
        score_error: Exception | None = None,
        name: str = "fake-reranker-v1",
    ) -> None:
        self.name = name
        self.calls: list[dict[str, object]] = []
        self.load_calls = 0
        self._scorer = scorer or (lambda _query, _doc: 0.0)
        self._delay = delay
        self._outputs = list(outputs) if outputs is not None else None
        self._load_error = load_error
        self._score_error = score_error

    def load(self) -> None:
        self.load_calls += 1
        if self._load_error is not None:
            raise self._load_error

    def score(
        self, query: str, documents: Sequence[str], *, batch_size: int
    ) -> list[float]:
        self.calls.append(
            {"query": query, "documents": list(documents), "batch_size": batch_size}
        )
        if self._delay:
            time.sleep(self._delay)
        if self._score_error is not None:
            raise self._score_error
        if self._outputs is not None:
            return list(self._outputs)
        return [float(self._scorer(query, doc)) for doc in documents]


def build_legacy_vector_index(
    root: Path,
    *,
    version_id: int,
    items: Sequence[tuple[int, str, int, int]],
    encoder: FakeEncoder,
    scope: str = "public",
) -> dict[str, object]:
    """构造 Step 3A 时代的 legacy 纯向量索引：faiss.index + id_map.json + manifest.json。

    与真实 legacy 产物一致：manifest 不写 indexKind/fingerprint，也不存在 bm25.index。
    items = (chunk_id, content, document_id, document_version)，content_hash 取 sha256(content)，
    与 test_retrieval._chunk 生成的 Go 切片 contentHash 保持一致。
    """
    version_dir = Path(root) / scope / str(version_id)
    version_dir.mkdir(parents=True, exist_ok=True)
    chunk_ids = [item[0] for item in items]
    contents = [item[1] for item in items]
    vectors = encoder.encode_documents(contents)
    index = create_faiss_index(
        np.asarray(chunk_ids, dtype=np.int64), vectors, dimension=encoder.dimension
    )
    faiss_path = version_dir / FAISS_FILE
    write_faiss_index(index, faiss_path)
    entries = [
        IdMapEntry(
            faiss_id=chunk_id,
            chunk_id=chunk_id,
            document_id=document_id,
            document_version=document_version,
            content_hash=hashlib.sha256(content.encode("utf-8")).hexdigest(),
        )
        for chunk_id, content, document_id, document_version in items
    ]
    id_map_path = version_dir / ID_MAP_FILE
    write_id_map(
        id_map_path,
        index_version_id=version_id,
        scope=scope,
        embedding_model=encoder.model_name,
        dimension=encoder.dimension,
        entries=entries,
    )
    checksum = compute_checksum(faiss_path, id_map_path)
    manifest = {
        "indexVersionId": version_id,
        "scope": scope,
        "embeddingModel": encoder.model_name,
        "dimension": encoder.dimension,
        "metric": METRIC,
        "indexType": INDEX_TYPE,
        "chunkCount": len(items),
        "faissFile": FAISS_FILE,
        "idMapFile": ID_MAP_FILE,
        "checksum": checksum,
        "builtAt": datetime.now(timezone.utc).replace(microsecond=0).isoformat(),
    }
    write_manifest(version_dir / MANIFEST_FILE, manifest)
    return {
        "indexVersionId": version_id,
        "scope": scope,
        "chunkCount": len(items),
        "checksum": checksum,
        "faissPath": f"{scope}/{version_id}/{FAISS_FILE}",
        "bm25Path": None,
    }

