"""核验六册 Markdown 的标题、应用版本、章节引用和本地资料。"""

import re
from pathlib import Path
from urllib.parse import unquote

from layout import BOOKS, OUT, ROOT, anchor, release_id

FENCES = re.compile(r"^```", re.MULTILINE)
# 图片说明中可能包含原始引用号，例如 [1]。
LINKS = re.compile(r"(!?)\[((?:[^\[\]\n]|\[[^\[\]\n]*\])*)\]\(([^()\s]+)\)")
HEADINGS = re.compile(r"^#{1,6} (.+)$", re.MULTILINE)


def require(value, message):
    if not value:
        raise ValueError(message)


def check_file(path):
    source = path.read_text(encoding="utf-8")
    require(
        source.startswith(f"# {path.stem[3:]}\n"),
        f"{path.name} 文档标题与文件名不一致",
    )
    require(not re.search(r"[�□]", source), f"{path.name} 有异常字符")
    fingerprint = release_id(path.name)["sha256"][:12]
    require(fingerprint in source, f"{path.name} 应用指纹不符")
    require(
        len(FENCES.findall(source)) % 2 == 0, f"{path.name} 代码块没有闭合"
    )
    prose = re.sub(r"(?ms)^```[^\n]*\n.*?^```[ \t]*$", "", source)
    links = images = 0
    for image, label, url in LINKS.findall(prose):
        require(label.strip(), f"{path.name} 链接缺少说明")
        links += not image
        images += bool(image)
        if url.startswith(("https://", "http://")):
            require(not image, "插图需要随手册离线提供")
            continue
        relative, _, section = unquote(url).partition("#")
        target = (path.parent / relative).resolve() if relative else path
        require(
            not Path(relative).is_absolute()
            and target.is_relative_to(ROOT)
            and target.is_file()
            and target.suffix.lower() != ".docx",
            f"{path.name} 找不到本地资料 {url}",
        )
        if section and target.suffix == ".md":
            text = target.read_text(encoding="utf-8")
            anchors = {anchor(h) for h in HEADINGS.findall(text)}
            require(section in anchors, f"{path.name} 章节不存在 {url}")
    require(links, f"{path.name} 缺少资料链接")
    print(path.name, "插图", images, "链接", links)


def main():
    for name in BOOKS:
        check_file(OUT / name)


if __name__ == "__main__":
    main()
