"""追加不同标题压力批次。交替先后顺序，使用与主分析不重叠的题目。"""

import argparse
from pathlib import Path

from blog_build import servers
from blog_cases import ARMS, BOOK
from blog_http import search
from blog_metrics import distribution, resample
from rank_experiment import (
    LEVELS,
    TRIALS,
    checked_directory,
    difference,
    long_tail,
    workload,
)
from runtime import load, require, sha, volume

# isort: split
from local import save

BATCHES = 8
LEVEL = 40


def identifiers(block):
    return [r["key"] for r in block["rows"]]


def stats(groups):
    rows = [r for block in groups for r in block["rows"]]
    seconds = sum(g["seconds"] for g in groups)
    errors = sum("error" in r for r in rows)
    return {
        "n": len(rows),
        "errors": errors,
        "p95_ms": distribution([r["ms"] for r in rows])["p95"],
        "seconds": round(seconds, 6),
        "rps": round((len(rows) - errors) / seconds, 3),
        "hit5": sum(0 < r["rank"] <= 5 for r in rows),
        "fast5": sum(0 < r["rank"] <= 5 and r["ms"] <= 500 for r in rows),
        "cn": sum(r["cn"] for r in rows),
        "ranked": sum(r["ranked"] for r in rows if r["cn"]),
    }


def main_ids(main):
    original = []
    for n in LEVELS:
        original.extend(identifiers(load(main / f"unique-{n}-before.json")))
    require(len(set(original)) == len(LEVELS) * TRIALS, "主分析标题有重复")
    return original


def summarize(folder, main):
    info = load(folder / "run.json")
    station = load(main / "run.json")
    end = load(folder / "complete.json")
    require(
        info["build"] == station["build"]
        and info["protocol"] == station["protocol"]
        and end["plan"] == sha(BOOK / "REPEAT.md")
        and all(
            value == station["data"][k] == end["data"][k]
            for k, value in info["data"].items()
            if k != "at"
        ),
        "复测程序或数据不符",
    )
    seen = set(main_ids(main))
    blocks = {arm: [] for arm in ARMS}
    batches = []
    for n in range(BATCHES):
        pair = {}
        order = ARMS if n % 2 == 0 else ARMS[::-1]
        for arm in order:
            block = load(folder / f"pair-{n}-{arm}.json")
            require(
                block["seconds"] > 0
                and 0 < block["peak"] <= block["concurrency"] == LEVEL
                and block["es"]
                == difference(block["start_counters"], block["end_counters"])
                and sum(r["cn"] for r in block["rows"]) == TRIALS // 2,
                "批次计时、计数或并发有误",
            )
            blocks[arm].append(block)
            pair[arm] = stats([block])
        left, right = [blocks[a][-1] for a in order]
        ids = identifiers(left)
        require(
            left["start"] < right["start"]
            and len(ids) == len(set(ids) - seen) == TRIALS
            and ids == identifiers(right)
            and [r["cn"] for r in left["rows"]] == [r["cn"] for r in right["rows"]],
            "题目重复或两版题序不一致",
        )
        seen.update(ids)
        batches.append(pair)
    effects = {}
    for field in ("rps", "p95_ms", "fast5", "ranked"):
        pairs = [
            (i, x["before"][field], x["after"][field]) for i, x in enumerate(batches)
        ]
        effects[field] = resample([pairs])
    return {
        "batches": batches,
        "pooled": {arm: stats(blocks[arm]) for arm in ARMS},
        "paired_means": effects,
    }


def collect(args):
    info = checked_directory(args)
    original = main_ids(args.main)
    tasks = long_tail(args.source, len(original) + BATCHES * TRIALS)
    require([t[0] for t in tasks[: len(original)]] == original, "主分析取样有变")
    tasks = tasks[len(original) :]
    plan = sha(BOOK / "REPEAT.md")
    with servers(args.build) as routes:
        for port in routes.values():
            for query in ("HTTP client timeout", "如何设置请求超时时间"):
                search(port, query)
        for n in range(BATCHES):
            batch = tasks[n * TRIALS : (n + 1) * TRIALS]
            for arm in ARMS if n % 2 == 0 else ARMS[::-1]:
                block = workload(routes[arm], batch, LEVEL)
                save(args.out / f"pair-{n}-{arm}.json", block)
                print(n, arm, stats([block]), flush=True)
    final = volume(args.index, args.source.with_suffix(".jsonl.meta.json"))
    require(
        all(v == final[k] for k, v in info.items() if k != "at"), "采样期间语料有变"
    )
    save(args.out / "complete.json", {"data": final, "plan": plan})


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("action", choices=["run", "verify"])
    for name in ("main", "out", "source", "build", "index"):
        cli.add_argument("--" + name, required=name in {"main", "out"}, type=Path)
    args = cli.parse_args()
    result = args.out / "summary.json"
    if args.action == "run":
        if not (args.source and args.build and args.index):
            cli.error("采样时须提供语料、程序及索引")
        collect(args)
        save(result, summarize(args.out, args.main))
    check = summarize(args.out, args.main)
    require(check == load(result), "追加分析不一致")
    print(check["pooled"])


if __name__ == "__main__":
    main()
