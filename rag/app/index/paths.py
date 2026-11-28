"""索引文件路径规则：只允许应用配置的根目录下的相对路径。

安全要求：
- 数据库中只保存相对索引根目录的路径（如 public/3/faiss.index）；
- 拒绝绝对路径、`..` 穿越、Windows 盘符与反斜杠；
- 任何调用方（HTTP 参数）都不能指定任意文件路径。
"""

from __future__ import annotations

import re
from pathlib import Path, PurePosixPath

from app.utils.errors import index_unavailable

SCOPE_PUBLIC = "public"
_SAFE_SEGMENT = re.compile(r"^[A-Za-z0-9._-]+$")
_ARTIFACT_FILES = ("faiss.index", "bm25.index", "id_map.json", "manifest.json")


def validate_scope(scope: str) -> str:
    if scope != SCOPE_PUBLIC:
        raise index_unavailable("当前仅支持 public 索引", f"scope={scope!r}")
    return scope


def index_root(root: Path) -> Path:
    """返回索引根目录（不存在时创建）。"""
    path = Path(root)
    path.mkdir(parents=True, exist_ok=True)
    return path


def version_dir(root: Path, scope: str, version_id: int) -> Path:
    validate_scope(scope)
    _validate_version_id(version_id)
    return index_root(root) / scope / str(version_id)


def relative_version_dir(scope: str, version_id: int) -> str:
    validate_scope(scope)
    _validate_version_id(version_id)
    return f"{scope}/{version_id}"


def relative_faiss_path(scope: str, version_id: int) -> str:
    return f"{relative_version_dir(scope, version_id)}/faiss.index"


def relative_bm25_path(scope: str, version_id: int) -> str:
    return f"{relative_version_dir(scope, version_id)}/bm25.index"


def relative_index_dir(scope: str, version_id: int) -> str:
    """数据库 faiss_path 的目录部分（用于定位同名 id_map/manifest）。"""
    return relative_version_dir(scope, version_id)


def artifact_path_by_relative(root: Path, relative: str) -> Path:
    """把数据库里的相对路径解析为根目录下的绝对路径，越界即拒绝。"""
    return _resolve_under_root(root, relative)


def resolve_faiss_path(root: Path, stored_path: str) -> Path:
    """由 knowledge_index_version.faiss_path 解析索引文件，并校验文件名。"""
    target = _resolve_under_root(root, stored_path)
    if target.name != "faiss.index":
        raise index_unavailable("索引路径文件名非法", f"name={target.name!r}")
    return target


def resolve_bm25_path(root: Path, stored_path: str) -> Path:
    """由 knowledge_index_version.bm25_path 解析 BM25 文件，并校验文件名。"""
    target = _resolve_under_root(root, stored_path)
    if target.name != "bm25.index":
        raise index_unavailable("BM25 索引路径文件名非法", f"name={target.name!r}")
    return target


def _resolve_under_root(root: Path, relative: str) -> Path:
    if not relative or not isinstance(relative, str):
        raise index_unavailable("索引路径为空")
    if "\\" in relative:
        raise index_unavailable("索引路径不允许反斜杠")
    pure = PurePosixPath(relative)
    if pure.is_absolute() or ":" in relative:
        raise index_unavailable("索引路径不允许绝对路径")
    for part in pure.parts:
        if part in ("..", ".", "") or not _SAFE_SEGMENT.match(part):
            raise index_unavailable("索引路径包含非法片段", f"part={part!r}")
    root_resolved = Path(root).resolve()
    target = (root_resolved / Path(*pure.parts)).resolve()
    if target != root_resolved and root_resolved not in target.parents:
        raise index_unavailable("索引路径越出索引根目录")
    return target


def _validate_version_id(version_id: int) -> None:
    if not isinstance(version_id, int) or isinstance(version_id, bool) or version_id <= 0:
        raise index_unavailable("索引版本号非法", f"version_id={version_id!r}")


def artifact_files() -> tuple[str, ...]:
    return _ARTIFACT_FILES
