"""复查指定文章的引用。所有评分用旧答卷，禁止调用模型。"""

import argparse
import json
from pathlib import Path

from blog_cases import OUT, cases
from blog_metrics import distribution
from rate import answer_uid, passage_uid
from runtime import load, require, sha

# isort: split
from local import save
from rag_trace import agree, digest, validate

FOLDER = OUT.parent / "blog-citations"
STAGES = {
    "rank": ("blog-final", "after"),
    "repeat": ("blog-focus", "before"),
    "focus": ("blog-focus", "after"),
}


def submitted():
    return {q.key: q for q in cases() if q.specific}


def runs():
    for name, (root, arm) in STAGES.items():
        path = OUT.parent / root / "rag"
        records = load(path / "answers.json")["rows"]
        topics = submitted()
        by_key = {
            r["key"]: r for r in records if r["arm"] == arm and r["key"] in topics
        }
        require(set(by_key) == set(topics), "缺少文章特定问题")
        yield name, by_key, load(path / "ratings.json")


def prepare(blocks, out):
    questions = {q.key: q.question for q in cases()}
    catalog = load(FOLDER / "materials.json")
    with blocks.open("rb") as src:
        posts = {x["post_id"]: x for x in map(json.loads, src)}
    rows = []
    for name, records, _ in runs():
        for key, r in records.items():
            parts = []
            for ref in catalog[key]:
                post = posts[ref["post_id"]]
                block = next(b for b in post["blocks"] if b["anchor"] == ref["anchor"])
                require(
                    ref["revision"] == post["revision"]
                    and ref["heading"] == block.get("heading", "")
                    and ref["sha"] == sha(block["text"]),
                    "段落、修订或摘要不相同",
                )
                parts.append({**ref, "quote": block["text"]})
            validate(parts)
            require(
                digest(parts) == r["timings"]["archive_digest"],
                "与生成时的实际选段不符",
            )
            chosen = []
            for x in r["refs"]:
                excerpt = next(p for p in parts if same(p, x))
                chosen.append(excerpt)
            agree({"sources": chosen, "timings": r["timings"]}, parts)
            rows.append(
                {
                    "key": key,
                    "run": name,
                    "digest": digest(parts),
                    "reply": r["text"],
                    "parts": parts,
                }
            )
    save(out, {"questions": questions, "rows": rows})


def same(p, x):
    return x["post"] == p["post_id"] and all(
        x[k] == p[k] for k in ("revision", "anchor", "sha")
    )


def take(item, material, old):
    left, right = item["refs"]
    require(
        old["timings"]["archive_digest"] == item["digest"]
        and len(left) == len(old["refs"])
        and all(
            ref["ok"]
            and all(new[k] == ref[k] for k in ("post", "revision", "anchor", "sha"))
            for new, ref in zip(left, old["refs"], strict=True)
        ),
        "旧选择未能精确还原",
    )
    parts = []
    for v in right:
        matches = [p for p in material if same(p, v) and p["group"] == v["group"]]
        require(len(matches) == 1, "新增原句不在原输入中")
        parts.append(matches[0])
    require(
        0 <= len(parts) <= 2
        and len({(p["post_id"], p["revision"], p["heading"]) for p in parts}) <= 1
        and [x for x in material if x in parts] == parts,
        "新增原句超量、乱序或跨版本",
    )
    return left, right


def inspect(path):
    batch = load(path)
    keys = submitted()
    require(batch["enabled"] == sorted(keys), "适用范围变化")
    catalog = load(FOLDER / "materials.json")
    tasks = {(r["run"], r["key"]): r for r in batch["rows"]}
    require(
        len(tasks) == len(batch["rows"]) == len(keys) * len(STAGES),
        "回放不完整",
    )
    for name, records, ratings in runs():
        for key, answer in records.items():
            task = tasks[name, key]
            a, b = take(task, catalog[key], answer)
            require(
                ratings["answers"][answer_uid(answer)]["mark"] == "11",
                "需要按实际回答覆盖的要点另行核对",
            )
            yield name, keys[key], a, b, ratings, task["ns"]


def comparison(path, marks):
    output = {}
    unique = set()
    timings = ([], [])
    for name, q, old, new, ratings, samples in inspect(path):
        status = output.setdefault(name, {})
        pair = []
        for side, refs in enumerate((old, new)):
            valid = support = 0
            for ref in refs:
                uid = passage_uid(q, ref)
                unique.add(uid)
                bits = marks[uid]
                require(bits in {"00", "01", "10", "11"}, "评分掩码错误")
                if uid in ratings["snippets"]:
                    require(bits == ratings["snippets"][uid], "既有标注改变")
                valid += "1" in bits
                support |= int(bits, 2)
            require(len(samples[side]) == 40, "微测数量变化")
            timings[side].extend(t / 1000 for t in samples[side])
            pair.append(
                {
                    "anchors": [x["anchor"] for x in refs],
                    "useful": valid,
                    "facts": support.bit_count(),
                }
            )
        status[q.key] = pair
    require(unique == marks.keys(), "判读多余或缺失")
    return {
        "rows": output,
        "us": [distribution(times) for times in timings],
        "input": sha(FOLDER / "materials.json"),
        "source": sha(path),
        "labels": sha(FOLDER / "marks.json"),
    }


def batch_times():
    single = load(FOLDER / "run.json")
    bulk = load(FOLDER / "batches.json")
    count = bulk["iterations"]
    require(
        count == 32 and single["enabled"] == bulk["enabled"],
        "批次重复次数或适用范围有变",
    )
    samples = ([], [])
    for a, b in zip(single["rows"], bulk["rows"], strict=True):
        require(
            all(a[k] == b[k] for k in ("refs", "run", "key", "digest")),
            "不同批次选择有变化",
        )
        for i, times in enumerate(b["ns"]):
            require(len(times) == 40 and min(times) > 0, "批次计时缺失")
            samples[i].extend(n / count / 1000 for n in times)
    return {
        "attempts": count,
        "zero_timers": [
            sum(x == 0 for r in single["rows"] for x in r["ns"][i]) for i in (0, 1)
        ],
        "mean_us": [distribution(series) for series in samples],
        "source": sha(FOLDER / "batches.json"),
    }


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("action", choices=("prepare", "compute", "verify"))
    cli.add_argument("--blocks", type=Path)
    cli.add_argument("--out", type=Path)
    args = cli.parse_args()
    if args.action == "prepare":
        if not args.blocks or not args.out:
            cli.error("需提供本地段落文件及空白输出路径")
        prepare(args.blocks, args.out)
    else:
        result = comparison(FOLDER / "run.json", load(FOLDER / "marks.json"))
        dest = FOLDER / "summary.json"
        if args.action == "compute":
            save(dest, result)
        require(load(dest) == result, "原文复核统计发生改变")
        stats = batch_times()
        summary = FOLDER / "batch-summary.json"
        if args.action == "compute":
            save(summary, stats)
        require(load(summary) == stats, "批量选句计时不符")
        print("已核对 15 份回答的原文位置、判读和批均计时", stats["mean_us"])
