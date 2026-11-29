"""解析器公共契约与分发。

安全边界：
- 只按扩展名 + 文件头识别格式，不执行文档中的任何脚本/宏；
- 解析失败统一抛 RagError，不把异常原文（可能含路径）透给调用方。
"""

from __future__ import annotations

from pathlib import PurePosixPath  # noqa: F401  （仅用于类型说明，不接触真实路径）

from app.config import Settings
from app.models.document import ParsedDocument
from app.utils.errors import unsupported_format

SUPPORTED_EXTENSIONS = (".txt", ".md", ".pdf")


def detect_format(filename: str, data: bytes) -> str:
    """扩展名白名单 + 文件头嗅探，二者不一致时拒绝。"""
    suffix = PurePosixPath(filename.replace("\\", "/")).suffix.lower()
    if suffix not in SUPPORTED_EXTENSIONS:
        raise unsupported_format(suffix)

    if suffix == ".pdf":
        if not data.lstrip()[:5].startswith(b"%PDF-"):
            # 扩展名是 .pdf 但内容不是 PDF：按损坏 PDF 处理
            from app.utils.errors import pdf_parse_failed

            raise pdf_parse_failed("missing %PDF- header")
        return "pdf"

    # 文本文件：拒绝明显二进制内容（含 NUL 字节）
    if b"\x00" in data[:4096]:
        from app.utils.errors import invalid_text_encoding

        raise invalid_text_encoding("binary content detected")
    return "md" if suffix == ".md" else "txt"


def parse_document(filename: str, data: bytes, settings: Settings) -> ParsedDocument:
    fmt = detect_format(filename, data)
    if fmt == "pdf":
        from app.parsers.pdf import parse_pdf

        return parse_pdf(data)
    if fmt == "md":
        from app.parsers.markdown import parse_markdown

        return parse_markdown(data)
    from app.parsers.text import parse_text

    return parse_text(data)
