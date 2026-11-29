"""清洗测试：只做格式归一化，必须保留医学语义。"""

from __future__ import annotations

import pytest

from app.cleaners.cleaner import clean_document
from app.models.document import ParsedBlock, ParsedDocument
from app.utils.errors import RagError


def _parsed(blocks: list[ParsedBlock]) -> ParsedDocument:
    return ParsedDocument(blocks=blocks, source_format="txt", parser="utf8-text-v1")


def test_unicode_and_whitespace_normalization() -> None:
    parsed = _parsed(
        [
            ParsedBlock(
                text="维生素\u200bC\u00a0\u00a0每日   3\t\t次\u3000\u3000口服。   ",
                order=0,
            )
        ]
    )
    cleaned = clean_document(parsed)
    assert cleaned.blocks[0].text == "维生素C 每日 3 次 口服。"
    assert cleaned.removed_lines == 0
    assert cleaned.raw_hash != cleaned.clean_hash


def test_medical_terms_units_negation_and_ranges_preserved() -> None:
    raw = (
        "成人每次 500 mg，每日 3 次；儿童禁用，未满 18 岁不得使用。"
        "血压范围 90–120 mmHg，不可超过 140/90 mmHg。"
        "禁忌：对本品过敏者禁用；孕妇及哺乳期妇女慎用。"
    )
    cleaned = clean_document(_parsed([ParsedBlock(text=raw, order=0)]))
    text = cleaned.blocks[0].text
    for token in (
        "500 mg",
        "每日 3 次",
        "禁用",
        "未满 18 岁",
        "不得使用",
        "90–120 mmHg",
        "140/90 mmHg",
        "不可超过",
        "孕妇及哺乳期妇女慎用",
    ):
        assert token in text


def test_repeated_pdf_header_footer_removed_but_body_kept() -> None:
    blocks: list[ParsedBlock] = []
    order = 0
    for page in range(1, 5):
        blocks.append(
            ParsedBlock(
                text=f"某市人民医院健康科普\n第{page}页正文：血压测量要点。",
                page_no=page,
                order=order,
            )
        )
        order += 1
        blocks.append(
            ParsedBlock(
                text=f"继续第{page}页内容：低盐饮食。\n{page} / 4",
                page_no=page,
                order=order,
            )
        )
        order += 1
    cleaned = clean_document(_parsed(blocks))
    joined = "\n".join(block.text for block in cleaned.blocks)
    assert "某市人民医院健康科普" not in joined
    assert "1 / 4" not in joined
    # 正文中的短句「低盐饮食」不是页眉页脚，必须保留
    assert joined.count("低盐饮食") == 4
    assert cleaned.removed_lines == 8


def test_blank_blocks_are_dropped_and_empty_document_rejected() -> None:
    cleaned = clean_document(_parsed([ParsedBlock(text="第一段。\n\n   \n", order=0)]))
    assert len(cleaned.blocks) == 1
    assert cleaned.blocks[0].text == "第一段。"

    with pytest.raises(RagError) as exc_info:
        clean_document(_parsed([ParsedBlock(text=" \n\t\n", order=0)]))
    assert exc_info.value.code == "NO_CONTENT"
