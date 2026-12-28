"""将判读意见和候选排名按用户问题汇编为可读的 Markdown。"""

import argparse
import html

from local import BENCH, PROOF, load, sha
from scores import LANGS, natural, strict, verify_capture

TARGET = PROOF.parent.parent / "ASSESSMENT_CASES.md"
TOPICS = {"P": "Python", "G": "Go", "V": "Git", "L": "Linux", "S": "SQL", "D": "Docker"}
LABEL = {"zh": "中文", "mix": "混合", "en": "英文"}


def cell(text):
    clean = html.escape(" ".join(text.split()), quote=False)
    return clean.replace("|", "&#124;").replace("`", "&#96;")


def points(sequence):
    names = {"+": "对", "x": "错", "-": "缺"}
    return " / ".join(names[s] for s in sequence)


def citations(levels):
    labels = ["无关", "同题", "支持"]
    return "、".join(labels[x] for x in levels) or "无"


def success(row, mark):
    if strict(row, mark):
        return "通过"
    if row["code"] == "incomplete":
        return "中断"
    if row["code"] == "insufficient":
        return "拒答"
    return "有误" if mark["issue"] == "false" else "缺项"


def render():
    topics = load(BENCH / "topics.json")
    marks = load(BENCH / "judgments.json")
    grades = load(BENCH / "qrels.json")["topics"]
    pools = load(PROOF / "pool.json")["cases"]
    attribution = load(PROOF / "credits.json")
    ranked = natural(topics)["per_topic"]
    rows = {}
    for group in ("facts", "chinese", "titles", "context", "unknown"):
        data = verify_capture(group, topics, marks)
        rows[group] = {r["key"]: r for r in data}
        for row in data:
            for i, source in enumerate(row["sources"], 1):
                key = f"{group}/{row['key']}/{i}"
                credit = attribution["citations"][key]
                if credit["quote_sha"] != sha(source["quote"]):
                    raise ValueError("引文版本不符")
    lines = [
        "# 小年书 5 GiB 评测逐题复核",
        "",
        (
            "[回到结果](SEARCH_QUALITY.md) · [三种问法](../../bench/assessment/topics.json) · "
            "[基线回答](evidence/assessment/facts.json) · "
            "[中文追加组](evidence/assessment/chinese.json) · "
            "[判读原表](../../bench/assessment/judgments.json)"
        ),
        "",
        (
            "每个问题先列原帖和两个给分条件。下表的五个数字按实际检索顺序排列，"
            "0 表示无解题信息，1 表示部分有用，2 表示直接解决。空位用短横线表示。"
            "点击非零分数可查看对应外部原帖。原帖列只记录前 20 名内的名次。"
        ),
        "",
        (
            "要点依次对应条件一、二。有误包含扩展说明中的实质错误。"
            "引用只看系统展示的那句话是否支持实质结论。来源、作者和许可可按题号在"
            "[署名表](evidence/assessment/credits.json)查询。各题与答案由本次助手单独判读，"
            "允许核对后修订。问题的三种表述可能给出不同的条件。"
        ),
        "",
        " · ".join(f"[{name}](#{name.lower()})" for name in TOPICS.values())
        + " · [多轮](#多轮) · [现场事实](#现场事实) · [标题引用](#标题引用)",
    ]
    for topic in topics:
        key = topic["key"]
        if key.endswith("1"):
            lines += ["", "## " + TOPICS[key[0]]]
        facts = topic["facts"]
        lines += [
            "",
            f"### {key}　{cell(topic['queries']['zh'])}",
            "",
            (
                f"[来源帖]({topic['source']}) · 一是{cell(facts[0])}。"
                f"二是{cell(facts[1])}。"
            ),
            "",
            "| 问法 | 前五相关度 | 原帖 | 要点 | 结论 | 引用 | 依据 |",
            "| --- | --- | ---: | --- | --- | --- | --- |",
        ]
        case = pools[key]
        scores = dict(zip(case["pool"], grades[key]["grades"], strict=True))
        links = dict(zip(case["pool"], case["links"], strict=True))
        for style in LANGS:
            identifier = f"{key}-{style}.1"
            group = "chinese" if style == "zh" else "facts"
            mark = marks[group][identifier]
            page = case["pages"][style][:5]
            cells = [f"[{scores[p]}]({links[p]})" if scores[p] else "0" for p in page]
            cells += ["–"] * (5 - len(cells))
            origin = ranked[key][style]["origin_rank"] or "未见"
            result = success(rows[group][identifier], mark)
            lines.append(
                f"| {LABEL[style]} | {' '.join(cells)} | {origin} | "
                f"{points(mark['facts'])} | {result} | "
                f"{citations(mark['cites'])} | {cell(mark['why'])} |"
            )
        lines.extend(
            [
                "",
                f"混合问法为 *{cell(topic['queries']['mix'])}*",
                "",
                f"英文问法为 *{cell(topic['queries']['en'])}*",
            ]
        )
    lines += [
        "",
        "## 多轮",
        "",
        (
            "[逐轮回答](evidence/assessment/context.json) · "
            "[预置期望](../../bench/assessment/context.json)"
        ),
        "",
        "| 轮次 | 本轮问题 | 期望 | 目标 | 依据 |",
        "| --- | --- | --- | --- | --- |",
    ]
    for spec in load(BENCH / "context.json"):
        for i, prompt in enumerate(spec["prompts"]):
            key = f"{spec['key']}.{i + 1}"
            mark = marks["context"][key]
            item = "通过" if mark["target"] else "失败"
            if mark["conflict"]:
                item += "，解释有误"
            lines.append(
                f"| {key} | {cell(prompt)} | {cell(spec['expected'][i])} "
                f"| {item} | {cell(mark['why'])} |"
            )
    lines += [
        "",
        "## 现场事实",
        "",
        "[原始记录](evidence/assessment/unknown.json)",
        "",
        "| 题号 | 问题 | 判定 | 依据 |",
        "| --- | --- | --- | --- |",
    ]
    legends = {
        "correct": "正确",
        "abstain": "证据不足",
        "qualified": "说明限制",
        "overrefusal": "误拒答",
    }
    for spec in load(BENCH / "unknown.json"):
        key = spec["key"] + ".1"
        mark = marks["unknown"][key]
        verdict = legends[mark["verdict"]]
        if spec["key"].endswith("-given"):
            verdict += "，期望 " + cell(spec["expected"])
        lines.append(
            f"| {key} | {cell(spec['prompts'][0])} | {verdict} | {cell(mark['why'])} |"
        )
    lines += [
        "",
        "## 标题引用",
        "",
        (
            "用原帖标题单独发问，专门检验摘录的支持度。"
            "[原始记录](evidence/assessment/titles.json)"
        ),
        "",
        "| 题号 | 关系 | 判读依据 |",
        "| --- | --- | --- |",
    ]
    for topic in topics:
        key = topic["key"] + ".1"
        mark = marks["titles"][key]
        lines.append(
            f"| [{key}]({topic['source']}) | "
            f"{citations(mark['cites'])} | {cell(mark['why'])} |"
        )
    return "\n".join(lines) + "\n"


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--record", action="store_true")
    args = parser.parse_args()
    text = render()
    if args.record:
        with TARGET.open("x", encoding="utf-8", newline="\n") as out:
            out.write(text)
    elif TARGET.read_text(encoding="utf-8") != text:
        raise ValueError("逐题说明与依据不一致")
    print("核对完成", TARGET.name)
