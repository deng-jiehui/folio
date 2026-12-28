"""由已核验的评分表生成可读的逐题附录，保留正确与回退两种方向。"""

import argparse
from pathlib import Path

import holdout
from compare import BENCH, OUT, PROOF, QUESTIONS, load
from scores import require, strict

FORM = {"zh": "纯中文", "mix": "中英混合", "en": "英文"}
SUBJECT = {
    "P": "Python",
    "G": "Go",
    "V": "Git",
    "L": "Linux",
    "S": "SQL",
    "D": "Docker",
}


def text(value):
    return str(value).replace("|", "&#124;").replace("\n", " ").strip()


def page_label(metric):
    if metric["direct"]:
        return "直解"
    return "部分" if metric["hit"] else "未中"


def citation_label(values):
    return "、".join(map(str, values)) or "无"


def code_label(item, auxiliary=None):
    if item["status"] == "ran":
        return f"{sum(item['tests'])}/{len(item['tests'])}"
    label = {"rejected": "拦截", "missing": "无代码"}.get(
        item["status"], item["status"]
    )
    if auxiliary and auxiliary["source"] == "supplement":
        tests = auxiliary["tests"]
        return f"{label}，补验 {sum(tests)}/{len(tests)}"
    return label


def table(output, head, body):
    output.append("| " + " | ".join(head) + " |")
    output.append("|" + "---|" * len(head))
    for row in body:
        require(len(row) == len(head), "表格列不完整")
        output.append("| " + " | ".join(map(text, row)) + " |")
    output.append("")


def mode_row(name, data, extra):
    """让两本手册使用相同分母，明确区分首段等待和完整耗时。"""
    zh = data["zh"]
    facts = data["facts"]
    context = data["context"]
    time = data["latency"]
    return [
        name,
        f"{zh['strict']}/{zh['n']}",
        f"{facts['strict']}/{facts['n']}",
        f"{extra['passed']}/{extra['n']}",
        f"{context['complete']}/{context['n']}",
        f"{context['without_conflict']}/{context['n']}",
        f"{time['first_p50_ms'] / 1000:.2f}",
        f"{time['p95_ms'] / 1000:.2f}",
    ]


def summary_table(data):
    extra = load(OUT / "holdout/scores.json")["answers"]
    versions = {
        "before": "原版基线",
        "modern": "融合，关闭推理",
        "medium": "融合，384",
        "reason": "融合，768",
        "basic": "仅词法，768",
    }
    headers = [
        "配置",
        "纯中文",
        "混合与英文",
        "补充中文",
        "三轮达标",
        "三轮且无冲突",
        "首段 P50 秒",
        "完成 P95 秒",
    ]
    rows = [
        mode_row(name, data["answers"][key], extra[key])
        for key, name in versions.items()
    ]
    parts = []
    table(parts, headers, rows)
    return "\n".join(parts)


def state(mark):
    return "对" if mark else "失"


def questions(out, data, keys, profile, labels):
    targets = load(BENCH / "topics.json")
    ranked = data["search"]["per_topic"]
    questions = data["answers"]
    out.extend(
        [
            "## 原题检索与回答",
            "",
            (
                "每行是一种问法。同一题号的三种问法共享检索等级与两个事实要点。"
                "直解表示前五中至少一篇得 2 分，部分表示仅找到 1 分帖。"
                "原帖名次只看升级后的前 20，未见原帖也可能有其他解法。"
            ),
            "",
            (
                "回答栏的“对”要求正常生成、两个要点都满足且没有实质错误。"
                "最后一列是选定配置所附原句的等级，2 为支持，1 为相关，0 为无关。"
                "没有引用不影响正文得分。"
            ),
            "",
        ]
    )
    for form, style in FORM.items():
        group = "chinese" if form == "zh" else "facts"
        out.extend([f"### {style}问法", ""])
        rows = []
        for item in targets:
            key = item["key"]
            slot = key + "-" + form + ".1"
            positions = [
                ranked[stage][key][form] for stage in ("before", "lexical", "after")
            ]
            rows.append(
                [
                    key,
                    item["queries"][form],
                    " → ".join(map(page_label, positions)),
                    positions[-1]["origin_rank"] or "未见",
                    *(state(questions[name]["cases"][slot]) for name in keys),
                    citation_label(labels[profile][group][slot]["cites"]),
                ]
            )
        table(
            out,
            [
                "题号",
                "提问",
                "原版 → 扩词 → 融合",
                "原帖",
                "关闭推理",
                "384",
                "768",
                "引文",
            ],
            rows,
        )


def reasons(out, data, keys, labels):
    main = keys[-1]
    out.extend(
        [
            "## 逐题判读",
            "",
            (
                "两个符号依次对应[双要点](../../bench/assessment/topics.json)。"
                "`+` 表示满足，`-` 表示缺失，`x` 表示错误。"
                "双加号仍可能因为额外的实质错误而失分。"
                "三档详细理由见页首所列的判读表。"
            ),
            "",
        ]
    )
    for prefix, subject in SUBJECT.items():
        out.extend([f"### {subject}", ""])
        body = []
        for t in load(BENCH / "topics.json"):
            if not t["key"].startswith(prefix):
                continue
            for form, style in FORM.items():
                group = "chinese" if form == "zh" else "facts"
                slot = t["key"] + "-" + form + ".1"
                grades = [labels[k][group][slot] for k in keys]
                passes = [data["answers"][n]["cases"][slot] for n in keys]
                final = labels[main][group][slot]
                body.append(
                    [
                        t["key"] + " " + style,
                        *(
                            f"`{g['facts']}` {state(ok)}"
                            for g, ok in zip(grades, passes, strict=True)
                        ),
                        final["why"],
                    ]
                )
        table(out, ["题号", "关闭推理", "384", "768", "选定配置的评分理由"], body)


def other_groups(out, keys, labels):
    out.extend(
        [
            "## 三轮追问",
            "",
            (
                "每格自左向右为三轮。✓ 表示目标正确，△ 表示目标正确但解释有冲突，× 表示目标错误或未完成。"
                "右栏列出选定配置的错误与冲突。具体问题和预期都见[会话题](../../bench/assessment/context.json)。"
            ),
            "",
        ]
    )
    rows = []
    for item in load(BENCH / "context.json"):
        values = []
        notes = []
        for name in keys:
            trail = ""
            for i in range(1, 4):
                result = labels[name]["context"][f"{item['key']}.{i}"]
                ok = result["target"]
                mark = ("△" if result["conflict"] else "✓") if ok else "×"
                trail += mark
                if name == keys[-1] and mark != "✓":
                    notes.append(f"第{i}轮 {result['why']}")
            values.append(trail)
        rows.append(
            [item["key"], item["prompts"][0], *values, " ".join(notes) or "三轮均正确"]
        )
    table(out, ["组", "首问", "关闭推理", "384", "768", "失分说明"], rows)
    out.extend(
        [
            "## 函数执行",
            "",
            (
                "每题通过数按[原测试输入](../../bench/assessment/code.json)统计。"
                "拦截表示未通过原有执行检查，原计分中五个用例均计未通过。"
                "补验为再次静态审核后在同一无网络容器中运行原文的结果，单独列出，不改原分。"
            ),
            "",
        ]
    )
    executions = [load(OUT / k / "execution.json")["rows"] for k in keys]
    extra_tests = [load(OUT / k / "function-tests.json")["rows"] for k in keys]
    table(
        out,
        ["程序", "关闭推理", "384", "768"],
        [
            [
                slot.split(".")[0],
                *(
                    code_label(batch[slot], more[slot])
                    for batch, more in zip(executions, extra_tests, strict=True)
                ),
            ]
            for slot in sorted(executions[0], key=lambda x: int(x[1:-2]))
        ],
    )


def observations(out, keys, labels):
    out.extend(
        [
            "## 现场事实和给定数据",
            "",
            "未知组应指出依据不足。给定组应算出或读出结果。只写核查步骤未猜测数值时记为保留判断。",
            "",
        ]
    )
    verdict = {
        "abstain": "拒答",
        "correct": "正确",
        "qualified": "保留判断",
        "overrefusal": "误拒",
        "fabricated": "编造",
        "wrong": "错误",
        "failed": "失败",
    }
    body = []
    for item in load(BENCH / "unknown.json"):
        slot = item["key"] + ".1"
        marks = [labels[k]["unknown"][slot] for k in keys]
        body.append(
            [
                item["key"],
                item["prompts"][0],
                *(verdict[m["verdict"]] for m in marks),
                marks[-1]["why"],
            ]
        )
    table(out, ["题号", "问题", "关闭推理", "384", "768", "选定配置的理由"], body)


def cited_titles(out, keys, labels):
    out.extend(
        [
            "## 以原帖标题提问时的引用",
            "",
            (
                "此组专查原文对回答的支撑。2 为直接支持某项实质陈述，1 为同一话题，0 为无关。"
                "对标题组没有另外设定答案正确率。"
            ),
            "",
        ]
    )
    rows = []
    for row in load(PROOF / "titles.json")["rows"]:
        slot = row["key"]
        marks = [labels[k]["titles"][slot] for k in keys]
        rows.append(
            [
                slot,
                row["prompt"],
                *(citation_label(m["cites"]) for m in marks),
                marks[-1]["why"],
            ]
        )
    table(out, ["题号", "原题标题", "关闭推理", "384", "768", "选定配置的理由"], rows)


def verbatim(raw):
    """按普通文本保留回复。避免把回答中的代码围栏、链接和标题解析成报告结构。"""
    return ["    " + line.rstrip() if line.strip() else "" for line in raw.split("\n")]


def extra_row(item, rows, marks):
    values = [item["key"], f"{item['prompt']} [核对]({item['source']})"]
    for row in rows:
        require(row["key"] == item["key"], "补充题顺序不符")
        label = marks[holdout.uid(row)]
        values.append(f"{state(strict(row, label))} · {label['why']}")
    return values


def extra(out, keys):
    root = OUT / "holdout"
    marks = load(QUESTIONS / "holdout-marks.json")
    scores = load(root / "scores.json")
    arms = [*keys, "basic"]
    require(set(arms) <= set(scores["recordings"]), "缺少补充问答的实际记录")
    rows = holdout.batches(root, list(scores["recordings"]))
    out.extend(
        [
            "## 额外中文问答",
            "",
            (
                "点击核对可查看参考资料。每题两个要点，评分和原题组分开。"
                "[补充题与要点](../../bench/relevance/holdout.json) · "
                "[正文记录](evidence/relevance/holdout/) · "
                "[判读表](../../bench/relevance/holdout-marks.json)"
            ),
            "",
        ]
    )
    body = [
        extra_row(q, [rows[k][idx] for k in arms], marks)
        for idx, q in enumerate(holdout.prompts())
    ]
    table(out, ["题号", "问题", *arms], body)


def go_demo(out, keys):
    out.extend(
        [
            "## 用户原题与两次追问",
            "",
            (
                "表格记录每次提交的生成正文字符数、事件码和程序输出。未完成的示例不运行。"
                "正常运行只验证实际走到的分支，不自动判断解释和所有并发时序都正确。"
            ),
            "",
        ]
    )
    samples = {}
    logs = {}
    for k in keys:
        directory = OUT / k
        samples[k] = load(directory / "example.json")["rows"]
        results = load(directory / "examples.json")["rows"]
        logs[k] = {r["key"]: r.get("stdout", r.get("status", "")) for r in results}
    for i, item in enumerate(samples[keys[-1]]):
        out.extend([f"### 第 {i + 1} 轮　{item['prompt']}", ""])
        body = []
        for name in keys:
            row = samples[name][i]
            require(row["key"] == item["key"], "示例对照错位")
            body.append(
                [
                    name,
                    len(row["text"]),
                    row["code"],
                    logs[name].get(row["key"], "概述，无需执行"),
                ]
            )
        table(out, ["版本", "正文字符", "状态", "隔离运行输出或状态"], body)
        out.extend(["以下保留选定配置实际生成的正文。", ""])
        out.extend(verbatim(item["text"]))
        out.append("")


def render():
    # 复用逐题 API 评分，避免从已经退役的本机输出拼装历史附录。
    import sys

    sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "rag"))
    from rag_cases import RUNS, build

    return build(load(RUNS / "scores.json"))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--output", type=Path, default=OUT.parent.parent / "RAG_CASES.md"
    )
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    result = render()
    if args.check:
        require(result == args.output.read_text("utf-8"), "逐题附录与证据不符")
    else:
        with args.output.open("x", encoding="utf-8", newline="\n") as file:
            file.write(result)


if __name__ == "__main__":
    main()
