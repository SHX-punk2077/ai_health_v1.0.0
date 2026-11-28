"""文本清洗规则。

原则：只做格式层归一化，不改写医学语义。
- 保留全部标点、否定词（无/不/未/禁/勿）、数值、单位与警示语；
- 不做 NFC/NFKC 之外的字符替换，不使用 LLM；
- 重复页眉/页脚只在 PDF 分页边界上、且跨多页重复时才删除。
"""

from __future__ import annotations

import re
import unicodedata
from collections import Counter

from app.models.document import CleanedDocument, ParsedBlock, ParsedDocument
from app.utils.errors import no_content
from app.utils.hashing import sha256_hex

_ZERO_WIDTH = dict.fromkeys(map(ord, "\u200b\u200c\u200d\u2060\ufeff"), None)
_SPACES = re.compile(r"[ \t\u00a0\u3000]{2,}")
_TRAILING = re.compile(r"[ \t\u00a0\u3000]+$")
_PAGE_NUMBER = re.compile(
    r"^(?:第\s*\d+\s*页(?:\s*/?\s*共\s*\d+\s*页)?|\d+\s*/\s*\d+|[-—–]?\s*\d+\s*[-—–]?)$"
)
_MAX_HEADER_LINE_LEN = 80


def _normalize_line(line: str) -> str:
    line = unicodedata.normalize("NFC", line)
    line = line.translate(_ZERO_WIDTH)
    line = line.replace("\u00a0", " ").replace("\u3000", " ")
    line = _TRAILING.sub("", line)
    line = _SPACES.sub(" ", line)
    return line


def _normalize_block_text(text: str) -> str:
    lines = [_normalize_line(line) for line in text.split("\n")]
    kept = [line for line in lines if line.strip()]
    return "\n".join(kept)


def _page_blocks(blocks: list[ParsedBlock]) -> dict[int, list[int]]:
    pages: dict[int, list[int]] = {}
    for idx, block in enumerate(blocks):
        if block.page_no is not None:
            pages.setdefault(block.page_no, []).append(idx)
    return pages


def _boundary_candidates(blocks: list[ParsedBlock], page_indices: list[int]) -> list[str]:
    lines: list[str] = []
    first = blocks[page_indices[0]].text.split("\n")
    last = blocks[page_indices[-1]].text.split("\n")
    lines.extend(first[:2])
    if len(last) > 1:
        lines.extend(last[-2:])
    else:
        lines.extend(last[-1:])
    return [_normalize_line(line) for line in lines]


def _looks_like_page_number(line: str) -> bool:
    """页码行：'1 / 4'、'第 1 页'、'- 3 -'、短纯数字；4 位以上纯数字可能是年份，不删。"""
    if not _PAGE_NUMBER.match(line):
        return False
    if "/" in line or "页" in line:
        return True
    digits = re.sub(r"\D", "", line)
    return len(digits) <= 3


def _detect_repeated_headers(blocks: list[ParsedBlock]) -> set[str]:
    """只在 PDF 分页边界检测；至少 3 页才启用。

    两类行会被删除：
    1. 跨页重复的短行（>=30% 页，至少 3 页）；
    2. 页码行本身（每页数字不同，不能靠“重复”判断）。
    正文中重复出现的短句不满足“边界 + 长度”条件时不会被删除。
    """
    pages = _page_blocks(blocks)
    if len(pages) < 3:
        return set()
    counter: Counter[str] = Counter()
    page_number_lines: set[str] = set()
    for page_indices in pages.values():
        for line in set(_boundary_candidates(blocks, page_indices)):
            if line and len(line) <= _MAX_HEADER_LINE_LEN:
                counter[line] += 1
                if _looks_like_page_number(line):
                    page_number_lines.add(line)
    threshold = max(3, int(len(pages) * 0.3 + 0.999))
    repeated = {line for line, count in counter.items() if count >= threshold}

    # 正文里也可能重复出现同样的短句（如「注意事项」），所以只保留看起来像页眉/页脚的行：
    # 纯页码、含页码/机构名/文档名特征，或长度明显偏短的重复行。
    result: set[str] = set(page_number_lines)
    for line in repeated:
        if _PAGE_NUMBER.match(line):
            result.add(line)
        elif len(line) <= _MAX_HEADER_LINE_LEN and (
            re.search(r"\d+\s*/\s*\d+|第\s*\d+\s*页", line) or len(line) <= 40
        ):
            result.add(line)
    return result


def _strip_page_boundaries(
    blocks: list[ParsedBlock], page_indices: list[int], repeated: set[str]
) -> int:
    removed = 0
    if not page_indices or not repeated:
        return removed

    first_idx = page_indices[0]
    first_lines = blocks[first_idx].text.split("\n")
    kept_first: list[str] = []
    for pos, line in enumerate(first_lines):
        if pos < 2 and _normalize_line(line) in repeated:
            removed += 1
            continue
        kept_first.append(line)
    blocks[first_idx] = ParsedBlock(
        text="\n".join(kept_first),
        heading_path=blocks[first_idx].heading_path,
        page_no=blocks[first_idx].page_no,
        order=blocks[first_idx].order,
    )

    last_idx = page_indices[-1]
    if last_idx != first_idx:
        last_lines = blocks[last_idx].text.split("\n")
        kept_last: list[str] = []
        total = len(last_lines)
        for pos, line in enumerate(last_lines):
            if pos >= total - 2 and _normalize_line(line) in repeated:
                removed += 1
                continue
            kept_last.append(line)
        blocks[last_idx] = ParsedBlock(
            text="\n".join(kept_last),
            heading_path=blocks[last_idx].heading_path,
            page_no=blocks[last_idx].page_no,
            order=blocks[last_idx].order,
        )
    return removed


def clean_document(parsed: ParsedDocument) -> CleanedDocument:
    raw_hash = sha256_hex(parsed.raw_text())

    blocks = list(parsed.blocks)
    repeated = _detect_repeated_headers(blocks)
    removed = 0
    if repeated:
        for page_indices in _page_blocks(blocks).values():
            removed += _strip_page_boundaries(blocks, page_indices, repeated)

    cleaned: list[ParsedBlock] = []
    for block in blocks:
        text = _normalize_block_text(block.text)
        if not text.strip():
            continue
        cleaned.append(
            ParsedBlock(
                text=text,
                heading_path=block.heading_path,
                page_no=block.page_no,
                order=block.order,
            )
        )

    if not cleaned:
        raise no_content("cleaning removed all content")

    clean_text = "\n\n".join(b.text for b in cleaned)
    return CleanedDocument(
        blocks=cleaned,
        raw_hash=raw_hash,
        clean_hash=sha256_hex(clean_text),
        removed_lines=removed,
    )
