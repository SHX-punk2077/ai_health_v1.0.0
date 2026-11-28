"""pytest 共享夹具：最小可用 PDF 生成器与示例文档。

注意：这里生成的 PDF 只用标准 Helvetica 字体与 ASCII 文本，避免引入额外依赖；
中文 PDF 的字体嵌入不在本阶段测试范围内。
"""

from __future__ import annotations

from typing import Iterable


def _escape_pdf_text(text: str) -> str:
    return text.replace("\\", "\\\\").replace("(", "\\(").replace(")", "\\)")


def build_pdf(pages: Iterable[str]) -> bytes:
    """构造最小 PDF（每页一个文本块），用于解析与页码测试。"""
    page_texts = list(pages)
    if not page_texts:
        page_texts = [""]

    # 对象编号：1=Catalog，2=Pages，3=Font，之后每页占 2 个对象（Page + Contents）
    kids: list[int] = []
    body: dict[int, bytes] = {}
    next_num = 4
    for text in page_texts:
        page_num = next_num
        content_num = next_num + 1
        next_num += 2
        kids.append(page_num)

        ops = ["BT", "/F1 12 Tf", "72 760 Td", "14 TL"]
        for line in text.split("\n"):
            ops.append(f"({_escape_pdf_text(line)}) Tj")
            ops.append("T*")
        ops.append("ET")
        stream = "\n".join(ops).encode("latin-1")

        body[page_num] = (
            f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] "
            f"/Resources << /Font << /F1 3 0 R >> >> /Contents {content_num} 0 R >>"
        ).encode("ascii")
        body[content_num] = (
            b"<< /Length "
            + str(len(stream)).encode("ascii")
            + b" >>\nstream\n"
            + stream
            + b"\nendstream"
        )

    objects: list[tuple[int, bytes]] = [
        (1, b"<< /Type /Catalog /Pages 2 0 R >>"),
        (
            2,
            (
                "<< /Type /Pages /Kids ["
                + " ".join(f"{kid} 0 R" for kid in kids)
                + f"] /Count {len(kids)} >>"
            ).encode("ascii"),
        ),
        (3, b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"),
    ]
    for num in sorted(body):
        objects.append((num, body[num]))

    out = bytearray(b"%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
    offsets: dict[int, int] = {}
    for num, content in objects:
        offsets[num] = len(out)
        out += f"{num} 0 obj\n".encode("ascii") + content + b"\nendobj\n"

    total = max(offsets) + 1
    xref_pos = len(out)
    out += f"xref\n0 {total}\n".encode("ascii")
    out += b"0000000000 65535 f \n"
    for num in range(1, total):
        out += f"{offsets[num]:010d} 00000 n \n".encode("ascii")
    out += (f"trailer\n<< /Size {total} /Root 1 0 R >>\nstartxref\n{xref_pos}\n%%EOF\n").encode(
        "ascii"
    )
    return bytes(out)
