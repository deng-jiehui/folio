"""直接从原始配对分数生成资料与问题语言的差异图。"""

import argparse
import math
from pathlib import Path

from language_pairs import DIR, PAIRS, RATINGS, load, score
from matrix import label
from scores import require

DEST = DIR.parents[2] / "language-comparison.svg"
BLOCKS = (
    (
        "提问从中文改成英文",
        (
            ("无资料", "zh_none", "en_none"),
            ("同一份英文说明", "zh_en", "en_en"),
            ("同一份中文说明", "zh_zh", "en_zh"),
        ),
    ),
    (
        "参考说明从英文改成中文",
        (
            ("同一句中文问题", "zh_en", "zh_zh"),
            ("同一句英文问题", "en_en", "en_zh"),
        ),
    ),
    (
        "原本无资料，现在补充说明",
        (
            ("中文问，补英文说明", "zh_none", "zh_en"),
            ("中文问，补中文说明", "zh_none", "zh_zh"),
            ("英文问，补英文说明", "en_none", "en_en"),
            ("英文问，补中文说明", "en_none", "en_zh"),
        ),
    ),
    (
        "在中文简问上补充信息",
        (
            ("只加技术范围", "short", "domain"),
            ("只加手选社区摘录", "control", "selected"),
        ),
    ),
)


def point(first, second, delta):
    low, high = delta["interval"]
    n = delta["n"]
    require(
        n in (14, 30)
        and -1 <= low <= high <= 1
        and 0 <= first <= n
        and 0 <= second <= n
        and math.isclose(delta["delta"], (second - first) / n, abs_tol=1e-10),
        "配对方向、题数或区间不符",
    )
    return n, first, second, delta["delta"], low, high


def pixel(value):
    return round(712 + 222 * value, 2)


def points(measures):
    answers = measures["answers"]
    result = {}
    for a, b in PAIRS:
        result[a, b] = point(
            answers[a]["passed"], answers[b]["passed"], measures["changes"][f"{a}->{b}"]
        )
    real = measures["archive"]
    result["control", "selected"] = point(
        real["control"]["passed"], real["selected"]["passed"], real["change"]
    )
    return result


def signed(value):
    if abs(value) < 1e-9:
        return "0.0"
    return f"{100 * value:+.1f}".replace("-", "−")


def draw(values):
    cells = [
        '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 824" width="1200" height="824" role="img" aria-labelledby="title detail">',
        '<title id="title">同一模型，换问题语言或补充材料的影响</title>',
        '<desc id="detail">每行左边为两次对照的通过题数，中间的点为通过率的配对差，横线为百分之九十五的配对重抽样区间。数值以百分点计。</desc>',
        '<rect width="1200" height="824" rx="20" fill="#F0F5F8"/>',
        '<g font-family="Segoe UI, Microsoft YaHei, PingFang SC, sans-serif">',
        label(34, 48, "同一款 4B，换种语言和补充资料分别有什么影响？", 26, weight=700),
        label(
            35,
            78,
            "问题逐题配对，始终要求中文回答。点在中线右侧，表示改动后通过的题目更多。横线显示 95% 区间。",
            16,
            "#486278",
        ),
        label(42, 119, "对照条件", 16, weight=650),
        label(298, 119, "题数", 16, weight=650, anchor="middle"),
        label(395, 119, "通过题数", 16, weight=650, anchor="middle"),
        label(1063, 119, "变化与区间（百分点）", 16, weight=650, anchor="middle"),
    ]
    for x in (-1, -0.5, 0, 0.5, 1):
        text = f"{100 * x:+.0f}".replace("-", "−") if x else "0"
        cells.append(label(pixel(x), 119, text, 15, "#486278", 600, "middle"))
    start = 134
    for section, rows in BLOCKS:
        height = 43 + len(rows) * 37
        cells.append(
            f'<rect x="20" y="{start}" width="1160" height="{height}" rx="14" fill="#fff"/>'
        )
        cells.append(label(40, start + 27, section, 18, weight=700))
        for x in (-1, -0.5, 0, 0.5, 1):
            tone = "#92A9B9" if x == 0 else "#E1EAF0"
            cells.append(
                f'<path d="M{pixel(x)} {start + 12}v{height - 24}" stroke="{tone}" stroke-width="1.2"/>'
            )
        for i, (title, a, b) in enumerate(rows):
            n, first, second, change, lo, hi = values[a, b]
            require(n == (14 if a == "control" else 30), "社区子集或意图总数不符")
            y = start + 51 + 37 * i
            tone = "#236B62" if lo > 0 else "#854E42" if hi < 0 else "#466582"
            cells.extend(
                [
                    label(41, y + 5, title, 16),
                    label(298, y + 5, str(n), 16, "#49647A", 500, "middle"),
                    label(
                        395,
                        y + 5,
                        f"{first} → {second}",
                        17,
                        weight=600,
                        anchor="middle",
                    ),
                    f'<path d="M{pixel(lo)} {y}H{pixel(hi)}" stroke="{tone}" stroke-width="4" stroke-linecap="round"/>',
                    f'<circle cx="{pixel(change)}" cy="{y}" r="6.8" fill="{tone}" stroke="white" stroke-width="1.6"/>',
                    label(998, y + 5, signed(change), 17, tone, 700, "middle"),
                    label(
                        1100,
                        y + 5,
                        f"[{signed(lo)}, {signed(hi)}]",
                        15,
                        "#486278",
                        500,
                        "middle",
                    ),
                ]
            )
        start += height + 10
    cells.extend(
        [
            label(
                34,
                783,
                "每行最多 30 个意图。最后一行只含前五有直接解答的 14 题。说明按要点编写，社区摘录来自真实帖子。",
                15,
                "#486278",
            ),
            label(
                34,
                807,
                "区间按意图配对重抽样 10,000 次计算。多项比较未校正，区间跨零不能证明两种条件等效。",
                15,
                "#486278",
            ),
            "</g>",
            "</svg>",
            "",
        ]
    )
    return "\n".join(cells)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, default=DEST)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    measured = score(DIR / "raw.json", RATINGS)
    require(measured == load(DIR / "scores.json"), "语言原始证据与图表分数不一致")
    result = draw(points(measured))
    if args.check:
        require(result == args.output.read_text("utf-8"), "语言图与原始结果不符")
    else:
        with args.output.open("x", encoding="utf-8", newline="\n") as stream:
            stream.write(result)


if __name__ == "__main__":
    main()
