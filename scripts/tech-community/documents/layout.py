"""用原有手册的实测记录生成 Markdown，所有图片与资料直接引用项目文件。"""

import json
import os
import re
import unicodedata
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
DOCS = "docs/tech-community/"
OUT = ROOT / DOCS / "manuals"
PROOF = DOCS + "evidence/"
SRC = "scripts/tech-community/"
TITLES = (
    "产品与验收",
    "架构与搜索问答",
    "部署与实测",
    "后端面试复盘",
    "多轮问答实测",
    "大规模搜索实测",
)
BOOKS = [Path(f"{n:02d}-{title}.md") for n, title in enumerate(TITLES, 1)]
FIRST = [
    "浏览首页与检索",
    "从发布到检索",
    "运行环境与现有演示库",
    "从一次双帖检索说起",
    "首问与回答",
    "实测结论",
]
SHORT = {
    3: [
        ("部署", ["环境", "空库启动", "服务边界", "迁移与回退", "复跑百题"]),
        (
            "浏览器实测",
            ["固定回归", "不同问法", "新帖", "第四套", "第五套", "独立新题"],
        ),
        ("分析", ["阶段耗时", "重排超时", "初评", "候选与成本", "失败分析"]),
        ("复测", ["新帖", "第五套差距", "连续操作", "验收边界"]),
    ],
}
VERSIONS = ["version"] * 4 + ["chat-version", "scale-version"]
PAIRS = {
    "showcase14/home-390": ("手机首页", "保存草稿后的预览"),
    "touch/320-before": ("调整前的注册页", "缩短间距后的注册页"),
}


def data(path):
    return json.loads((ROOT / path).read_text(encoding="utf-8-sig"))


def proof(path):
    return data(PROOF + path)


def release_id(filename):
    index = int(Path(filename).name[:2]) - 1
    return proof(VERSIONS[index] + ".json")


def local_path(path):
    src = ROOT / path
    if not src.is_file():
        raise FileNotFoundError(src)
    return Path(os.path.relpath(src, OUT)).as_posix()


def link(name, path):
    return f"[{name}]({local_path(path)})"


EXACT_CODE = [
    "find . -name '*.log'",
    "fd --no-ignore -e log",
    "fd -e log",
    "go run -race",
    "git merge",
    "go语言有什么特点",
    "node_modules/app.log",
    "node_modules/",
    "node_modules",
    ".gitignore",
    "/api/v1/search/suggest",
    "/api/v1/search/answer",
    "/api/v1/search",
    "select",
    "channel",
    "time.After",
    "main.go",
    "SHA-256",
    "load balancing",
    "golang features",
    "thread safety",
    "database index",
]
CODE = re.compile(
    r"(?<![A-Za-z0-9_./])(?:"
    + "|".join(re.escape(s) for s in EXACT_CODE)
    + r"|[A-Za-z][A-Za-z0-9]+(?:_[A-Za-z0-9]+)+)(?![A-Za-z0-9_./])"
)
HREF = re.compile(r"https?://(?:127\.0\.0\.1|localhost):[0-9]+")


def words(value):
    value = str(value).strip()
    value = CODE.sub(lambda m: "`" + m[0] + "`", value)
    value = HREF.sub(lambda m: f"[{m[0]}]({m[0]})", value)
    return value


def anchor(title):
    return "".join(
        ch
        for ch in title.lower().replace(" ", "-")
        if ch in "_-" or unicodedata.category(ch)[0] in "LMN"
    )


def navigation(n, headings):
    if n not in SHORT:
        return []
    offset, result = 0, []
    for name, labels in SHORT[n]:
        refs = []
        for label in labels:
            refs.append(f"[{label}](#{anchor(headings[offset])})")
            offset += 1
        result.append(f"- **{name}**　" + " · ".join(refs))
    if offset != len(headings):
        raise ValueError("手册导航与章节数不一致")
    return ["\n".join(result)]


def intro(n, name, heads, base, sha):
    section = "[小年书手册](../README.md#系列手册)"
    version = VERSIONS[n - 1]
    parts = [
        "# " + name,
        (
            f"{section} · 第 {n:02d} 册 · Folio `{base}` · "
            f"[应用指纹 `{sha}`](../evidence/{version}.json)"
        ),
    ]
    if n < 5:
        parts.append(
            "> 本册记录原文选句版本。新版解答与多轮追问见"
            "[第五册](05-多轮问答实测.md)，大规模检索结果见"
            "[第六册](06-大规模搜索实测.md)。"
        )
    elif n == 5:
        parts.append(
            "> 本册使用演示站样例。导入 208 万余篇帖子后的对照测试见"
            "[第六册](06-大规模搜索实测.md#再问一次go语言有什么特点)。"
        )
    parts.extend(navigation(n, heads))
    return parts


def footer(n):
    links = ["[手册目录](../README.md#系列手册)"]
    if n > 1:
        f = BOOKS[n - 2]
        links.insert(0, f"[上一册 · {f.stem[3:]}]({f.stem}.md)")
    if n < len(BOOKS):
        f = BOOKS[n]
        links.append(f"[下一册 · {f.stem[3:]}]({f.stem}.md)")
    return ["---", " · ".join(links)]


def code_block(text, number):
    if number in (3, 6):
        tag = "powershell"
    elif text.startswith(("POST ", "GET ")):
        tag = "http"
    elif text.startswith("{"):
        tag = "json"
    else:
        tag = "text"
    return f"```{tag}\n{text}\n```"


class Book:
    """兼容已有五册的章节、表格与插图参数，纸张相关参数不写入正文。"""

    def __init__(self, number, title, subject):
        if not 1 <= number <= len(BOOKS) or title != TITLES[number - 1]:
            raise ValueError(f"手册编号和标题不匹配 {title}")
        self.number = number
        self.title = title
        self.filename = BOOKS[number - 1].name
        self.heads = []
        self.sections = []
        self.figures = 0

    def page(self, title=None, intro=None):
        heading = title if self.heads else FIRST[self.number - 1]
        if not heading:
            raise ValueError("缺少章节标题")
        self.heads.append(heading)
        self.sections.append("## " + heading)
        if intro:
            self.text(intro)

    def h(self, title):
        self.sections.append("### " + title)

    def text(self, text, lead="", before=0, after=7, size=11.5):
        prefix = f"**{lead.strip()}**　" if lead else ""
        self.sections.append(prefix + words(text))

    def note(self, text):
        self.sections.append("> " + words(text))

    def code(self, text, size=10.5):
        self.sections.append(code_block(text.strip("\n"), self.number))

    def links(self, *targets, label="核查资料"):
        links = " · ".join(link(*t) for t in targets)
        self.sections.append(f"**{label}**　{links}")

    def table(self, headers, rows, ratios, center=(), size=10.5, pad=76):
        def line(cells):
            if len(cells) != len(headers):
                raise ValueError(f"列数不符 {cells}")
            values = []
            for cell in cells:
                text = link(*cell) if isinstance(cell, tuple) else words(cell)
                values.append(text.replace("|", r"\|").replace("\n", "<br>"))
            return "| " + " | ".join(values) + " |"

        divider = [
            ":---:" if i in center else "---" for i in range(len(headers))
        ]
        self.sections.append(
            "\n".join(line(r) for r in [headers, divider, *rows])
        )

    def picture(self, source, caption, width=6.68, folder="showcase14"):
        self.figures += 1
        files = [source] if isinstance(source, str) else list(source)
        paths = [local_path(f"{PROOF}{folder}/{name}.png") for name in files]
        if len(paths) == 1:
            image = f"![{caption}]({paths[0]})"
        else:
            labels = PAIRS[f"{folder}/{files[0]}"]
            images = [
                f"![{label}]({path})"
                for label, path in zip(labels, paths, strict=True)
            ]
            image = (
                "| " + " | ".join(labels) + " |\n"
                "| :---: | :---: |\n"
                "| " + " | ".join(images) + " |"
            )
        self.sections.extend([image, f"*图 {self.figures}　{words(caption)}*"])

    def save(self):
        version = release_id(self.filename)
        head = intro(
            self.number,
            self.title,
            self.heads,
            version["reference"][:7],
            version["sha256"][:12],
        )
        sections = [*head, *self.sections, *footer(self.number)]
        content = "\n\n".join(sections) + "\n"
        OUT.mkdir(parents=True, exist_ok=True)
        target = OUT / self.filename
        if (
            not target.exists()
            or target.read_text(encoding="utf-8") != content
        ):
            target.write_text(content, encoding="utf-8", newline="\n")
        print(self.filename, "章节", len(self.heads), "图号", self.figures)
