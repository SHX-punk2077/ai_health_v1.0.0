"""规则分块：按标题/段落/句子边界切分，不依赖 Embedding。

参数说明：
- 长度单位是「字符（Unicode code point）」而不是 token；
- 先按 (heading_path, page_no) 分组，再在组内按句读边界切分；
- 超长句按次级标点再切，最后才硬切，并避免切在 ASCII 字母/数字 token 中间；
- 每个切片的 content 都是清洗后文本的连续子串，保证可追溯。
"""

from __future__ import annotations

import re

from app.models.document import Chunk, CleanedDocument, ParsedBlock
from app.utils.errors import internal_error
from app.utils.hashing import sha256_hex

_SENTENCE_END = "。！？!?；;"
_SECONDARY = "，,、：:）)】]…—"
_BOUNDARY_CHARS = _SENTENCE_END + _SECONDARY + "\n \t"
_ALNUM = re.compile(r"[0-9A-Za-z]")


def _safe_cut(text: str, start: int, max_chars: int) -> int:
    """返回不超过 start+max_chars 的切点，优先句末，其次次级标点，最后避开 token 内部。"""
    limit = min(len(text), start + max_chars)
    window = text[start:limit]
    min_pos = max(1, int(len(window) * 0.5))
    for chars in (_SENTENCE_END, _SECONDARY):
        for pos in range(len(window) - 1, min_pos - 1, -1):
            if window[pos] in chars:
                return start + pos + 1
    # 硬切：尽量不切在数字/字母与单位之间
    end = limit
    while end > start + 1 and _ALNUM.match(text[end - 1]) and _ALNUM.match(text[end]):
        end -= 1
    return end


def _adjust_overlap_start(text: str, pos: int) -> int:
    """重叠起点落在 ASCII token 中间时向后移到 token 边界。"""
    limit = min(len(text) - 1, pos + 24)
    while pos < limit and _ALNUM.match(text[pos - 1]) and _ALNUM.match(text[pos]):
        pos += 1
    return pos


def _normalize_ws(text: str) -> str:
    return text.replace("\r\n", "\n").replace("\r", "\n")


def _group_blocks(blocks: list[ParsedBlock]) -> list[list[ParsedBlock]]:
    groups: list[list[ParsedBlock]] = []
    for block in blocks:
        if (
            groups
            and groups[-1][-1].heading_path == block.heading_path
            and groups[-1][-1].page_no == block.page_no
        ):
            groups[-1].append(block)
        else:
            groups.append([block])
    return groups


def chunk_document(
    cleaned: CleanedDocument,
    *,
    max_chars: int,
    overlap_chars: int,
    source_format: str,
    parser: str,
) -> list[Chunk]:
    if max_chars <= 0:
        raise internal_error("max_chars must be positive")
    overlap_chars = max(0, min(overlap_chars, max_chars // 2))

    chunks: list[Chunk] = []
    for group in _group_blocks(cleaned.blocks):
        section = "\n\n".join(b.text for b in group)
        section = _normalize_ws(section)
        heading_path = group[0].heading_path
        page_no = group[0].page_no
        heading = " > ".join(heading_path) if heading_path else None
        position = 0
        while position < len(section):
            cut = min(len(section), position + max_chars)
            if cut < len(section):
                cut = _safe_cut(section, position, max_chars)
            content = section[position:cut].strip()
            # 不做“与上一片相同就丢弃”的去重：重复段落（如重复的表格行/警示语）
            # 是正文的一部分，丢弃会造成内容缺失；空切片过滤已由 content 判断覆盖。
            if content:
                chunks.append(
                    Chunk(
                        chunk_index=len(chunks),
                        content=content,
                        content_hash=sha256_hex(content),
                        # 明确是字符估算，不是 tokenizer 结果
                        token_count=len(content),
                        heading_path=heading,
                        page_no=page_no,
                        metadata={
                            "format": source_format,
                            "parser": parser,
                            "chunker": "rule-v1",
                            "tokenCountMethod": "chars",
                            "maxChars": max_chars,
                            "overlapChars": overlap_chars,
                        },
                    )
                )
            # 已到文本末尾：最后一片不再套用重叠，否则会把末尾 overlap 长度的尾巴
            # 反复当成新起点，产生一串越切越短的碎片。
            if cut >= len(section):
                break
            next_position = cut - overlap_chars
            if next_position <= position:
                next_position = position + 1
            next_position = _adjust_overlap_start(section, next_position)
            if next_position <= position:
                next_position = position + 1
            position = next_position
    return chunks
