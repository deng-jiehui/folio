"""两次问答的逐题一致性和引用回查。"""

import argparse
from collections import Counter
from pathlib import Path

from local import PROOF, load, save, sha
from scores import dataset, normal, require
from snapshot import digest

NAMES = ("facts", "chinese", "titles", "context", "unknown", "code", "example")
DYNAMIC = {"at", "timings"}


def content(row):
    return {key: v for key, v in row.items() if key not in DYNAMIC}


def summary(before, after):
    pairs = list(zip(before, after, strict=True))
    return {
        "slots": len(pairs),
        "unchanged": sum(content(a) == content(b) for a, b in pairs),
        "identical_nonempty_text": sum(
            bool(b["text"]) and a["text"] == b["text"] for a, b in pairs
        ),
        "same_citations": sum(
            all(a.get(k) == b.get(k) for k in ("sources", "checks", "paragraphs"))
            for a, b in pairs
        ),
        "same_lists": sum("ids" in a and a["ids"] == b.get("ids") for a, b in pairs),
        "lists": sum("ids" in b for b in after),
        "normal": sum(normal(b) for b in after),
        "refs": sum(len(b["sources"]) for b in after),
        "checked": sum(sum(b["checks"]) for b in after),
        "model_calls": sum(b["timings"].get("model_calls", 0) for b in after),
        "vector": sum(b["timings"].get("vector", False) for b in after),
        "status": dict(Counter(b["event"] + "/" + b["code"] for b in after)),
        "changes": [b["key"] for a, b in pairs if content(a) != content(b)],
    }


def pack(before, after):
    require(len(before) == len({a["key"] for a in before}), "题号重复")
    records = []
    for a, b in zip(before, after, strict=True):
        require(all(a[k] == b[k] for k in ("key", "prompt")), "题号或题目不符")
        record = {
            "key": b["key"],
            "at": b["at"],
            "timings": b["timings"],
            "sha": digest(b),
        }
        if content(a) != content(b):
            record["changed"] = content(b)
        records.append(record)
    return {
        "prior": digest(before),
        "sha": digest(after),
        "rows": records,
        "summary": summary(before, after),
    }


def restore(before, packed):
    require(digest(before) == packed["prior"], "旧结果发生变化")
    after = []
    for original, row in zip(before, packed["rows"], strict=True):
        base = row.get("changed", content(original))
        item = {**base, "at": row["at"], "timings": row["timings"]}
        require(
            row["key"] == item["key"] and digest(item) == row["sha"], "复测摘要不一致"
        )
        after.append(item)
    require(pack(before, after) == packed, "复测文件与统计不符")
    return after


def review(capture, name):
    original = dataset(name)
    for key in ("documents", "vectors", "mode", "questions"):
        require(original[key] == capture[key], "复测题集或库发生变化")
    require(original["end"] < capture["at"] <= capture["end"], "复测时间异常")
    payload = pack(original["rows"], capture["rows"])
    return {
        **payload,
        "at": capture["at"],
        "end": capture["end"],
        "file": sha(PROOF / (name + ".json")),
        "source": capture["questions"],
    }


def verify(record):
    require(set(record) == set(NAMES), "缺少复测组")
    first, second = [], []
    for name, row in record.items():
        metadata = {"at", "end", "file", "source"}
        base = dataset(name)
        prior = base["rows"]
        new = restore(prior, {k: v for k, v in row.items() if k not in metadata})
        rebuilt = {**base, "at": row["at"], "end": row["end"], "rows": new}
        require(review(rebuilt, name) == row, "复测元数据不符")
        first.extend(prior)
        second.extend(new)
    return summary(first, second)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--captures", type=Path)
    cli.add_argument("--out", type=Path, default=PROOF / "replay.json")
    args = cli.parse_args()
    if args.captures:
        result = {
            key: review(load(args.captures / key / "result.json"), key) for key in NAMES
        }
        print(verify(result))
        save(args.out, result)
    else:
        print(verify(load(args.out)))
