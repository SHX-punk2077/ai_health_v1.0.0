"""稳定错误码：HTTP 层统一转成 {"code","message","detail"}，不返回绝对路径。"""

from __future__ import annotations

from dataclasses import dataclass, field


@dataclass
class RagError(Exception):
    """业务异常。code 稳定可判定，message 面向调用方，detail 只用于日志/排查。"""

    code: str
    http_status: int
    message: str
    detail: str = ""
    extra: dict[str, object] = field(default_factory=dict)

    def __str__(self) -> str:  # pragma: no cover - 仅日志
        return (
            f"[{self.code}] {self.message}: {self.detail}"
            if self.detail
            else f"[{self.code}] {self.message}"
        )


# 401：内部令牌缺失或不匹配
def auth_failed(detail: str = "") -> RagError:
    return RagError("AUTH_FAILED", 401, "内部接口认证失败", detail)


# 400：参数缺失或非法
def invalid_param(message: str, detail: str = "") -> RagError:
    return RagError("INVALID_PARAM", 400, message, detail)


# 413：文件超过大小上限
def file_too_large(limit: int, actual: int) -> RagError:
    return RagError(
        "FILE_TOO_LARGE",
        413,
        f"文件超过大小上限（{limit} 字节）",
        f"actual={actual}",
    )


# 415：扩展名不支持
def unsupported_format(ext: str) -> RagError:
    return RagError("UNSUPPORTED_FORMAT", 415, "仅支持 .txt/.md/.pdf", f"extension={ext!r}")


# 422：空文件 / 编码错误 / PDF 无文本 / PDF 损坏
def empty_file() -> RagError:
    return RagError("EMPTY_FILE", 422, "文件内容为空")


def invalid_text_encoding(detail: str = "") -> RagError:
    return RagError("INVALID_TEXT_ENCODING", 422, "文本必须是有效的 UTF-8", detail)


def pdf_parse_failed(detail: str = "") -> RagError:
    return RagError("PDF_PARSE_FAILED", 422, "PDF 解析失败，文件可能已损坏或加密", detail)


def pdf_no_text(detail: str = "") -> RagError:
    return RagError(
        "PDF_NO_TEXT",
        422,
        "PDF 未提取到文本，可能是扫描件；当前版本无 OCR 能力",
        detail,
    )


# 422：解析后没有可用文本（例如全是空白页）
def no_content(detail: str = "") -> RagError:
    return RagError("NO_CONTENT", 422, "文档没有可用文本内容", detail)


# 503：Embedding 模型不可用（缺失、加载失败、维度不一致）
def embedding_unavailable(message: str, detail: str = "") -> RagError:
    return RagError("EMBEDDING_UNAVAILABLE", 503, message, detail)


# 500：向量生成失败（推理异常、NaN/Inf、零向量）
def embedding_failed(message: str, detail: str = "") -> RagError:
    return RagError("EMBEDDING_FAILED", 500, message, detail)


# 503：索引不可用（不存在 active 索引、文件缺失、校验失败）
def index_unavailable(message: str, detail: str = "") -> RagError:
    return RagError("INDEX_UNAVAILABLE", 503, message, detail)


# 500：索引构建失败
def index_build_failed(message: str, detail: str = "") -> RagError:
    return RagError("INDEX_BUILD_FAILED", 500, message, detail)


# 409：索引状态冲突（已有构建在跑、版本状态不允许该操作）
def index_conflict(message: str, detail: str = "") -> RagError:
    return RagError("INDEX_CONFLICT", 409, message, detail)


# 422：没有可构建的合格 Chunk
def no_eligible_chunks(detail: str = "") -> RagError:
    return RagError("NO_ELIGIBLE_CHUNKS", 422, "没有符合条件的公共知识切片", detail)


# 503：Rerank 不可用（模型缺失、加载失败、已关闭）
def rerank_unavailable(message: str, detail: str = "") -> RagError:
    return RagError("RERANK_UNAVAILABLE", 503, message, detail)


# 504：Rerank 推理超时（调用方应降级回 RRF 结果）
def rerank_timeout(message: str, detail: str = "") -> RagError:
    return RagError("RERANK_TIMEOUT", 504, message, detail)


# 500：Rerank 推理异常（输出数量/数值非法）
def rerank_failed(message: str, detail: str = "") -> RagError:
    return RagError("RERANK_FAILED", 500, message, detail)


# 502：Go 后端写入失败
def persist_failed(message: str, detail: str = "") -> RagError:
    return RagError("PERSIST_FAILED", 502, message, detail)


# 500：未预期异常
def internal_error(detail: str = "") -> RagError:
    return RagError("INTERNAL_ERROR", 500, "服务内部错误", detail)
