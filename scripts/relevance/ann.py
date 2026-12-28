"""同一组查询向量比较全库精确内积和在线近似索引，结果不代表业务相关性。"""

import argparse
import json
import sys
from pathlib import Path
from statistics import mean

import numpy as np


def exact(samples, queries, k, block=16384):
    if not 0 < k <= len(samples) or block <= 0:
        raise ValueError("近邻数量或分块大小无效")
    values = np.empty((len(queries), 0), dtype="float32")
    ids = np.empty((len(queries), 0), dtype="int64")
    for offset in range(0, len(samples), block):
        shard = samples[offset : offset + block]
        part = queries @ shard.T
        # 每个分块只保留 k 个。相同浮点分数下，优先取快照行号小的结果。
        limit = min(k, len(shard))
        best = np.argsort(-part, axis=1, kind="stable")[:, :limit]
        order = np.hstack([ids, best + offset])
        merged = np.hstack([values, np.take_along_axis(part, best, axis=1)])
        keep = np.argsort(-merged, axis=1, kind="stable")[:, :k]
        ids = np.take_along_axis(order, keep, axis=1)
        values = np.take_along_axis(merged, keep, axis=1)
    return ids


def compare(index, model, path, threads, blogs=None):
    import faiss

    root = Path(__file__).resolve().parents[2]
    sys.path.insert(0, str(root / "scripts/tech-community"))
    from build_titles import save
    from multilingual import DIM, Encoder, sha256, verify
    from title_index import INDEX, NEIGHBORS

    faiss.omp_set_num_threads(threads)
    config = json.loads((index / "ready.json").read_text("utf-8"))
    verify(index / INDEX, config["index_sha"])
    fa = faiss.read_index(str(index / INDEX))
    count = config["count"]
    if fa.ntotal != count or count < NEIGHBORS or fa.d != DIM:
        raise ValueError("在线索引和向量数量不符或样本不足")
    matrix = np.memmap(index / "vectors.f32", mode="r", dtype="<f4", shape=(count, DIM))
    topics = root / "bench/assessment/topics.json"
    cases = [
        (item["key"], lang, query)
        for item in json.loads(topics.read_text("utf-8"))
        for lang, query in item["queries"].items()
    ]
    if blogs is not None:
        cases.extend(
            (b["key"], "blog-" + b["site"], b["question"])
            for b in json.loads(blogs.read_text("utf-8"))
        )
    encoder = Encoder(model, threads)
    queries = np.vstack([encoder.encode([q], query=True) for _, _, q in cases])
    truth = exact(matrix, queries, 20)
    hits = np.vstack([fa.search(q[None, :], NEIGHBORS)[1] for q in queries])
    rows = []
    for (key, lang, _), expect, found in zip(cases, truth, hits, strict=True):
        if min(found) < 0 or len(set(found)) != NEIGHBORS:
            raise ValueError("近似检索结果异常")
        rows.append(
            {
                "key": key,
                "lang": lang,
                "exact": expect.tolist(),
                "approx": found.tolist(),
            }
        )
    report = {}
    groups = ["zh", "mix", "en", "all"]
    if blogs is not None:
        groups.extend(["blog-cn", "blog-dev"])
    for lang in groups:
        subset = [row for row in rows if lang == "all" or row["lang"] == lang]
        report[lang] = {
            str(k): mean(
                len(set(row["exact"]) & set(row["approx"][:k])) / 20 for row in subset
            )
            for k in (20, NEIGHBORS)
        }
    save(
        path,
        {
            "topics": sha256(topics),
            **({"blogs": sha256(blogs)} if blogs else {}),
            "index_sha": config["index_sha"],
            "count": count,
            "probes": config["probes"],
            "coverage": report,
            "rows": rows,
        },
    )
    print(report)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--index", required=True, type=Path)
    parser.add_argument("--model", required=True, type=Path)
    parser.add_argument("--threads", type=int, default=4)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--blogs", type=Path, help="额外加入冻结的新博客题")
    args = parser.parse_args()
    compare(args.index, args.model, args.out, args.threads, args.blogs)


if __name__ == "__main__":
    main()
