"""串行对照首查与立即复查的端到端耗时。运行前重启 API，并暂停建库。"""

import argparse
import math
import random
import time
from pathlib import Path

from compare import BENCH, inventory, load, save, search, sha

TOPICS = BENCH / "topics.json"


def cases(topics):
    result = [
        (topic["key"], lang, query)
        for topic in topics
        for lang, query in topic["queries"].items()
    ]
    random.Random(20261227).shuffle(result)
    return result


def quantile(values, probability):
    ordered = sorted(values)
    if not ordered or not 0 < probability <= 1:
        raise ValueError("空样本或分位数越界")
    return ordered[math.ceil(len(ordered) * probability) - 1]


def summary(rows):
    result = {}
    for lang in ("zh", "mix", "en", "all"):
        selected = [row for row in rows if lang == "all" or row["lang"] == lang]
        result[lang] = {
            "n": len(selected),
            "changed": sum(not row["equal"] for row in selected),
            **{
                stage: {
                    f"p{p}": quantile([row[stage] for row in selected], p / 100)
                    for p in (50, 95, 100)
                }
                for stage in ("first", "repeat")
            },
        }
    return result


def timed(query):
    start = time.perf_counter_ns()
    results = search(query)
    elapsed = (time.perf_counter_ns() - start) / 1e6
    return round(elapsed, 3), [row["id"] for row in results["items"]]


def sample(path):
    info = inventory()
    # 各路径先跑非题集的探活查询。未清空 ES 和操作系统页缓存。
    for q in ("HTTP client timeout", "如何设置请求超时时间"):
        search(q)
    rows = []
    for key, lang, query in cases(load(TOPICS)):
        first, ids = timed(query)
        repeat, again = timed(query)
        rows.append(
            {
                "key": key,
                "lang": lang,
                "first": first,
                "repeat": repeat,
                "equal": ids == again,
                "page": sha(",".join(ids)),
                "second_page": sha(",".join(again)),
            }
        )
    result = summary(rows)
    save(path, {**info, "topics": sha(TOPICS), "summary": result, "rows": rows})
    print(result)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("path", type=Path)
    args = parser.parse_args()
    sample(args.path)


if __name__ == "__main__":
    main()
