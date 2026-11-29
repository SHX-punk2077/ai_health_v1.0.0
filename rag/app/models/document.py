"""解析/清洗/分块的数据结构（不含数据库字段，持久化由 Go 负责）。"""

from __future__ import annotations

from dataclasses import dataclass, field


@dataclass(frozen=True)
class ParsedBlock:
    """解析出的逻辑块：正文 + 标题路径 + 页码（PDF 才有）。"""

    text: str
    heading_path: tuple[str, ...] = ()
    page_no: int | None = None
    order: int = 0


@dataclass
class ParsedDocument:
    blocks: list[ParsedBlock]
    source_format: str
    parser: str
    page_count: int | None = None
    warnings: list[str] = field(default_factory=list)

    def raw_text(self) -> str:
        return "\n\n".join(b.text for b in self.blocks)


@dataclass
class CleanedDocument:
    blocks: list[ParsedBlock]
    raw_hash: str
    clean_hash: str
    removed_lines: int = 0

    def clean_text(self) -> str:
        return "\n\n".join(b.text for b in self.blocks)


@dataclass(frozen=True)
class Chunk:
    chunk_index: int
    content: str
    content_hash: str
    token_count: int
    heading_path: str | None
    page_no: int | None
    metadata: dict[str, object]
