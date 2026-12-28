"""由四轮中位数绘制 40 并发的同口径对比图。"""

import argparse

from local import PROOF, load

PATH = PROOF.parent.parent / "search-comparison.svg"
COLORS = ("#71869D", "#28736B")


def label(x, y, text, size=16, color="#20354A", bold=500):
    return (
        f'<text x="{x}" y="{y}" fill="{color}" font-size="{size}" '
        f'font-weight="{bold}">{text}</text>'
    )


def render(pairs, mixed):
    hot = pairs["hot-40"]
    rows = [(pct, mixed[str(pct)]["a"], mixed[str(pct)]["b"]) for pct in (50, 80)]
    rows.append((100, hot["before"], hot["after"]))
    parts = [
        (
            '<svg xmlns="http://www.w3.org/2000/svg" width="1060" height="460" '
            'viewBox="0 0 1060 460" role="img" aria-labelledby="title description">'
        ),
        '<title id="title">40 并发下，重复词占比与搜索表现</title>',
        (
            '<desc id="description">左侧每秒请求数越高越好，右侧延迟越低越好。'
            "两版分别取四轮的中位数。具体数据和测试条件见正文。</desc>"
        ),
        '<rect width="1060" height="460" rx="18" fill="#F3F6F8"/>',
        '<g font-family="Segoe UI, Microsoft YaHei, PingFang SC, sans-serif">',
        label(32, 45, "40 并发下，热词占比如何影响搜索表现", 24, bold=700),
        '<rect x="31" y="115" width="998" height="277" fill="#FFF" rx="12"/>',
        label(52, 96, "热词占比", 17, bold=600),
        label(195, 96, "吞吐量  ·  请求 / 秒    ↑", 17, bold=600),
        label(632, 96, "P95  ·  毫秒    ↓", 17, bold=600),
    ]
    for j, title in enumerate(["旧版", "新版"]):
        x = 814 + j * 111
        parts.extend(
            [
                f'<rect x="{x}" y="30" width="21" height="13" rx="3" fill="{COLORS[j]}"/>',
                label(x + 30, 43, title),
            ]
        )
    for i, (pct, old, new) in enumerate(rows):
        y = 137 + i * 91
        parts.append(label(55, y + 33, f"{pct}%", 22, bold=700))
        if i:
            parts.append(f'<path d="M50 {y - 20}H1010" stroke="#DFE7EC"/>')
        for key, x in (("qps", 195), ("p95_ms", 632)):
            high = max(r[k][key] for r in rows for k in (1, 2))
            for j, data in enumerate((old, new)):
                value = data[key]
                width = round(value / high * 290, 1)
                top = y + j * 28
                parts.extend(
                    [
                        (
                            f'<rect class="bar" x="{x}" y="{top}" width="{width}" '
                            f'height="19" rx="4" fill="{COLORS[j]}"/>'
                        ),
                        label(x + width + 10, top + 16, f"{value:,.1f}", 16, bold=600),
                    ]
                )
    parts.append(
        label(
            32,
            432,
            "每档每版 4 轮，每轮 3,200 次请求。各列从零起算。混合组不预热，纯热词组先串行预热一遍。",
            15,
            "#455E73",
        )
    )
    return "\n".join([*parts, "</g>", "</svg>", ""])


def verify(record=False):
    data = render(
        load(PROOF / "throughput.json")["pairs"], load(PROOF / "blend.json")["summary"]
    )
    if record:
        with PATH.open("x", encoding="utf-8", newline="\n") as target:
            target.write(data)
    if PATH.read_text(encoding="utf-8") != data:
        raise ValueError("图形和性能数据不一致")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--record", action="store_true")
    verify(parser.parse_args().record)
