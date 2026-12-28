"""用同一批含中文的请求测量并发时的首屏复现率、前五相关性与时延。"""

import argparse
import math
import time
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from compare import OUT, inventory, load, save, sha
from latency import TOPICS, cases, quantile, timed
from local import now
from pool_compare import LABELS, candidates
from scores import require

LEVELS = (1, 4, 12)
ROUNDS = ("first", "again", "third")


def planned():
    return [entry for entry in cases(load(TOPICS)) if entry[1] in ("zh", "mix")]


def references():
    labels = load(LABELS)["topics"]
    sets = candidates()
    for key, data in sets.items():
        extra = labels[key]
        require(extra["ids"] == data["unseen"], "判读池不匹配")
        data["grades"] = data["known"] | dict(
            zip(extra["ids"], extra["grades"], strict=True)
        )
    return sets


def judge(reference, lang, ids):
    # 根据完整的首屏辨别是否一致，不能从排名反推具体的超时或限流原因。
    require(len(ids) == len(set(ids)) <= 20, "重复或超长的排名")
    forms = reference["forms"]
    same = [k for k in ("after", "lexical") if ids == forms[k][lang]]
    path = "both" if len(same) == 2 else (same[0] if same else "other")
    grades = reference["grades"]
    require(set(ids[:5]) <= grades.keys(), "出现未标注帖子，需补判后重算")
    best = max((grades[k] for k in ids[:5]), default=0)
    return path, int(best > 0), int(best == 2)


def summarize(packet, sets, plan):
    seconds = packet["seconds"]
    require(math.isfinite(seconds) and seconds > 0, "无有效时长")
    rows = packet["rows"]
    require(
        [(r["key"], r["lang"]) for r in rows] == [(k, lang) for k, lang, _ in plan],
        "负载与题集不符",
    )
    pages = Counter()
    hit = direct = 0
    by_language = {}
    for row in rows:
        elapsed = row["ms"]
        require(math.isfinite(elapsed) and elapsed > 0, "耗时异常")
        require(("ids" in row) != ("error" in row), "响应缺失或冲突")
        lang = row["lang"]
        group = by_language.setdefault(lang, {"n": 0, "hit": 0, "direct": 0})
        group["n"] += 1
        if "error" in row:
            pages["error"] += 1
            continue
        path, relevant, strong = judge(sets[row["key"]], lang, row["ids"])
        pages[path] += 1
        hit += relevant
        direct += strong
        group["hit"] += relevant
        group["direct"] += strong
    return {
        "n": len(rows),
        "hit": hit,
        "direct": direct,
        "languages": by_language,
        "pages": dict(pages),
        "ok_qps": (len(rows) - pages["error"]) / seconds,
        "p50_ms": quantile([r["ms"] for r in rows], 0.5),
        "p95_ms": quantile([r["ms"] for r in rows], 0.95),
    }


def measure(case):
    key, lang, query = case
    row = {"key": key, "lang": lang}
    start = time.monotonic()
    try:
        row["ms"], row["ids"] = timed(query)
    except (OSError, RuntimeError, ValueError) as exc:
        row["ms"] = (time.monotonic() - start) * 1000
        row["error"] = type(exc).__name__
    return row


def run(workers, path):
    plan = planned()
    record = {
        **inventory(),
        "topics": sha(TOPICS),
        "workers": workers,
        "at": now(),
        "rounds": {},
    }
    for query in ("HTTP client timeout", "如何设置请求超时时间"):
        timed(query)
    with ThreadPoolExecutor(max_workers=workers) as pool:
        for name in ROUNDS:
            start = time.monotonic()
            rows = list(pool.map(measure, plan))
            record["rounds"][name] = {
                "seconds": time.monotonic() - start,
                "rows": rows,
            }
    record["end"] = now()
    save(path, record)
    refs = references()
    for name, packet in record["rounds"].items():
        print(workers, name, summarize(packet, refs, plan))


def verify_load():
    details = {}
    plan = planned()
    refs = references()
    for level in LEVELS:
        path = OUT / f"load-{level}.json"
        record = load(path)
        require(
            record["workers"] == level
            and record["documents"] == 2_086_416
            and record["vectors"] == 0
            and record["topics"] == sha(TOPICS)
            and tuple(record["rounds"]) == ROUNDS,
            "并发测量配置改变",
        )
        details[str(level)] = {
            name: summarize(group, refs, plan)
            for name, group in record["rounds"].items()
        }
    return details


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("workers", type=int, choices=LEVELS)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    run(args.workers, args.output)
