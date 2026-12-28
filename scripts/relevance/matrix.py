"""从逐题结果绘制 30 道中文题的检索和回答对照图。"""

import argparse
from pathlib import Path

from casebook import SUBJECT
from compare import OUT, load
from scores import require

PATH = OUT.parent.parent / "relevance-matrix.svg"
KEYS = [f"{kind}{i}" for kind in "PGVLSD" for i in range(1, 6)]
NAMES = [
    ("优化前", "纯中文"),
    ("优化后", "纯中文"),
    ("优化前", "中英混写"),
    ("优化后", "中英混写"),
]
BLUE = ("#E9EEF2", "#9DB2C4", "#35587A")
GREEN = "#287263"


def collect(per_topic, marks):
    require(set(per_topic) == set(KEYS), "图表需要完整的 30 题")
    output = []
    for key in KEYS:
        hit = per_topic[key]["zh"]["hit"]
        direct = per_topic[key]["zh"]["direct"]
        passed = marks[key + "-zh.1"]
        require(
            {hit, direct, passed} <= {0, 1} and direct <= hit,
            f"{key} 检索或回答状态无效",
        )
        output.append((key, hit + direct, passed))
    return output


def label(x, y, content, size=16, color="#243D54", weight=500, anchor="start"):
    return (
        f'<text x="{x}" y="{y}" fill="{color}" font-size="{size}" '
        f'font-weight="{weight}" text-anchor="{anchor}">{content}</text>'
    )


def left(i):
    return 249 + (i // 5) * 143 + (i % 5) * 25


def render(series):
    parts = [
        (
            '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 608" '
            'width="1200" height="608" role="img" aria-labelledby="title detail">'
        ),
        '<title id="title">中文与混写问题的引文证据和回答对照</title>',
        '<desc id="detail">每一列为同一个问题。蓝色表示引文覆盖一个要点，深蓝表示两个。绿色勾表示生成回答严格通过。两项分别计算。</desc>',
        '<rect width="1200" height="608" rx="22" fill="#F2F6F9"/>',
        '<g font-family="Segoe UI, Microsoft YaHei, PingFang SC, sans-serif">',
        label(32, 47, "30 组问题的引文和回答", 26, weight=700),
        label(
            33,
            79,
            "每列对应一个问题，按原题编号 1 至 5 排列。引文看要点，回答单独判读。",
            16,
            "#49647A",
        ),
    ]
    for i, (color, word) in enumerate(
        zip((*BLUE, GREEN), ["无支持", "一个要点", "两个要点", "回答通过"], strict=True)
    ):
        x = 722 + 114 * i
        parts.extend(
            [
                f'<rect x="{x}" y="32" width="17" height="17" rx="4" fill="{color}" stroke="#A0B3BE" stroke-width=".5"/>',
                label(x + 24, 47, word, 15),
            ]
        )
    for i, kind in enumerate("PGVLSD"):
        center = left(5 * i) + 60
        parts.append(label(center, 121, SUBJECT[kind], 18, weight=650, anchor="middle"))
    parts.extend(
        [
            label(44, 121, "运行配置", 16, weight=650),
            label(1136, 121, "有据 / 通过", 15, weight=650, anchor="middle"),
        ]
    )
    for j, (names, cells) in enumerate(zip(NAMES, series, strict=True)):
        y = 137 + j * 103
        require([c[0] for c in cells] == KEYS, "图表题目有遗漏或错位")
        parts.extend(
            [
                f'<rect x="22" y="{y}" width="1156" height="93" fill="#FFFFFF" rx="13"/>',
                label(44, y + 39, names[0], 18, weight=700),
                label(44, y + 64, names[1], 14, "#526B82"),
                label(172, y + 37, "引文", 15),
                label(172, y + 70, "回答", 15, GREEN),
            ]
        )
        for i, (key, grade, score) in enumerate(cells):
            x = left(i)
            fill = GREEN if score else BLUE[0]
            parts.extend(
                [
                    f'<g data-item="{key}" data-grade="{grade}" data-result="{score}">',
                    f'<rect x="{x}" y="{y + 19}" width="20" height="22" rx="4" fill="{BLUE[grade]}"/>',
                    f'<rect x="{x}" y="{y + 52}" width="20" height="22" rx="4" fill="{fill}"/>',
                ]
            )
            if score:
                parts.append(
                    f'<path d="M{x + 5} {y + 63}l3 3 7-7" stroke="white" stroke-width="2" fill="none"/>'
                )
            parts.append("</g>")
        for n, (value, color) in enumerate(
            [
                (sum(c[1] > 0 for c in cells), BLUE[2]),
                (sum(c[2] for c in cells), GREEN),
            ]
        ):
            parts.append(
                label(1136, y + 37 + 33 * n, f"{value}/30", 19, color, 700, "middle")
            )
    parts.append(
        label(
            33,
            582,
            "生成模型统一使用 gpt-6.1-terra，同一列对应同一意图。绿色勾要求满足两个要点且无实质性错误。",
            15,
            "#49647A",
        )
    )
    return "\n".join([*parts, "</g>", "</svg>", ""])


def chart(data):
    rows = []
    for lang in ("zh", "mix"):
        for arm in ("control", "after"):
            run = data["runs"][arm]
            require(run["runtime"]["model"] == "gpt-6.1-terra", "图例模型不符")
            items = run["evidence"]["cases"]
            cells = []
            for key in KEYS:
                item = items[key + "-" + lang + ".1"]
                require(
                    item["shown"] in (0, 1, 2) and item["strict"] in (0, 1),
                    "要点或评分无效",
                )
                cells.append((key, item["shown"], item["strict"]))
            rows.append(cells)
    return render(rows)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=PATH)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    result = chart(load(OUT.parent / "rag/scores.json"))
    if args.check:
        require(args.output.read_text(encoding="utf-8") == result, "逐题图与分数不符")
    else:
        with args.output.open("x", encoding="utf-8", newline="\n") as target:
            target.write(result)


if __name__ == "__main__":
    main()
