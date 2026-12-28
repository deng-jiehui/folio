"""同一个 IVFSQ 索引上改变搜索桶数，复核精确近邻覆盖与单路搜索计时。"""

import argparse
import json
import math
import random
import sys
import time
from pathlib import Path
from statistics import median

WIDTHS = (48, 96, 192, 384)
ROOT = Path(__file__).resolve().parents[2]


def overlap(exact, actual):
    if (
        len(set(exact)) != 20
        or len(exact) != 20
        or len(set(actual)) != 64
        or len(actual) != 64
        or min(actual) < 0
        or min(exact) < 0
    ):
        raise ValueError("近邻结果缺失、重复或越界")
    return len(set(exact) & set(actual)), exact[0] in actual


def summary(data):
    result = {}
    for k in WIDTHS:
        rows = [r for r in data["rows"] if r["probes"] == k]
        times = sorted(median(r["ms"]) for r in rows)
        result[str(k)] = {
            "n": len(rows),
            "coverage": sum(r["overlap"] for r in rows) / (20 * len(rows)),
            "first": sum(r["first"] for r in rows),
            "median": median(times),
            "p95": times[math.ceil(0.95 * len(times)) - 1],
        }
    return result


def measure(index, model, reference):
    import faiss

    sys.path.insert(0, str(ROOT / "scripts/tech-community"))
    from multilingual import Encoder, sha256, verify
    from title_index import INDEX

    expected = json.loads(reference.read_text("utf-8"))
    verify(index / INDEX, expected["index_sha"])
    topics = ROOT / "bench/assessment/topics.json"
    blogs = ROOT / "bench/blog/recent.json"
    verify(topics, expected["topics"])
    verify(blogs, expected["blogs"])
    texts = {
        (r["key"], lang): s
        for r in json.loads(topics.read_text("utf8"))
        for lang, s in r["queries"].items()
    }
    texts.update(
        {
            (r["key"], "blog-" + r["site"]): r["question"]
            for r in json.loads(blogs.read_text("utf8"))
        }
    )
    encoder = Encoder(model, 4)
    faiss.omp_set_num_threads(1)
    fa = faiss.read_index(str(index / INDEX))
    rng = random.Random(20261227)
    if fa.ntotal != expected["count"] or fa.nprobe != 96 or len(texts) != 126:
        raise ValueError("参数或题量变化")
    records = []
    for row in expected["rows"]:
        q = encoder.encode([texts[row["key"], row["lang"]]], query=True)
        observed = {}
        for repeat in range(3):
            order = list(WIDTHS)
            rng.shuffle(order)
            for width in order:
                params = faiss.SearchParametersIVF(nprobe=width)
                start = time.perf_counter_ns()
                _, hits = fa.search(q, 64, params=params)
                duration = round((time.perf_counter_ns() - start) / 1e6, 4)
                results = hits[0].tolist()
                matches, has_top = overlap(row["exact"], results)
                if width == 96 and row["approx"] != results:
                    raise ValueError("默认近邻不能复现")
                if not repeat:
                    observed[width] = {
                        "key": row["key"],
                        "lang": row["lang"],
                        "probes": width,
                        "overlap": matches,
                        "first": has_top,
                        "ms": [],
                        "hits": results,
                    }
                elif results != observed[width]["hits"]:
                    raise ValueError("同一参数重复搜索结果不一致")
                observed[width]["ms"].append(duration)
        records.extend(observed[k] for k in WIDTHS)
    return {"source": sha256(reference), "rows": records}


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    for arg in ("index", "model", "ann", "out"):
        cli.add_argument("--" + arg, type=Path, required=True)
    args = cli.parse_args()
    data = measure(args.index, args.model, args.ann)
    data["summary"] = summary(data)
    with args.out.open("x", encoding="utf8", newline="\n") as out:
        json.dump(data, out, ensure_ascii=False, separators=(",", ":"))
    print(data["summary"])
