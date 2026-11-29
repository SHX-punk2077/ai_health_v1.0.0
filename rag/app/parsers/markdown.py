"""Markdown 解析：保留 ATX 标题层级（# ~ ######），段落按空行切分。

不渲染 HTML、不执行内联代码。标题文本会并入该节第一段正文，避免出现只有标题的切片；
标题路径（heading_path）同时写入每个块的元数据。
"""

from __future__ import annotations

import re

from app.models.document import ParsedBlock, ParsedDocument
from app.parsers.text import decode_utf8
from app.utils.errors import no_content

_ATX = re.compile(r"^(#{1,6})\s+(.*?)\s*#*\s*$")


def _clean_heading(raw: str) -> str:
    return raw.strip()


def parse_markdown(data: bytes) -> ParsedDocument:
    text = decode_utf8(data)
    blocks: list[ParsedBlock] = []
    stack: list[tuple[int, str]] = []
    pending_heading_line: str | None = None
    paragraph: list[str] = []

    def flush() -> None:
        nonlocal pending_heading_line
        if not paragraph:
            return
        body = "\n".join(paragraph).strip("\n")
        paragraph.clear()
        if not body.strip():
            pending_heading_line = None
            return
        if pending_heading_line is not None:
            body = pending_heading_line + "\n\n" + body
            pending_heading_line = None
        blocks.append(
            ParsedBlock(
                text=body,
                heading_path=tuple(title for _, title in stack),
                order=len(blocks),
            )
        )

    for line in text.split("\n"):
        match = _ATX.match(line)
        if match:
            flush()
            level = len(match.group(1))
            title = _clean_heading(match.group(2))
            while stack and stack[-1][0] >= level:
                stack.pop()
            stack.append((level, title))
            pending_heading_line = line.rstrip()
            continue
        if line.strip() == "":
            flush()
            continue
        paragraph.append(line)

    flush()
    if not blocks and pending_heading_line:
        blocks.append(
            ParsedBlock(
                text=pending_heading_line,
                heading_path=tuple(title for _, title in stack),
                order=0,
            )
        )
    if not blocks:
        raise no_content("markdown 中没有正文段落")
    return ParsedDocument(blocks=blocks, source_format="md", parser="markdown-atx-v1")
