"""索引产物元数据：id_map.json / manifest.json 的读写与完整性校验。

checksum 定义（与数据库 knowledge_index_version.checksum 一致）：
    混合索引（Step 3B）：sha256( "faiss:<faiss.index 的 sha256>\nid_map:<id_map.json 的 sha256>\nbm25:<bm25.index 的 sha256>\n" )
    向量索引（Step 3A 遗留）：sha256( "faiss:<...>\nid_map:<...>\n" )
manifest 不参与 checksum，避免自我引用；是否含 bm25 由 manifest 的 bm25File 字段决定，
因此 Step 3A 的旧产物仍可校验通过，Step 3B 的新产物必须三件齐全。
"""

from __future__ import annotations

import hashlib
import json
from dataclasses import asdict, dataclass
from datetime import UTC, datetime
from pathlib import Path
from typing import Any, Mapping

from app.index.bm25 import BM25_FILE
from app.index.faiss_index import INDEX_TYPE, METRIC
from app.utils.errors import index_build_failed, index_unavailable

FAISS_FILE = "faiss.index"
ID_MAP_FILE = "id_map.json"
MANIFEST_FILE = "manifest.json"
ID_MAP_VERSION = 1
INDEX_KIND_VECTOR = "vector"
INDEX_KIND_HYBRID = "hybrid"


@dataclass(frozen=True)
class IdMapEntry:
    """FAISS 外部 ID 与 MySQL chunk 的对应关系，一条记录对应一个 chunk。"""

    faiss_id: int
    chunk_id: int
    document_id: int
    document_version: int
    content_hash: str

    @classmethod
    def from_dict(cls, raw: dict[str, Any]) -> "IdMapEntry":
        return cls(
            faiss_id=int(raw["faissId"]),
            chunk_id=int(raw["chunkId"]),
            document_id=int(raw["documentId"]),
            document_version=int(raw["documentVersion"]),
            content_hash=str(raw["contentHash"]),
        )

    def to_dict(self) -> dict[str, Any]:
        data = asdict(self)
        return {
            "faissId": data["faiss_id"],
            "chunkId": data["chunk_id"],
            "documentId": data["document_id"],
            "documentVersion": data["document_version"],
            "contentHash": data["content_hash"],
        }


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for block in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def compute_checksum(faiss_path: Path, id_map_path: Path, bm25_path: Path | None = None) -> str:
    """三件套（混合索引）或两件套（Step 3A 向量索引）的联合校验值。"""
    if not faiss_path.is_file() or not id_map_path.is_file():
        raise index_unavailable("索引产物缺失，无法计算校验值")
    payload = f"faiss:{sha256_file(faiss_path)}\nid_map:{sha256_file(id_map_path)}\n"
    if bm25_path is not None:
        if not bm25_path.is_file():
            raise index_unavailable("BM25 产物缺失，无法计算校验值")
        payload += f"bm25:{sha256_file(bm25_path)}\n"
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()


def write_id_map(
    path: Path,
    *,
    index_version_id: int,
    scope: str,
    embedding_model: str,
    dimension: int,
    entries: list[IdMapEntry],
) -> None:
    if not entries:
        raise index_build_failed("id_map 不能为空")
    payload = {
        "version": ID_MAP_VERSION,
        "indexVersionId": index_version_id,
        "scope": scope,
        "embeddingModel": embedding_model,
        "dimension": dimension,
        "count": len(entries),
        "entries": [entry.to_dict() for entry in entries],
    }
    _write_json(path, payload)


def read_id_map(path: Path) -> tuple[dict[str, Any], list[IdMapEntry]]:
    payload = _read_json(path, "id_map.json")
    raw_entries = payload.get("entries")
    if not isinstance(raw_entries, list) or not raw_entries:
        raise index_unavailable("id_map 为空或结构非法")
    if payload.get("version") != ID_MAP_VERSION:
        raise index_unavailable("id_map 版本不支持", f"version={payload.get('version')!r}")
    try:
        entries = [IdMapEntry.from_dict(item) for item in raw_entries]
    except (KeyError, TypeError, ValueError) as exc:
        raise index_unavailable("id_map 记录结构非法", type(exc).__name__) from exc
    if int(payload.get("count", -1)) != len(entries):
        raise index_unavailable("id_map count 与条目数不一致")
    for entry in entries:
        if entry.faiss_id != entry.chunk_id:
            raise index_unavailable(
                "FAISS ID 与 chunk_id 不一致", f"faissId={entry.faiss_id} chunkId={entry.chunk_id}"
            )
    if len({entry.chunk_id for entry in entries}) != len(entries):
        raise index_unavailable("id_map 存在重复 chunk_id")
    return payload, entries


def write_manifest(path: Path, manifest: dict[str, Any]) -> None:
    _write_json(path, manifest)


def read_manifest(path: Path) -> dict[str, Any]:
    manifest = _read_json(path, "manifest.json")
    required = (
        "indexVersionId",
        "scope",
        "embeddingModel",
        "dimension",
        "metric",
        "indexType",
        "chunkCount",
        "faissFile",
        "idMapFile",
        "checksum",
        "builtAt",
    )
    missing = [key for key in required if key not in manifest]
    if missing:
        raise index_unavailable("manifest 缺少必要字段", ",".join(missing))
    if manifest["faissFile"] != FAISS_FILE or manifest["idMapFile"] != ID_MAP_FILE:
        raise index_unavailable("manifest 文件名非法")
    if manifest["metric"] != METRIC or manifest["indexType"] != INDEX_TYPE:
        raise index_unavailable("manifest 度量方式或索引类型非法")
    kind = manifest.get("indexKind", INDEX_KIND_VECTOR)
    if kind not in (INDEX_KIND_VECTOR, INDEX_KIND_HYBRID):
        raise index_unavailable("manifest 索引种类非法", f"indexKind={kind!r}")
    if kind == INDEX_KIND_HYBRID:
        if manifest.get("bm25File") != BM25_FILE:
            raise index_unavailable("混合索引 manifest 缺少 bm25File 或文件名非法")
        if not isinstance(manifest.get("bm25"), Mapping):
            raise index_unavailable("混合索引 manifest 缺少 bm25 配置快照")
    return manifest


def build_manifest(
    *,
    index_version_id: int,
    scope: str,
    embedding_model: str,
    dimension: int,
    chunk_count: int,
    checksum: str,
    fingerprint: Mapping[str, Any],
    bm25_info: Mapping[str, Any],
    built_at: str | None = None,
) -> dict[str, Any]:
    """Step 3B 混合索引 manifest：模型指纹 + BM25 配置快照 + 三件产物声明。"""
    return {
        "indexVersionId": index_version_id,
        "scope": scope,
        "indexKind": INDEX_KIND_HYBRID,
        "embeddingModel": embedding_model,
        "dimension": dimension,
        "metric": METRIC,
        "indexType": INDEX_TYPE,
        "chunkCount": chunk_count,
        "faissFile": FAISS_FILE,
        "bm25File": BM25_FILE,
        "idMapFile": ID_MAP_FILE,
        "checksum": checksum,
        "fingerprint": dict(fingerprint),
        "bm25": dict(bm25_info),
        "faissVersion": _faiss_version(),
        "builtAt": built_at or datetime.now(UTC).isoformat(timespec="seconds"),
    }


def bm25_path_of(directory: Path, manifest: Mapping[str, Any]) -> Path | None:
    """按 manifest 判断该版本是否含 BM25 产物，并返回其路径。"""
    if manifest.get("indexKind", INDEX_KIND_VECTOR) != INDEX_KIND_HYBRID:
        return None
    return Path(directory) / BM25_FILE


def verify_artifacts(
    directory: Path,
    *,
    version_id: int,
    dimension: int,
    embedding_model: str,
    expected_checksum: str | None = None,
) -> tuple[dict[str, Any], list[IdMapEntry]]:
    """校验目录内产物彼此一致；任何不一致都拒绝加载。"""
    faiss_path = directory / FAISS_FILE
    id_map_path = directory / ID_MAP_FILE
    manifest_path = directory / MANIFEST_FILE
    for path in (faiss_path, id_map_path, manifest_path):
        if not path.is_file():
            raise index_unavailable("索引产物缺失", f"file={path.name}")

    manifest = read_manifest(manifest_path)
    id_map_meta, entries = read_id_map(id_map_path)
    bm25_path = bm25_path_of(directory, manifest)
    if bm25_path is not None and not bm25_path.is_file():
        raise index_unavailable("BM25 索引文件缺失", f"file={bm25_path.name}")

    if int(manifest["indexVersionId"]) != version_id or int(id_map_meta.get("indexVersionId", -1)) != version_id:
        raise index_unavailable("索引版本号与请求不一致")
    if manifest["scope"] != id_map_meta.get("scope") or int(manifest["chunkCount"]) != len(entries):
        raise index_unavailable("manifest 与 id_map 不一致")
    if int(manifest["dimension"]) != dimension:
        raise index_unavailable(
            "索引维度与当前模型不一致",
            f"index_dim={manifest['dimension']} model_dim={dimension}",
        )
    if manifest["embeddingModel"] != embedding_model:
        raise index_unavailable(
            "索引模型与当前配置不一致",
            f"index_model={manifest['embeddingModel']} configured={embedding_model}",
        )
    actual = compute_checksum(faiss_path, id_map_path, bm25_path)
    if actual != manifest["checksum"]:
        raise index_unavailable("索引 checksum 校验失败")
    if expected_checksum and actual != expected_checksum:
        raise index_unavailable("索引 checksum 与数据库记录不一致")
    return manifest, entries


def _write_json(path: Path, payload: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    text = json.dumps(payload, ensure_ascii=False, indent=2, sort_keys=False)
    path.write_text(text + "\n", encoding="utf-8")


def _read_json(path: Path, label: str) -> dict[str, Any]:
    if not path.is_file():
        raise index_unavailable("索引产物缺失", f"file={label}")
    try:
        payload = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        raise index_unavailable(f"{label} 无法解析", type(exc).__name__) from exc
    if not isinstance(payload, dict):
        raise index_unavailable(f"{label} 结构非法")
    return payload


def _faiss_version() -> str:
    try:
        import faiss

        return str(getattr(faiss, "__version__", "unknown"))
    except ImportError:  # pragma: no cover - faiss 是硬依赖
        return "unknown"
