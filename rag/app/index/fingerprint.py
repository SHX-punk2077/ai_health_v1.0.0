"""Embedding 模型与预处理指纹：用于索引可追溯性与加载时的兼容性校验。

为什么需要：索引产物一旦与模型/分词/预处理规则错配，检索结果会静默变差，
因此把模型权重、tokenizer、预处理版本、最大输入长度、归一化策略写进 manifest，
加载时逐项比对；不一致必须 INDEX_UNAVAILABLE，不允许“能跑就算兼容”。

兼容策略（Step 3A → 3B）：
- manifest 带 fingerprint：逐项严格校验；
- manifest 不带 fingerprint（Step 3A 产物）：按 legacy 处理，仅按模型名/维度校验，
  并在加载结果里标记 fingerprintStatus="legacy"；
- fingerprint 版本号不认识：拒绝加载（宁可重建，不可误用）。
"""

from __future__ import annotations

import hashlib
import json
from functools import lru_cache
from pathlib import Path
from typing import Any

from app.index.tokenization import PREPROCESS_VERSION
from app.utils.errors import index_build_failed, index_unavailable

FINGERPRINT_VERSION = 1
_MODEL_FILE_CANDIDATES = ("model_optimized.onnx", "model.onnx")
_TOKENIZER_FILE = "tokenizer.json"


def compute_fingerprint(
    *,
    embedding_model: str,
    dimension: int,
    model_dir: Path | str | None,
    max_length: int,
    normalize: bool = True,
) -> dict[str, Any]:
    """计算当前运行环境的索引指纹；缺文件直接失败（构建期不允许残缺指纹）。"""
    if dimension <= 0:
        raise index_build_failed("Embedding 维度必须为正数", f"dimension={dimension}")
    directory = Path(model_dir) if model_dir else None
    if directory is None or not directory.is_dir():
        raise index_build_failed("Embedding 模型目录不存在，无法生成索引指纹", f"dir={directory}")

    model_file = _pick_model_file(directory)
    tokenizer_file = directory / _TOKENIZER_FILE
    if not tokenizer_file.is_file():
        raise index_build_failed("模型目录缺少 tokenizer.json", f"dir={directory}")

    return {
        "version": FINGERPRINT_VERSION,
        "embeddingModel": embedding_model,
        "dimension": int(dimension),
        "maxLength": int(max_length),
        "normalize": bool(normalize),
        "preprocessVersion": PREPROCESS_VERSION,
        "modelFile": model_file.name,
        "modelSha256": file_sha256(model_file),
        "tokenizerFile": tokenizer_file.name,
        "tokenizerSha256": file_sha256(tokenizer_file),
    }


def check_fingerprint(manifest_fingerprint: Any, current: dict[str, Any]) -> str:
    """比对 manifest 指纹与当前环境；返回 "verified" 或 "legacy"。

    legacy：manifest 没有指纹（Step 3A 产物），只能按模型名/维度判断，需在结果里标注。
    """
    if manifest_fingerprint is None:
        return "legacy"
    if not isinstance(manifest_fingerprint, dict):
        raise index_unavailable("manifest 中的模型指纹结构非法")
    if not current or "modelSha256" not in current:
        # 没有当前环境指纹就无法判断兼容性，宁可拒绝也不静默放行
        raise index_unavailable("缺少当前模型指纹，无法校验索引兼容性")
    version = manifest_fingerprint.get("version")
    if version != FINGERPRINT_VERSION:
        raise index_unavailable(
            "索引指纹版本与当前实现不兼容", f"index_version={version!r} current={FINGERPRINT_VERSION}"
        )
    required = (
        "embeddingModel",
        "dimension",
        "maxLength",
        "normalize",
        "preprocessVersion",
        "modelSha256",
        "tokenizerSha256",
    )
    missing = [key for key in required if key not in manifest_fingerprint]
    if missing:
        raise index_unavailable("manifest 指纹缺少字段", ",".join(missing))

    mismatches: list[str] = []
    if manifest_fingerprint["embeddingModel"] != current["embeddingModel"]:
        mismatches.append("embeddingModel")
    if int(manifest_fingerprint["dimension"]) != int(current["dimension"]):
        mismatches.append("dimension")
    if int(manifest_fingerprint["maxLength"]) != int(current["maxLength"]):
        mismatches.append("maxLength")
    if bool(manifest_fingerprint["normalize"]) != bool(current["normalize"]):
        mismatches.append("normalize")
    if manifest_fingerprint["preprocessVersion"] != current["preprocessVersion"]:
        mismatches.append("preprocessVersion")
    if manifest_fingerprint["modelSha256"] != current["modelSha256"]:
        mismatches.append("modelSha256")
    if manifest_fingerprint["tokenizerSha256"] != current["tokenizerSha256"]:
        mismatches.append("tokenizerSha256")
    if mismatches:
        raise index_unavailable("索引指纹与当前模型/预处理不一致，拒绝检索", ",".join(mismatches))
    return "verified"


def model_max_length(model_dir: Path | str | None, default: int) -> int:
    """从模型 config.json 读 max_position_embeddings，读不到时用配置值。"""
    if not model_dir:
        return default
    config_path = Path(model_dir) / "config.json"
    try:
        payload = json.loads(config_path.read_text(encoding="utf-8"))
    except (OSError, ValueError):
        return default
    value = payload.get("max_position_embeddings")
    if isinstance(value, int) and value > 0:
        return value
    return default


def file_sha256(path: Path) -> str:
    return _sha256_cached(str(path.resolve()), path.stat().st_size, path.stat().st_mtime_ns)


@lru_cache(maxsize=16)
def _sha256_cached(path: str, size: int, mtime_ns: int) -> str:  # noqa: ARG001 - 缓存键含大小与修改时间
    """大模型文件哈希只算一次：按 (路径, 大小, mtime) 缓存。"""
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for block in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(block)
    return digest.hexdigest()


def _pick_model_file(directory: Path) -> Path:
    for name in _MODEL_FILE_CANDIDATES:
        candidate = directory / name
        if candidate.is_file():
            return candidate
    onnx_files = sorted(directory.glob("*.onnx"))
    if len(onnx_files) == 1:
        return onnx_files[0]
    raise index_build_failed("模型目录缺少 ONNX 权重文件", f"dir={directory}")
