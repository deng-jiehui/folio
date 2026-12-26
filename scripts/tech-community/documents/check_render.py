"""仅用于复查存档的旧版分页结果，不参与 Markdown 手册生成。"""

import argparse
import re
from collections import Counter
from pathlib import Path
from urllib.parse import unquote

from docx.oxml.ns import qn
from layout import ROOT, release_id
from pypdf import PdfReader
from verify import require

from docx import Document

OUT = ROOT / "delivery/手册原件"


def compact(text):
    return "".join(text.split())


def drawn_images(page):
    objects = page["/Resources"].get("/XObject", {})
    used = 0
    for operands, op in page.get_contents().operations:
        if op == b"Do":
            target = objects[operands[0]]
            used += target.get("/Subtype") == "/Image"
    return used


def check(path):
    document = Document(OUT / path.with_suffix(".docx").name)
    titles = [
        p.text for p in document.paragraphs
        if p.style.name in ("Title", "Heading 1")
    ]
    links = Counter(
        document.part.rels[link.get(qn("r:id"))].target_ref
        for link in document._element.xpath("//w:hyperlink")
    )
    release = release_id(path.name)["sha256"][:12]
    pdf = PdfReader(path)
    count = len(pdf.pages)
    require(count == len(titles), f"{path.name} 内容跨页，实际 {count} 页")
    actual = Counter()
    images = 0
    for index, page in enumerate(pdf.pages, 1):
        label = f"{path.name} 第 {index} 页"
        text = compact(page.extract_text())
        require(f"第{index}页共{count}页" in text, label + " 页码不符")
        require(release in text, label + " 版本不符")
        require(compact(titles[index - 1]) in text, label + " 标题不符")
        require(not re.search(r"[�□]", text), label + " 存在缺字")
        images += drawn_images(page)
        for ref in page.get("/Annots", []):
            annotation = ref.get_object()
            action = annotation.get("/A")
            if action and action.get("/S") == "/URI":
                actual[unquote(action["/URI"])] += 1
    require(images == len(document.inline_shapes), "实际绘制的插图数不符")
    require(actual == links, f"链接缺失 {links-actual}，多余 {actual-links}")
    total_links = sum(links.values())
    print(f"{path.name} 核对 {count} 页，{images} 图，{total_links} 链接")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", nargs="+", type=Path)
    args = parser.parse_args()
    for folder in args.folder:
        files = sorted(folder.glob("0[1-5]-*.pdf"))
        require(files, f"{folder} 内未找到手册 PDF")
        for file in files:
            check(file)


if __name__ == "__main__":
    main()
