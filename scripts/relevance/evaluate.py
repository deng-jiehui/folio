"""复算整套问答。复用原判准，检查同题、同页、引用授权及代码审批摘要。"""

import argparse
import math
import statistics
import sys
from collections import Counter
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "assessment"))

import boundaries
import dialog
import proofs
import replay
import scores
from checks import other_measures
from compare import (
    BENCH,
    OUT,
    PROOF,
    QUESTIONS,
    TRANSFER,
    load,
    save,
    sha,
    transfer_metrics,
)
from pool_compare import FILES, paired
from pool_compare import evaluate as pool_scores
from scores import require

GRADED = ("facts", "chinese", "unknown", "context", "titles")


def choices(rows, marks, *, clean=False):
    """原判准不变。另算把所有轻微措辞问题也判为失败的下界。"""
    outcome = {}
    for row in rows:
        key = row["key"]
        mark = marks[key]
        passed = scores.strict(row, mark)
        outcome[key] = int(passed and (not clean or mark["issue"] == "ok"))
    return outcome


def switches(before, after, keys):
    """按问法逐项计数，避免同一意图内进退抵消后看不到具体退步。"""
    require(
        len(keys) == len(set(keys)) and set(keys) <= before.keys() & after.keys(),
        "题号缺失或重复",
    )
    return {
        "pass_both": sum(before[k] == after[k] == 1 for k in keys),
        "fail_both": sum(before[k] == after[k] == 0 for k in keys),
        "gained": [k for k in keys if before[k] < after[k]],
        "lost": [k for k in keys if before[k] > after[k]],
    }


def timing(rows):
    durations = sorted(
        r["timings"]["total_ms"] for r in rows if "total_ms" in r["timings"]
    )
    first = [
        r["timings"]["first_ms"] for r in rows if r["timings"].get("first_ms", 0) > 0
    ]
    tokens = sum(r["timings"].get("completion_tokens", 0) for r in rows)
    return {
        "n": len(durations),
        "p50_ms": statistics.median(durations) if durations else None,
        "p95_ms": durations[math.ceil(0.95 * len(durations)) - 1]
        if durations
        else None,
        "first_n": len(first),
        "first_p50_ms": statistics.median(first) if first else None,
        "output_tokens": tokens,
        "chars": sum(len(r["text"]) for r in rows),
    }


def make_sheet(path):
    data = {"inputs": {}}
    for mode in GRADED:
        src = path / (mode + ".json")
        data["inputs"][mode] = sha(src)
        data[mode] = {}
        for row in load(src)["rows"]:
            mark = {"cites": [None] * len(row["sources"]), "why": ""}
            if mode in ("facts", "chinese"):
                mark.update(facts="", issue="")
            elif mode == "unknown":
                mark.update(verdict="")
            elif mode == "context":
                mark.update(target=None, conflict=None)
            data[mode][row["key"]] = mark
    return data


def check_labels(marks):
    require(set(marks["inputs"]) == set(GRADED), "判读文件不完整")
    for mode in GRADED:
        for key, mark in marks[mode].items():
            require(
                isinstance(mark["why"], str) and mark["why"].strip(), f"{key} 无理由"
            )
            require(
                all(type(x) is int and x in (0, 1, 2) for x in mark["cites"]),
                f"{key} 引用未判",
            )
            if mode in ("facts", "chinese"):
                require(
                    mark["issue"]
                    in {
                        "ok",
                        "minor",
                        "false",
                        "miss",
                        "missing",
                        "incomplete",
                        "insufficient",
                        "failed",
                        "refusal",
                        "omission",
                    },
                    f"{key} 等级错误",
                )
            if mode == "context":
                require(
                    type(mark["target"]) is bool and type(mark["conflict"]) is bool,
                    "追问漏判",
                )
            if mode == "unknown":
                require(
                    mark["verdict"]
                    in {
                        "abstain",
                        "correct",
                        "qualified",
                        "overrefusal",
                        "fabricated",
                        "wrong",
                        "failed",
                    },
                    "现场问题漏判",
                )


def validate_references(row):
    # 上一轮缺续答凭据时不会发出请求，采集器仅保留失败占位。
    if "paragraphs" not in row:
        require(
            row["event"] == "failure"
            and not row["text"]
            and row["checks"] == row["sources"] == [],
            "缺失引文段落的记录包含回复",
        )
        return
    require(
        len(row["checks"]) == len(row["sources"]) == len(row["paragraphs"])
        and all(type(ok) is bool for ok in row["checks"]),
        "引文记录错位",
    )
    for i, src in enumerate(row["sources"]):
        if row["checks"][i]:
            require(
                src["number"] == i + 1
                and dialog.matches(
                    src, row["paragraphs"][i], {src["anchor"]: src["quote"]}
                ),
                "离线链接、引文或引用标记与在线检查矛盾",
            )


def verify_sources(path, sets):
    credits = load(path / "credits.json")
    expected = {}
    for group, rows in sets.items():
        for row in rows:
            validate_references(row)
            for i, src in enumerate(row["sources"], 1):
                key = f"{group}/{row['key']}/{i}"
                expected[key] = sha(src["quote"])
    require(
        expected == {k: v["quote_sha"] for k, v in credits["citations"].items()},
        "引文署名摘要错误",
    )
    require(
        credits["titles"] == load(OUT.parent / "rag/control/credits.json")["titles"],
        "归档来源变更",
    )
    return len(expected)


def stage_for(arm, sets):
    """先按在线排序标识选池，后面还要核对每个首屏的完整编号顺序。"""
    enabled = set()
    for row in sets["facts"] + sets["chinese"]:
        flag = row["timings"].get("title_ranked", False)
        require(type(flag) is bool, "排序标识无效")
        if row["key"].endswith("-en.1"):
            require(not flag, "英文对照不应启用标题排序")
        else:
            enabled.add(flag)
    require(len(enabled) == 1, f"{arm} 未全程使用相同的中文检索路径")
    if arm == "before":
        require(enabled == {False}, "基线不应启用新排序")
        return "before"
    return "after" if True in enabled else "lexical"


def execution_details(rows, runs):
    require({row["key"] for row in rows} == runs.keys(), "执行记录缺少题目")
    return {
        "status": dict(Counter(v["status"] for v in runs.values())),
        "excluded_imports": boundaries.excluded(rows, runs),
        "failed_after_run": [
            k for k, v in runs.items() if v["status"] == "ran" and not all(v["tests"])
        ],
    }


def results(arm, pool, *, proof_root=OUT, book_root=QUESTIONS):
    path = PROOF if arm == "before" else proof_root / arm
    source = BENCH if arm == "before" else book_root / arm
    marks = load(source / "judgments.json")
    if arm != "before":
        check_labels(marks)
    entries = load(dialog.TOPICS)
    sets = {
        name: scores.verify_capture(name, entries, marks, proof=path)
        for name in replay.NAMES
    }
    all_rows = [r for group in sets.values() for r in group]
    require(len(all_rows) == 185, "评测项数量改变")
    require(
        [r["prompt"] for r in sets["titles"]]
        == [
            r["prompt"]
            for r in scores.dataset("titles", proof=OUT.parent / "rag/control")["rows"]
        ],
        "标题变化",
    )
    stage = stage_for(arm, sets)
    ranking = {"per_topic": pool["per_topic"][stage]}
    ids = load(OUT / FILES[stage])["cases"]
    summary = {
        "retrieval": stage,
        "events": {
            "slots": len(all_rows),
            "sources": verify_sources(path, sets),
            "valid": sum(sum(row["checks"]) for row in all_rows),
            "ranking": sum(r["timings"].get("title_ranked", False) for r in all_rows),
            "stack_hints": [
                r["key"] for r in all_rows if r["timings"].get("stack_hint")
            ],
            "status": dict(
                Counter(row["event"] + "/" + row["code"] for row in all_rows)
            ),
            "generated": sum(
                scores.normal(row) and row["mode"] == "chat" for row in all_rows
            ),
            "extract": [
                r["key"]
                for r in all_rows
                if scores.normal(r) and r["mode"] == "extract"
            ],
            "aborted": [
                r["key"]
                for r in all_rows
                if not scores.normal(r) and r["code"] != "insufficient"
            ],
        },
        "facts": scores.facts(sets["facts"], marks["facts"], ranking),
        "latency": timing(sets["facts"]),
        "cases": {},
        "clean_cases": {},
    }
    for lang in scores.LANGS:
        mode = "chinese" if lang == "zh" else "facts"
        rows = [r for r in sets[mode] if r["key"].endswith("-" + lang + ".1")]
        for row in rows:
            key = row["key"].split("-")[0]
            require(
                row.get("ids") == ids[key]["pages"][lang],
                f"{arm} {key} {lang} 评测时检索页与判断池不同",
            )
        summary[lang] = scores.facts(rows, marks[mode], ranking)
        summary["cases"].update(choices(rows, marks[mode]))
        summary["clean_cases"].update(choices(rows, marks[mode], clean=True))
    for name in ("unknown", "titles", "context"):
        summary[name] = {"refs": scores.references(sets[name], marks[name])}
    summary["unknown"]["verdicts"] = dict(
        Counter(x["verdict"] for x in marks["unknown"].values())
    )
    summary["context"].update(scores.multiturn(sets["context"], marks["context"]))
    summary["subjects"] = {
        topic: scores.facts(
            [r for r in sets["facts"] if r["key"].startswith(topic)],
            marks["facts"],
            ranking,
        )
        for topic in "PGVLSD"
    }
    review = source / "reviewed.json"
    summary["code"] = scores.programs(sets["code"], proof=path, review=review)
    summary["code"].update(
        execution_details(sets["code"], load(path / "execution.json")["rows"])
    )
    summary["example"] = [
        {"key": r["key"], "chars": len(r["text"]), "code": r["code"]}
        for r in sets["example"]
    ]
    if arm != "before":
        live = load(path / "examples.json")
        require(
            live["capture"] == sha(path / "example.json")
            and live["review"] == sha(review),
            "Go 示例不匹配",
        )
        require(len(live["rows"]) == 2, "缺少原始追问测试")
        for row, sample in zip(sets["example"][1:], live["rows"], strict=True):
            require(row["key"] == sample["key"], "Go 示例顺序错误")
            if sample.get("sha"):
                require(
                    sha(proofs.reviewed(row, review=review)) == sample["sha"],
                    "Go 示例摘要不符",
                )
        summary["example_runs"] = live["rows"]
    return summary


def compare_arms(before, after):
    changes = {}
    for title, forms in [
        ("facts", ("mix", "en")),
        ("zh", ("zh",)),
        ("mix", ("mix",)),
        ("en", ("en",)),
    ]:
        questions = [
            [topic["key"] + "-" + form + ".1" for form in forms]
            for topic in load(dialog.TOPICS)
        ]
        all_keys = [key for group in questions for key in group]
        changes[title] = {}
        for name in ("cases", "clean_cases"):
            pairs = [
                tuple(
                    statistics.mean(run[name][k] for k in keys)
                    for run in (before, after)
                )
                for keys in questions
            ]
            data = paired(pairs)
            data["questions"] = switches(before[name], after[name], all_keys)
            if name == "cases":
                changes[title].update(data)
            else:
                changes[title]["without_minor"] = data
    return changes


def hint_effect(before, after):
    """区分真的收到提示的题和其余题，后者的变化不能归于这条指令。"""
    keys = before["cases"].keys()
    require(
        not before["events"]["stack_hints"] and keys == after["cases"].keys(),
        "标签对照两侧须同题且对照组无提示",
    )
    affected = keys & set(after["events"]["stack_hints"])
    return {
        scope: switches(before["cases"], after["cases"], sorted(subset))
        for scope, subset in [
            ("with_hint", affected),
            ("without_hint", keys - affected),
        ]
    }


def contrasts(runs):
    """单列同程序换模型、同模型换检索、关闭标签提示等组间差值。"""
    pairs = (
        ("same", "large"),
        ("guided", "think"),
        ("guided", "focused"),
        ("focused", "hinted"),
        ("default", "hinted"),
        ("guided", "hinted"),
        ("think", "reason"),
        ("hinted", "terse"),
        ("focused", "brief"),
        ("brief", "terse"),
        ("brief", "direct"),
        ("terse", "direct"),
        ("direct", "modern"),
        ("direct", "reason"),
        ("modern", "reason"),
        ("modern", "medium"),
        ("medium", "reason"),
        ("basic", "modern"),
        ("basic", "reason"),
    )
    return {
        f"{a}_to_{b}": compare_arms(runs[a], runs[b])
        for a, b in pairs
        if a in runs and b in runs
    }


def evaluate(arms):
    replayed = replay.verify(load(OUT / "before-replay.json"))
    require(replayed["unchanged"] == replayed["slots"] == 185, "不能复用原版内容标注")
    pool = pool_scores()
    models = {key: results(key, pool) for key in ["before", *arms]}
    fresh = load(OUT / "before-replay.json")
    models["before"]["latency"] = timing(
        replay.restore(
            scores.dataset("facts")["rows"],
            {
                k: v
                for k, v in fresh["facts"].items()
                if k not in {"at", "end", "file", "source"}
            },
        )
    )
    transfer = {}
    for stage in FILES:
        check = load(OUT / f"transfer-{stage}.json")
        require(
            check["sha"] == sha(TRANSFER) and check["documents"] == 2_086_416,
            "迁移测试数据变化",
        )
        require(
            [a["id"] for a in check["rows"]] == [b["id"] for b in load(TRANSFER)],
            "抽样目标变化",
        )
        metrics = transfer_metrics(check["rows"])
        require(metrics == check["results"], "迁移成绩与逐条记录不符")
        transfer[stage] = metrics
    known = scores.anchors("known-after", proof=OUT)
    previous = scores.dataset("known-after")["rows"]
    current = scores.dataset("known-after", proof=OUT)["rows"]
    identical = {
        form: sum(
            a[form] == b[form] and "order" in b[form]
            for a, b in zip(previous, current, strict=True)
        )
        for form in scores.FORMS
    }
    return {
        "baseline": replayed,
        "quality_controls": other_measures(),
        "known": known,
        "previous_known": scores.anchors("known-after"),
        "known_identical": identical,
        "transfer": transfer,
        "search": pool,
        "answers": models,
        "increments": contrasts(models),
        "stack_comparison": {
            f"{a}_to_{b}": hint_effect(models[a], models[b])
            for a, b in [("focused", "hinted"), ("brief", "terse")]
            if {a, b} <= models.keys()
        },
        "change": {arm: compare_arms(models["before"], models[arm]) for arm in arms},
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["sheet", "score", "verify"])
    parser.add_argument("arms", nargs="*")
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    if args.action == "verify" and not args.arms and args.output is None:
        # 历史入口改为复核 API 的原题、评分和列表，避免依赖已删除的本机回答。
        import subprocess

        api_scores = Path(__file__).resolve().parents[1] / "rag/rag_scores.py"
        subprocess.run([sys.executable, str(api_scores), "verify"], check=True)
        return
    if args.action == "sheet":
        if len(args.arms) != 1 or not args.output:
            parser.error("指定一组记录和新输出路径")
        save(args.output, make_sheet(OUT / args.arms[0]))
        return
    path = args.output or OUT / "scores.json"
    if not args.arms and args.action == "verify":
        args.arms = [k for k in load(path)["answers"] if k != "before"]
    if not args.arms or "before" in args.arms or len(set(args.arms)) != len(args.arms):
        parser.error("提供不重复的新版本名称")
    result = evaluate(args.arms)
    if args.action == "score":
        save(path, result)
    else:
        require(load(path) == result, "汇总与逐题证据不符")
    for name, run in result["answers"].items():
        print(name, "严格通过", run["facts"]["strict"], "中文", run["zh"]["strict"])


if __name__ == "__main__":
    main()
