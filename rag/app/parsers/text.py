"""TXT 解析：UTF-8（允许 BOM），按空行切段落。"""

from __future__ import annotations

from app.models.document import ParsedBlock, ParsedDocument
from app.utils.errors import empty_file, invalid_text_encoding, no_content


def decode_utf8(data: bytes) -> str:
    if not data:
        raise empty_file()
    try:
        text = data.decode("utf-8-sig")
    except UnicodeDecodeError as exc:
        raise invalid_text_encoding(f"utf8 decode failed at byte {exc.start}") from exc
    if "\x00" in text:
        raise invalid_text_encoding("NUL byte in decoded text")
    return text.replace("\r\n", "\n").replace("\r", "\n")


def split_paragraphs(text: str) -> list[str]:
    blocks: list[str] = []
    current: list[str] = []
    for line in text.split("\n"):
        if line.strip() == "":
            if current:
                blocks.append("\n".join(current).strip("\n"))
                current = []
            continue
        current.append(line)
    if current:
        blocks.append("\n".join(current).strip("\n"))
    return [b for b in blocks if b.strip()]


def parse_text(data: bytes) -> ParsedDocument:
    text = decode_utf8(data)
    paragraphs = split_paragraphs(text)
    if not paragraphs:
        raise no_content("no paragraph after splitting")
    blocks = [ParsedBlock(text=p, order=i) for i, p in enumerate(paragraphs)]
    return ParsedDocument(blocks=blocks, source_format="txt", parser="utf8-text-v1")
