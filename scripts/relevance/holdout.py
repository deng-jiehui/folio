"""只对预留的中文问题做一次外推检查。正文匿名判读，测量记录和分数分开保存。"""

import argparse
import json
import re
from pathlib import Path

from compare import OUT, QUESTIONS, inventory, load, save, sha
from dialog import paced_start, turn
from local import now
from pool_compare import paired
from scores import require, strict

SHEET = QUESTIONS / "holdout.json"
FROZEN = "e7199f0e8340e9bc80680b9d25c8783afedda5df5d5a900711400b865848ea95"
FIELDS = ("key", "event", "code", "mode", "text")


def prompts():
    require(sha(SHEET) == FROZEN, "补充问答清单发生改变")
    return load(SHEET)


def capture(path, binary, model, *, observed=None):
    questions = prompts()
    require(not path.exists(), "不得覆盖历史记录")
    data = {
        **inventory(),
        "questions": FROZEN,
        "model": model,
        "binary": sha(binary),
        "rows": [],
    }
    last = None
    for item in questions:
        last = paced_start(last, 0.65)
        try:
            response, _ = turn(item["prompt"])
        except (OSError, RuntimeError, ValueError) as exc:
            response = {"event": "failure", "code": type(exc).__name__, "text": ""}
        # 本项只评价生成正文。保留来源核验数量，不保存续答凭证、引用原文及帖子作者。
        data["rows"].append(
            {
                "key": item["key"],
                "prompt": item["prompt"],
                "event": response["event"],
                "code": response["code"],
                "mode": response.get("mode", ""),
                "text": response["text"],
                "timings": response.get("timings", {}),
                "ids": response.get("ids", []),
                "sources": len(response.get("sources", [])),
                "checked": sum(response.get("checks", [])),
            }
        )
        if observed is not None:
            observed(data["rows"][-1])
        print(item["key"], response["code"], flush=True)
    data["end"] = now()
    require(data["binary"] == sha(binary), "采集中途更换了应用")
    save(path, data)


def visible(row):
    return {key: row[key] for key in FIELDS}


def uid(row):
    return sha(json.dumps(visible(row), sort_keys=True, ensure_ascii=False))


def anonymous(batches):
    by_key = {}
    for entries in batches.values():
        for row in entries:
            by_key.setdefault(row["key"], {})[uid(row)] = visible(row)
    return {key: dict(sorted(values.items())) for key, values in sorted(by_key.items())}


def summary(rows, marks):
    cases = {}
    points = 0
    for row in rows:
        mark = marks.get(uid(row), {})
        require(
            re.fullmatch(r"[+x-]{2}", mark.get("facts", ""))
            and mark.get("issue") in {"ok", "minor", "false", "missing", "incomplete"}
            and mark.get("why", "").strip(),
            "正文尚未判读",
        )
        key = row["key"]
        require(key not in cases, "题目重复")
        points += mark["facts"].count("+")
        cases[key] = int(strict(row, mark))
    return {
        "n": len(rows),
        "passed": sum(cases.values()),
        "points": points,
        "cases": cases,
    }


def same_profile(main, extra):
    require(
        all(main.get(k) and main[k] == extra.get(k) for k in ("binary", "model")),
        "独立题与原题复测的运行程序或生成模型不同",
    )


def batches(root, arms):
    expected = [(q["key"], q["prompt"]) for q in prompts()]
    require(arms[0] == "before" and len(set(arms)) == len(arms) >= 2, "基线缺失或重复")
    result = {}
    ledger = root.parent / "iterations.json"
    runs = load(ledger)["runs"] if ledger.is_file() else None
    for name in arms:
        require(re.fullmatch("[a-z0-9_-]+", name), "组名错误")
        item = load(root / f"{name}.json")
        if runs is not None:
            same_profile(runs.get(name, {}), item)
        require(
            item["documents"] == 2_086_416
            and item["questions"] == FROZEN
            and item["vectors"] == 0
            and [(r["key"], r["prompt"]) for r in item["rows"]] == expected,
            "补充题未在原库按顺序完整采集",
        )
        result[name] = item["rows"]
    return result


def evaluate(root, arms, ratings):
    entries = batches(root, arms)
    sheet = load(ratings)
    expected = {uid(r) for group in entries.values() for r in group}
    require(expected == sheet.keys(), "判读和去重后的正文集合不同")
    scores = {k: summary(rows, sheet) for k, rows in entries.items()}
    baseline = scores["before"]["cases"]
    return {
        "questions": FROZEN,
        "marks": sha(ratings),
        "recordings": {name: sha(root / f"{name}.json") for name in arms},
        "distinct": len(expected),
        "answers": scores,
        "change": {
            k: paired([(baseline[i], v["cases"][i]) for i in baseline])
            for k, v in scores.items()
            if k != "before"
        },
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["capture", "blind", "score", "verify"])
    parser.add_argument("arms", nargs="*")
    parser.add_argument("--root", type=Path, default=OUT / "holdout")
    parser.add_argument("--binary", type=Path)
    parser.add_argument("--model")
    parser.add_argument("--output", type=Path)
    parser.add_argument(
        "--ratings", type=Path, default=QUESTIONS / "holdout-marks.json"
    )
    args = parser.parse_args()
    if args.action == "capture":
        if not (args.output and args.binary and args.model):
            parser.error("指定当前实验站程序、模型名及新输出路径")
        capture(args.output, args.binary, args.model)
        return
    path = args.output or args.root / "scores.json"
    if args.action == "blind":
        if not args.output:
            parser.error("需要新路径保存匿名正文")
        save(path, anonymous(batches(args.root, args.arms)))
        return
    arms = args.arms or list(load(path)["recordings"])
    result = evaluate(args.root, arms, args.ratings)
    if args.action == "score":
        save(path, result)
    else:
        require(result == load(path), "预留中文题得分不符")
    for name, data in result["answers"].items():
        print(name, data["passed"], "/", data["n"])


if __name__ == "__main__":
    main()
