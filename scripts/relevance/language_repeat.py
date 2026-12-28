"""用同样的中英文请求再测一次，区分语言差别和同一请求的波动。"""

import argparse
from pathlib import Path
from statistics import mean

import language_pairs as study
from holdout import anonymous, uid
from language_pairs import DIR, RATINGS, load, save, sha, with_details
from pool_compare import paired
from scores import require, strict

CONDITIONS = (("zh_none", "en_none", 30), ("short", "archive", 14))
EXTRA = RATINGS.with_name("language-repeat.json")


def schedule():
    original = study.experiment()
    subset = {item["key"] for item in original if item["arm"] == "archive"}
    return [
        job
        for job in reversed(original)
        if job["arm"] in CONDITIONS[0][:2]
        or (job["key"] in subset and job["arm"] in CONDITIONS[1][:2])
    ]


def compare(first, second):
    keys = first[0].keys()
    require(all(arm.keys() == keys for arm in first + second), "两次比较的意图不一致")
    return {
        "first": paired([(first[0][k], first[1][k]) for k in keys]),
        "second": paired([(second[0][k], second[1][k]) for k in keys]),
        "mean": paired(
            [
                (mean((first[0][k], second[0][k])), mean((first[1][k], second[1][k])))
                for k in keys
            ]
        ),
    }


def fresh(rows, existing):
    return anonymous({"new": [row for row in rows if uid(row) not in existing]})


def score(first, second, existing, extra):
    info = first["profile"]
    require(
        info == second["profile"]
        and info["model"] == study.MODEL
        and info.get("server"),
        "两轮服务、模型或预算不符",
    )
    previous, rows = first["rows"], second["rows"]
    study.validate(previous)
    study.validate(rows, design=schedule())
    require(existing.keys() == {uid(r) for r in previous}, "首轮判读不符")
    require(extra.keys() == {uid(r) for r in rows} - existing.keys(), "只标注新正文")
    require(
        first["end"] <= rows[0]["at"] and rows[-1]["at"] <= second["end"],
        "时间顺序不符",
    )
    lookup = {r["request"]: r for r in previous}
    marks = existing | extra
    arms, changes = {}, {}
    for left, right, n in CONDITIONS:
        pairs = []
        for arm in (left, right):
            rerun = [r for r in rows if r["arm"] == arm]
            before = [lookup[r["request"]] for r in rerun]
            require(len(rerun) == n, "题数不符")
            record = {
                "first": with_details(before, existing),
                "second": with_details(rerun, marks),
                "identical": sum(
                    uid(a) == uid(b) for a, b in zip(before, rerun, strict=True)
                ),
                "changed": [
                    r["key"]
                    for r, q in zip(before, rerun, strict=True)
                    if strict(r, existing[uid(r)]) != strict(q, marks[uid(q)])
                ],
            }
            arms[arm] = record
            pairs.append(record)
        changes[f"{left}->{right}"] = compare(
            [p["first"]["cases"] for p in pairs], [p["second"]["cases"] for p in pairs]
        )
    return {
        "requests": len(rows),
        "errors": sum(r["code"] != "ok" for r in rows),
        "new": len(extra),
        "identical": sum(x["identical"] for x in arms.values()),
        "stable": len(rows) - sum(len(x["changed"]) for x in arms.values()),
        "arms": arms,
        "changes": changes,
    }


def additional(description, stem, ratings, design, evaluate):
    """补测都从同一份初测读取判读，只保存此前未见的答案。"""
    parser = argparse.ArgumentParser(description=description)
    parser.add_argument("action", choices=["capture", "blind", "score", "verify"])
    parser.add_argument("--root", type=Path, default=DIR)
    parser.add_argument("--previous", type=Path, default=DIR / "raw.json")
    parser.add_argument("--existing", type=Path, default=RATINGS)
    parser.add_argument("--extra", type=Path, default=ratings)
    parser.add_argument("--profile", type=Path)
    parser.add_argument("--work", type=Path)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    dest = args.root / f"{stem}.json"
    if args.action == "capture":
        if not (args.work and args.profile):
            parser.error("指定复测过程目录和模型配置记录")
        study.capture(args.work, dest, args.profile, design=design())
        return
    again, existing = load(dest), load(args.existing)
    if args.action == "blind":
        if not args.output:
            parser.error("匿名判读材料需要新路径")
        study.validate(again["rows"], design=design())
        save(args.output, fresh(again["rows"], existing))
        return
    result = evaluate(load(args.previous), again, existing, load(args.extra))
    result["inputs"] = [
        sha(path) for path in (args.previous, dest, args.existing, args.extra)
    ]
    path = args.output or args.root / f"{stem}-scores.json"
    if args.action == "score":
        save(path, result)
    else:
        require(load(path) == result, "复测数据与统计不符")
    return result


def main():
    result = additional(__doc__, "repeat", EXTRA, schedule, score)
    if result is None:
        return
    print(
        "请求数、正文一致、通过与否一致",
        result["requests"],
        result["identical"],
        result["stable"],
    )
    for name, info in result["changes"].items():
        print(name, info["mean"])


if __name__ == "__main__":
    main()
