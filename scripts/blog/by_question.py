"""用匿名判读、引用掩码与客户端时钟生成逐题 Markdown。"""

import argparse
from html import escape
from pathlib import Path

from blog_cases import ARMS, OUT, cases
from rate import answer_uid, grades
from runtime import load, require

FINAL = OUT.parent / "blog-final"


def cell(s):
    return (
        escape(s, quote=False)
        .replace("|", "&#124;")
        .replace("\n", " ")
        .replace("`", "&#96;")
    )


def duration(n):
    if n is None:
        return "—"
    return f"{n / 1000:.2f}"


def describe(r, score, grade):
    label = (
        "通过"
        if score["pass"]
        else {"abstain": "弃答", "fail": "失败", "wrong": "错误"}[score["outcome"]]
    )
    if score["outcome"] == "abstain" and score["pass"]:
        label = "正确拒答"
    elif score["fast"]:
        label = "通过✓"
    if r["event"] == "failure":
        return f"{label} {cell(r['code'])}"
    mark = grade.get("mark", "")
    if mark and mark not in ("fail", "abstain"):
        label += " " + mark
    return label + " · " + duration(r["prose_ms"]) + " / " + duration(r["total_ms"])


def render(root):
    raw = load(root / "rag/answers.json")
    ratings = load(root / "rag/ratings.json")
    scores = grades(raw, ratings)
    focus = root.name == "blog-focus"
    if not focus:
        ranks = load(root / "search/paired.json")
        pages = {arm: {v["key"]: v["first"] for v in ranks[arm]} for arm in ARMS}
    answers = {
        arm: {v["key"]: v for v in raw["rows"] if v["arm"] == arm} for arm in ARMS
    }
    out = [
        "# 扩容后逐题对照" + ("（首轮）" if root.name == "blog" else "（复测）"),
        "",
        f"[实验结果](BLOG.md) · [评分口径](../../bench/blog/PROTOCOL.md) · [原始回答](evidence/{root.name}/rag/answers.json) · [判读依据](evidence/{root.name}/rag/ratings.json) · [首屏记录](evidence/{root.name}/search/paired.json)",
        "",
        "找帖列是独立搜索轮中同一目标文章优化前后的名次，前 20 中未出现用「外」表示。用时为问答轮客户端收到首段生成正文和终结事件的秒数。「✓」表示严格正确且同时满足 5 秒、10 秒上限。问题在终止前没有生成正文时，首段记为「—」。",
        "",
        "两位数字依次对应题面预先写下的两个要点。1 表示满足，0 表示缺失或错误。感叹号表示另有实质错误。给定输入的对照题只有一项。引文列是实际回答的正确要点中能由公开引文支持的个数。点击新题题号查看已知目标文章，相同事实也可能在其他来源中找到。",
        "",
    ]
    if focus:
        out[0] = "# 调整简答要求前后的逐题对照"
        out[2] = (
            "[简答试验](BLOG_FOCUS.md) · [约定](../../bench/blog/FOCUS.md) · "
            "[原始回答](evidence/blog-focus/rag/answers.json) · "
            "[判读依据](evidence/blog-focus/rag/ratings.json)"
        )
        out[4] = (
            "旧版为上一轮的检索定版，新版为候选简答版。"
            "找帖列为此批问答同时发起的列表中目标文章的名次，前 20 未出现记「外」。"
            "计时为客户端收到首段和完整回答的秒数，✓ 指答对且同时满足 5 秒和 10 秒时限。"
        )
    sections = [
        ("36 道新博客题", lambda q: q.family == "blog"),
        ("30 道中文简问", lambda q: q.family == "topic" and q.lang == "zh"),
        ("30 道中英混写", lambda q: q.family == "topic" and q.lang == "mix"),
        ("30 道英语提问", lambda q: q.family == "topic" and q.lang == "en"),
        ("十组现场未知与已给数据对照", lambda q: q.family in ("unknown", "given")),
    ]
    all_questions = cases()
    for section, part in sections:
        out.extend(
            [
                "## " + section,
                "",
                "| 题号 | 提问 | 找帖 | 旧版 · 首段 / 完成 | 新版 · 首段 / 完成 | 引文支持 | 未通过原因 |",
                "| --- | --- | --- | --- | --- | --- | --- |",
            ]
        )
        for q in filter(part, all_questions):
            title = f"[{q.key}]({q.origin})" if q.origin else q.key
            rank, grounded, info, problems = [], [], [], []
            for label, arm in zip(("旧", "新"), ARMS, strict=True):
                row = answers[arm][q.key]
                mark = ratings["answers"].get(answer_uid(row), {})
                outcome = scores[arm][q.key]
                info.append(describe(row, outcome, mark))
                if q.post:
                    if focus:
                        ids = row["ids"]
                        target = str(ids.index(q.post) + 1) if q.post in ids else "外"
                        rank.append("失败" if "list_error" in row else target)
                    else:
                        first = pages[arm][q.key]
                        rank.append(
                            "失败" if "error" in first else str(first["rank"] or "外")
                        )
                    grounded.append(str(outcome["grounded"]))
                if not outcome["pass"]:
                    reason = (
                        mark.get("note")
                        or row["timings"].get("fallback")
                        or row["code"]
                    )
                    problems.append(label + "版 " + cell(reason))
            values = [
                title,
                cell(q.question),
                " → ".join(rank) or "—",
                *info,
                " → ".join(grounded) or "—",
                "<br>".join(problems) or "—",
            ]
            out.append("| " + " | ".join(values) + " |")
        out.append("")
    return "\n".join(out)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--root", type=Path, default=FINAL)
    cli.add_argument("--out", type=Path)
    cli.add_argument("--check", action="store_true")
    args = cli.parse_args()
    if args.out is None:
        name = {
            "blog": "BLOG_FIRST_CASES.md",
            "blog-focus": "BLOG_FOCUS_CASES.md",
        }.get(args.root.name, "BLOG_CASES.md")
        args.out = OUT.parent.parent / name
    body = render(args.root)
    if args.check:
        require(args.out.read_text(encoding="utf-8") == body, "逐题说明不一致")
    else:
        with args.out.open("x", encoding="utf8", newline="\n") as dst:
            dst.write(body)
