"""根据原始记录与已复核分数生成逐题索引。"""

import argparse
from html import escape

from rag_ratings import entries, grading_folder
from rag_trace import ARMS, BENCH, BOOK, RUNS, load, require

# 由 rag_trace 设置旧基准脚本所在目录。
# isort: split
import holdout

PAGE = RUNS.parent.parent / "RAG_CASES.md"
FORMS = {
    "zh": "中文简问",
    "domain": "注明技术范围",
    "mix": "中文完整问法",
    "aligned": "等义英文长问",
    "en": "英文短语",
}
TOPICS = {
    "P": "Python",
    "G": "Go",
    "V": "Git",
    "L": "命令行",
    "S": "SQL",
    "D": "Docker",
}
STATUS = {
    "false": "实质错误",
    "minor": "轻微瑕疵",
    "missing": "缺要点",
    "miss": "缺要点",
    "omission": "有遗漏",
    "incomplete": "未完成",
    "refusal": "拒答",
    "insufficient": "证据不足",
    "failed": "请求失败",
    "ok": "正确",
}


def safe(value):
    s = escape(" ".join(value.split()), quote=False)
    for symbol in "|*~[]_\x60":
        s = s.replace(symbol, f"&#{ord(symbol)};")
    return s


def comparison(x, y):
    return (("都未过", "改对"), ("改错", "都通过"))[int(x)][int(y)]


def evidence_text(item):
    return f"{item['input']} / {item['shown'] if item['published'] else '—'}"


def verdict(passed, mark):
    if passed:
        return "过" if mark["issue"] == "ok" else "过（轻微）"
    return STATUS.get(mark["issue"], "未过") if mark["issue"] != "ok" else "未通过"


def records(arm, scores):
    path = RUNS / arm
    result = scores["runs"][arm]
    main = load(BOOK / arm / "judgments.json")
    extra = load(BOOK / arm / "extra.json")
    answers = {}
    for mode in ("facts", "chinese", "aligned", "holdout"):
        for row in entries(grading_folder(path, mode), mode):
            key = row["key"]
            if mode in extra:
                mark = extra[mode][holdout.uid(row)]
                part = (
                    "holdout" if mode == "holdout" else key.split("-")[-1].split(".")[0]
                )
                passed = result["extra"][part]["cases"][key]
                evidence = None
            else:
                mark = main[mode][key]
                passed = result["core"]["cases"][key]
                evidence = result["evidence"]["cases"][key]
            require(key not in answers, f"重复的题号 {key}")
            answers[key] = {
                "prompt": row["prompt"],
                "state": verdict(passed, mark),
                "passed": passed,
                "why": mark["why"],
                "evidence": evidence_text(evidence) if evidence else "未标",
            }
    require(len(answers) == 168, "逐题明细应含 150 条问法和 18 条补充题")
    return answers


def example(key, before, after):
    a, b = before[key], after[key]
    require(a["prompt"] == b["prompt"], "题面不一致")
    effect = comparison(a["passed"], b["passed"])
    notes = safe(b["why"])
    if effect in {"改对", "改错"}:
        notes = f"旧版{safe(a['why'])} 新版{notes}"
    details = (
        f"{a['evidence']} → {b['evidence']}"
        if a["evidence"] != "未标"
        else "未单独判读"
    )
    return (
        f"| {safe(a['prompt'])} | {a['state']} → {b['state']} | {effect} | "
        f"{details} | {notes} |"
    )


def build(data):
    before, after = (records(name, data) for name in ARMS)
    lines = [
        "# 点点 RAG 回归逐题对照",
        "",
        "[结果与解读](RAG.md) · [复测步骤](RAG_RUN.md) · [旧版实测](evidence/rag/control/) · [新版实测](evidence/rag/after/) · [判读明细](../../bench/rag/)",
        "",
        (
            "每行按旧版 → 新版列出。两项要点齐全、生成正常、没有实质错误才通过。轻微措辞问题单列。"
            "变化时给出两版判读，其余给出新版判读。要核对实际措辞，可在两版 JSON 中检索题号。"
        ),
        "",
        (
            "资料一栏为「送入模型覆盖的要点数 / 最终引用覆盖的要点数」，取 0、1 或 2。"
            "破折号表示没有展示引文，0 表示有引文但没直接支持该题的要点。"
            "标为“未单独判读”的问法仅核对正文和原文回查数量，不推定是否覆盖要点。"
        ),
        "",
        "问法后缀依次为 "
        + "、".join(f"`-{k}.1`（{v}）" for k, v in FORMS.items())
        + "。"
        "例如 `P1-zh.1` 是 P1 的中文简问，原始记录位于 `chinese.json`。"
        "完整问法及英文短语见 `facts.json`，另两种问法见 `aligned.json`。新版追加 78 题统一使用[完整重测目录](evidence/rag/after-extra/)，[首次受额度限制的记录](evidence/rag/after/)单列。",
        "",
        "## 有进退的题目",
        "",
        "| 问法 | 改对 | 改错 |",
        "| --- | --- | --- |",
    ]
    for form, label in {**FORMS, "holdout": "中文补充题"}.items():
        moves = data["changes"][form]["questions"]
        improved, fell = ("、".join(moves[key]) or "无" for key in ("gained", "lost"))
        lines.append(f"| {label} | {improved} | {fell} |")
    topics = load(BENCH / "topics.json")
    for group, label in TOPICS.items():
        lines += ["", f"## {label}", ""]
        for topic in (x for x in topics if x["key"].startswith(group)):
            slug = topic["key"]
            lines += [
                f"### {slug}",
                "",
                "核对要点为" + "，以及".join(safe(x) for x in topic["facts"]) + "。",
                "",
                "| 问题 | 正文 | 变化 | 资料 | 判读 |",
                "| --- | --- | --- | --- | --- |",
            ]
            for form in FORMS:
                key = f"{slug}-{form}.1"
                lines.append(example(key, before, after))
            lines.append("")
    lines += [
        "## 中文补充题",
        "",
        "这 18 题在上轮使用过。本轮选定版本后才纳入评分。对应原始答复见[旧版](evidence/rag/control/holdout.json)和[新版完整重测](evidence/rag/after-extra/holdout.json)。",
        "",
        "| 编号 | 问题 | 正文 | 变化 | 资料 | 判读 |",
        "| --- | --- | --- | --- | --- | --- |",
    ]
    for item in holdout.prompts():
        key = item["key"]
        lines.append(f"| {key} " + example(key, before, after))
    lines += [
        "",
        "## 其他回归检查",
        "",
        "下面这些位置沿用各自的判准，不与上文相加。原始记录按问答位置排列。",
        "",
        "| 内容 | 旧版 | 新版 | 另查 |",
        "| --- | --- | --- | --- |",
    ]
    for label, name, source in [
        ("原题标题与返回的来源", "titles", "judgments"),
        ("现场信息与给定数据", "unknown", "judgments"),
        ("三轮追问", "context", "judgments"),
        ("受限 Python 程序", "code", "execution"),
        ("代码补充执行", "code", "function-tests"),
        ("Go 示例和两轮追问", "example", "examples"),
    ]:
        left, right = (f"[{name}.json](evidence/rag/{arm}/{name}.json)" for arm in ARMS)
        links = []
        for arm, text in zip(ARMS, ("旧", "新"), strict=True):
            root = "../../bench/rag" if source == "judgments" else "evidence/rag"
            kind = "判读" if source == "judgments" else "运行结果"
            links.append(f"[{text}版{kind}]({root}/{arm}/{source}.json)")
        lines.append(f"| {label} | {left} | {right} | {' · '.join(links)} |")
    return "\n".join(lines) + "\n"


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    text = build(load(RUNS / "scores.json"))
    if args.check:
        require(PAGE.read_text(encoding="utf-8") == text, "逐题表与分数不同")
    else:
        with PAGE.open("x", encoding="utf-8", newline="\n") as f:
            f.write(text)
    print("逐题表核验完成")
