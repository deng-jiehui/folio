"""将语言诊断结果按意图一起展示，避免把关联当成证据的因果效应。"""

import argparse
from pathlib import Path
from statistics import mean

import language_auto
import language_repeat
import language_search
from casebook import table
from compare import OUT, load
from holdout import uid
from language_pairs import ARMS, DIR, PAIRS, RATINGS, SHEET, SOURCE, score
from pool_compare import paired
from scores import require, strict

NAMES = {
    "archive": "简问加真实社区摘录",
    "short": "中文简问",
    "domain": "简问加技术范围",
    "zh_none": "中文问，无资料",
    "en_none": "英文问，无资料",
    "zh_en": "中文问，英文资料",
    "en_en": "英文问，英文资料",
    "zh_zh": "中文问，中文资料",
    "en_zh": "英文问，中文资料",
}
DEST = OUT.parents[1] / "LANGUAGE_CASES.md"


def failures(flags):
    bare, notes, both = [], [], []
    for key, values in flags.items():
        require(set(values) == set(ARMS), "每题必须有八种条件")
        if not any(values[arm] for arm in ARMS[2:4]):
            bare.append(key)
        if not any(values[arm] for arm in ARMS[4:]):
            notes.append(key)
        if key in bare and key in notes:
            both.append(key)
    return bare, notes, both


def effects(flags):
    """先在题内平衡其余条件，再按意图配对，避免把一题多问当独立样本。"""
    require(bool(flags), "没有可供比较的意图")
    for values in flags.values():
        require(
            set(values) == set(ARMS) and set(values.values()) <= {0, 1},
            "每个意图都需要八个二值结果",
        )
    groups = {
        "question": (("zh_none", "zh_en", "zh_zh"), ("en_none", "en_en", "en_zh")),
        "material": (("zh_en", "en_en"), ("zh_zh", "en_zh")),
        "reference": (ARMS[2:4], ARMS[4:]),
    }
    results = {}
    for name, (left, right) in groups.items():
        results[name] = paired(
            [
                (mean(row[k] for k in left), mean(row[k] for k in right))
                for row in flags.values()
            ]
        )
    return results


def effect_table(flags):
    labels = {
        "question": "中文问 → 英文问",
        "material": "英文资料 → 中文资料",
        "reference": "无资料 → 有理想资料",
    }
    lines, body = [], []
    for name, row in effects(flags).items():
        low, high = row["interval"]
        body.append(
            [
                labels[name],
                row["win"],
                row["loss"],
                row["same"],
                f"{row['delta'] * 100:+.1f}",
                f"{low * 100:+.1f} 至 {high * 100:+.1f}",
            ]
        )
    table(lines, ["变更项", "上升", "下降", "不变", "平均差", "95% 区间"], body)
    return "\n".join(lines)


def paired_cells(left, right):
    require(left.keys() == right.keys(), "配对意图不同")
    result = [0, 0, 0, 0]
    for key, a in left.items():
        b = right[key]
        require({a, b} <= {0, 1}, "只能统计二值结果")
        result[(1 - a) * 2 + (1 - b)] += 1
    return result


def grade(row, mark):
    passed = "过" if strict(row, mark) else "失"
    return f"{passed} · `{mark['facts']}` · {mark['why']}"


def comparisons(measures):
    output, body = [], []
    for a, b in PAIRS:
        change = measures["changes"][f"{a}->{b}"]
        low, high = change["interval"]
        good, lose, win, bad = paired_cells(
            measures["answers"][a]["cases"], measures["answers"][b]["cases"]
        )
        require(change["win"] == win and change["loss"] == lose, "比较方向不符")
        body.append(
            [
                f"{NAMES[a]} → {NAMES[b]}",
                good,
                win,
                lose,
                bad,
                f"{change['delta'] * 100:+.1f}",
                f"{100 * low:+.1f} 至 {100 * high:+.1f}",
                f"{change['p_exact']:.3g}",
            ]
        )
    table(
        output,
        ["前 → 后", "都对", "改对", "改错", "都失分", "净变化", "95% 区间", "双侧 p"],
        body,
    )
    return "\n".join(output)


def results_table(measures):
    output = []
    rows = []
    for arm in ARMS:
        item = measures["answers"][arm]
        n = item["n"]
        total = item["passed"]
        rows.append(
            [
                NAMES[arm],
                f"{total}/{n}",
                f"{total / n:.1%}",
                f"{item['points']}/{n * 2}",
                item["clean"],
                item["extra_errors"],
            ]
        )
    table(
        output,
        [
            "问题与输入说明",
            "严格通过",
            "比例",
            "要点命中",
            "无瑕疵通过",
            "附加错误失分",
        ],
        rows,
    )
    return "\n".join(output)


def display_pair(row, first, second, labels):
    state = (row[first], row[second])
    require(state in ((0, 0), (1, 0), (1, 1)), "状态组合不成立")
    return labels[sum(state)]


def columns(search, segments):
    groups = [ARMS[:2], ARMS[2:4]]
    pages = {
        k: display_pair(search[k], "hit", "direct", ("未中", "部分", "直解"))
        for k in ARMS[:4]
    }
    notes = {
        k: display_pair(segments[k], "selected", "supports", ("未选", "无据", "有据"))
        for k in ARMS[:4]
    }
    return [f"{d[a]} / {d[b]}" for d in (pages, notes) for a, b in groups]


def retrieval_lines(flags):
    pages = load(language_search.SCORES)
    require(set(pages["cases"]) == set(flags), "列表和对照缺少共同题号")
    lines = ["## 同题的首屏检索", ""]
    rows = []
    for form in ARMS[:4]:
        result = pages["totals"][form]
        rows.append(
            [form, result["hit"], result["direct"], f"{100 * result['precision']:.1f}%"]
        )
    table(lines, ["问法", "前五有帮助", "前五有直接解答", "前五精度"], rows)
    return "\n".join(lines)


def repeat_table(arms):
    lines, body = [], []
    for name, run in arms.items():
        n = run["first"]["n"]
        same = n - len(run["changed"])
        require(
            n == run["second"]["n"] and 0 <= run["identical"] <= same <= n,
            "重复统计不一致",
        )
        body.append(
            [
                NAMES[name],
                f"{run['first']['passed']}/{n}",
                f"{run['second']['passed']}/{n}",
                f"{run['identical']}/{n}",
                f"{same}/{n}",
                "、".join(run["changed"]) or "无",
            ]
        )
    table(
        lines,
        [
            "相同请求",
            "首轮通过",
            "复测通过",
            "正文和状态一致",
            "通过与否一致",
            "通过与否变化的题号",
        ],
        body,
    )
    return "\n".join(lines)


def repeat_lines(metrics):
    lines = [
        "## 相同请求再问一次",
        "",
        (
            "第一轮进行中决定复测。按条件事先选定题目，第二轮将相同请求倒序发送。"
            "只重复不附资料的等义中英文问法，以及 14 道能找到直接解答帖的简问及其原文对照。"
            "两轮使用同一份模型与生成配置。正文和状态逐字相同的同题沿用判读。"
            f"本轮 {metrics['requests']} 次请求，{metrics['errors']} 次未正常完成，"
            f"另判读 {metrics['new']} 份新回答。"
        ),
        "",
        (
            "[复测输出](evidence/relevance/language/repeat.json) · "
            "[新增判读](../../bench/relevance/language-repeat.json) · "
            "[统计](evidence/relevance/language/repeat-scores.json)"
        ),
        "",
        repeat_table(metrics["arms"]),
        "",
    ]
    body = []
    for pair, record in metrics["changes"].items():
        a, b = pair.split("->")
        low, high = record["mean"]["interval"]
        body.append(
            [
                f"{NAMES[a]} → {NAMES[b]}",
                record["mean"]["n"],
                *(
                    f"{record[k]['delta'] * 100:+.1f}"
                    for k in ("first", "second", "mean")
                ),
                f"{low * 100:+.1f} 至 {high * 100:+.1f}",
            ]
        )
    table(
        lines,
        ["变更项", "题数", "首轮差", "复测差", "两轮平均差", "平均差 95% 区间"],
        body,
    )
    lines.extend(
        [
            "",
            (
                "差值均为通过率的百分点变化。先在每题内对两轮求均值，再按意图配对重抽样。"
                "调整顺序、运行状态等都可能影响重复性。两次结果不能代表长期波动。"
            ),
        ]
    )
    return "\n".join(lines)


def auto_table(metrics):
    comparisons = {
        "short->auto": "全部简问，无资料 → 自动",
        "short_subset->auto_subset": "有直接解答，无资料 → 自动",
        "auto_subset->archive": "有直接解答，自动 → 手选",
    }
    lines, body = [], []
    for pair, title in comparisons.items():
        a, b = pair.split("->")
        delta = metrics["changes"][pair]
        n = delta["n"]
        low, high = delta["interval"]
        body.append(
            [
                title,
                f"{metrics['answers'][a]['passed']}/{n}",
                f"{metrics['answers'][b]['passed']}/{n}",
                delta["win"],
                delta["loss"],
                f"{100 * delta['delta']:+.1f}",
                f"{100 * low:+.1f} 至 {100 * high:+.1f}",
            ]
        )
    table(
        lines,
        ["同一生成模板", "原通过", "后通过", "改对", "改错", "差值", "95% 区间"],
        body,
    )
    return "\n".join(lines)


def auto_lines(metrics):
    stages = {
        "missing": "未进候选",
        "title": "标题不过线",
        "body": "正文不过线",
        "combined": "综合分不过线",
        "outranked": "通过阈值但排在后面",
        "picked": "已选中",
        "other": "未展示",
    }
    labels = {"auto": "实选另段", "short": "无摘录", "archive": "与手选一致"}
    counts = metrics["counts"]
    lines = [
        "## 把自动选段放回同一模板",
        "",
        (
            "首轮之后追加的诊断。将应用在原 30 道简问上实际选中的摘录填入直连参考资料栏。"
            "22 道无引文，2 道与手选资料完全相同，按整份请求摘要复用对应的首轮回答。"
            f"另有 {metrics['requests']} 条不同输入实际补测，{metrics['errors']} 条未正常结束。"
            "差值和区间用百分点表示。这里没有使用应用的其他提示或输出处理。"
        ),
        "",
        (
            "[实际引用](evidence/rag/control/chinese.json) · "
            "[补测正文](evidence/relevance/language/auto.json) · "
            "[增量判读](../../bench/relevance/language-auto.json) · "
            "[复算](evidence/relevance/language/auto-scores.json)"
        ),
        "",
        auto_table(metrics),
        "",
        "对 14 题涉及的 20 个手选片段，按原帖、锚点与段落全文摘要核对，按 API 实际展示结果归类。"
        + "，".join(f"{title} {counts.get(key, 0)} 段" for key, title in stages.items())
        + "。",
        "",
    ]
    answers = metrics["answers"]
    body = []
    for key, values in sorted(metrics["stages"].items()):
        body.append(
            [
                f"[{key}](#{key.lower()})",
                " / ".join(stages[s] for s in values),
                "部分重合"
                if metrics["sources"][key] == "auto" and "picked" in values
                else labels[metrics["sources"][key]],
                *(
                    "过" if answers[arm]["cases"][key] else "失"
                    for arm in ("short", "auto", "archive")
                ),
            ]
        )
    table(
        lines,
        ["题号", "手选原文在自动筛选中的去向", "自动资料", "无资料", "自动", "手选"],
        body,
    )
    return "\n".join(lines)


def complete(data, ratings, measures, repeat=None, automatic=None):
    items = {row["key"]: row for row in load(SHEET)}
    rows = {(r["key"], r["arm"]): r for r in data}
    flags = {
        q["key"]: {a: measures["answers"][a]["cases"][q["key"]] for a in ARMS}
        for q in load(SOURCE)
    }
    bare, notes, both = failures(flags)
    real = measures["archive"]
    delta = real["change"]
    lines = [
        "# 提问语言与资料质量对照",
        "",
        (
            "[结论与限制](RELEVANCE.md) · [原题与要点](../../bench/assessment/topics.json) · "
            "[等义英译和两种资料](../../bench/relevance/language.json) · "
            "[输出](evidence/relevance/language/raw.json) · "
            "[判读](../../bench/relevance/language-marks.json) · "
            "[统计](evidence/relevance/language/scores.json)"
        ),
        "",
        (
            f"同一款 远端生成 API。{len(data)} 次独立请求，"
            f"有 {measures['errors']} 次未正常结束。去重后判读 {measures['distinct']} 个回答。"
            "8 组各测 30 个意图，另在有直接解答的 14 个意图上补测真实社区摘录。"
            "每题均要求两个预设要点和无实质性错误。回答始终要求中文。"
        ),
        "",
        (
            "前两行沿用原纯中文简问，第二行在简问前补了题库所属技术范围。"
            "后六行以原题中写明技术名和参数的中文问法及其等义英译作对照。"
            "两种资料均为根据要点写成的理想化参考，有时包含完整解法。"
            "这些结果用于诊断，不能视为搜索实测或直接上线后的准确度。"
        ),
        "",
        results_table(measures),
        "",
        (
            "严格通过允许不影响核心结论的轻微瑕疵。无瑕疵通过进一步排除这类答案。"
            "附加错误失分仅统计两个要点都命中，却因补充说明含实质错误而未通过的题。"
        ),
        "",
        "![同一模型下各组配对结果与差值区间](language-comparison.svg)",
        "",
        "## 按意图汇总三个因素",
        "",
        (
            "这是针对上述后六组的探索性统计。每个意图只计一次。"
            "比较提问语言时，在无资料、给英文、给中文三种情况下取平均。"
            "比较资料语言时，在两种提问语言下取平均。"
            "比较有无资料时，分别平均无资料的两种和有资料的四种组合。"
            "上升、下降、不变按题内平均值判断。平均差和区间以百分点计。"
            "10,000 次重抽样均整题抽取，保留六种回答的配对关系。"
        ),
        "",
        effect_table(flags),
        "",
        "## 同一道题在两种条件下的变化",
        "",
        (
            "净变化和区间以百分点计。每行用同一组 30 个意图配对，区间来自 10,000 次配对重抽样。"
            "双侧 p 来自不一致题目的精确检验，未做多重比较校正。未检测到差异不能证明两个条件等效。"
        ),
        "",
        comparisons(measures),
        "",
        "## 用前五条中的真实资料再试",
        "",
        (
            "在前五条有直接解答的 14 道中文简问上，按人工相关性判读选择"
            "[归档原句或代码](../../bench/relevance/real-excerpts.json)。"
            "保持问题、指令及模型相同，分别对比不给资料、给手选材料这两种情况。"
            f"通过数从 {real['control']['passed']}/14 变为 {real['selected']['passed']}/14，"
            f"改对 {delta['win']} 题，改错 {delta['loss']} 题。"
            "手选排除了线上定位片段的难度，这个差值只适用于上述 14 题。"
        ),
        "",
        *([auto_lines(automatic[0]), ""] if automatic else []),
        *([repeat_lines(repeat[0]), ""] if repeat else []),
        retrieval_lines(flags),
        "",
        "## 哪些意图值得复查",
        "",
        f"- 两种等义问法在不附资料时都未通过的有 {len(bare)} 题，题号为 {'、'.join(bare) or '无'}。",
        f"- 给出完备资料仍在四种语言组合中全失分的有 {len(notes)} 题，题号为 {'、'.join(notes) or '无'}。",
        f"- 上述两类共有 {len(both)} 题，题号为 {'、'.join(both) or '无'}。这些计数只使用首轮，每种条件各生成一次。",
        "",
        (
            "“+”为符合，“-”为遗漏，“x”为错误。两项满足后出现额外实质错误也失分。"
            "正文内的技术标识符可能写成英文。判读顺序隐藏条件名称，以下按条件还原以便对照。"
        ),
        "",
    ]
    for topic in load(SOURCE):
        key = topic["key"]
        item = items[key]
        lines.extend(
            [
                f"### {key}",
                "",
                f"- 简问为 {topic['queries']['zh']}",
                f"- 写明条件的中文问题为 {topic['queries']['mix']}",
                f"- 对应英译为 {item['en']}",
                f"- 核对要点为 {'。'.join(topic['facts'])}。",
                "",
            ]
        )
        body = []
        active = dict(flags[key])
        if key in real["selected"]["cases"]:
            active["archive"] = real["selected"]["cases"][key]
        for arm, passed in active.items():
            reply = rows[key, arm]
            mark = ratings[uid(reply)]
            require(strict(reply, mark) == passed, "通过状态与证据不同")
            body.append([NAMES[arm], grade(reply, mark)])
        if automatic and automatic[0]["sources"][key] != "short":
            source = automatic[0]["sources"][key]
            reply = automatic[1][key] if source == "auto" else rows[key, source]
            mark = automatic[2][uid(reply)]
            require(
                strict(reply, mark) == automatic[0]["answers"]["auto"]["cases"][key],
                "实选材料核分不符",
            )
            body.append(["简问加自动摘录", grade(reply, mark)])
        if repeat:
            for reply in repeat[1]:
                if reply["key"] != key:
                    continue
                arm = reply["arm"]
                mark = repeat[2][uid(reply)]
                require(
                    strict(reply, mark)
                    == repeat[0]["arms"][arm]["second"]["cases"][key],
                    "复测记录和分数不同",
                )
                body.append(["复测 · " + NAMES[arm], grade(reply, mark)])
        table(lines, ["条件", "结果与理由"], body)
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--output", type=Path, default=DEST)
    args = parser.parse_args()
    raw = DIR / "raw.json"
    measures = score(raw, RATINGS)
    require(measures == load(DIR / "scores.json"), "语言诊断成绩与原始记录不一致")
    first, ratings = load(raw), load(RATINGS)
    second, extra = load(DIR / "repeat.json"), load(language_repeat.EXTRA)
    metrics = language_repeat.score(first, second, ratings, extra)
    require(
        metrics
        == {k: v for k, v in load(DIR / "repeat-scores.json").items() if k != "inputs"},
        "重复成绩不一致",
    )
    actual, more = load(DIR / "auto.json"), load(language_auto.EXTRA)
    auto = language_auto.score(first, actual, ratings, more)
    require(
        auto
        == {k: v for k, v in load(DIR / "auto-scores.json").items() if k != "inputs"},
        "自动摘录成绩不一致",
    )
    result = complete(
        first["rows"],
        ratings,
        measures,
        (metrics, second["rows"], ratings | extra),
        (auto, {reply["key"]: reply for reply in actual["rows"]}, ratings | more),
    )
    if args.check:
        require(result == args.output.read_text(encoding="utf-8"), "诊断附录过期")
        main_report = (DEST.parent / "RELEVANCE.md").read_text(encoding="utf-8")
        require(results_table(measures) in main_report, "正文统计与诊断数据不符")
        require(repeat_table(metrics["arms"]) in main_report, "正文复测表过期")
        require(auto_table(auto) in main_report, "正文自动摘录对照过期")
        flags = {
            q["key"]: {a: measures["answers"][a]["cases"][q["key"]] for a in ARMS}
            for q in load(SOURCE)
        }
        require(effect_table(flags) in main_report, "正文因素对照过期")
    else:
        with args.output.open("x", encoding="utf-8", newline="\n") as out:
            out.write(result)


if __name__ == "__main__":
    main()
