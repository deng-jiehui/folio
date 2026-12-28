"""离线复核博客净字节、两版程序与每个问答、排名、置信区间。无需访问生成服务。"""

import argparse
from pathlib import Path
from statistics import median

from blog_cases import ARMS, FROZEN, OUT, check_freeze
from blog_metrics import distribution
from capacity import sensitivity, verify_probes
from diagnose import stats as diagnosis
from pool_eval import score as pool_score
from runtime import BASE, BEFORE, MAX_WORKERS, MODEL, load, require, sha
from summary_metrics import (
    answers,
    check_data,
    fingerprints,
    known_metrics,
    pressure,
    search_metrics,
)

# isort: split
from blog_replay import verify as verify_replay
from local import save
from prior import API_RELEASE, BLOG_DELTA, BLOG_STAGE, recover_version
from rag_build import version
from repeat import summarize as summarize_repeat
from runtime import ROOT


def latency(folder):
    info = {}
    for label in ("base5", "list1", "list2", "list3"):
        rows = load(folder / label / "latency.json")["rows"]
        require(
            len(rows) == 90 and len({r["key"] + "-" + r["lang"] for r in rows}) == 90,
            "预试题目不符",
        )
        transfer = load(folder / label / "transfer.json")
        from compare import transfer_metrics

        require(
            transfer_metrics(transfer["rows"]) == transfer["results"],
            "改写找帖复算不符",
        )
        info[label] = {
            "n": len(rows),
            "first": distribution([r["first"] for r in rows]),
            "repeat": distribution([r["repeat"] for r in rows]),
            "changed": sum(not r["equal"] for r in rows),
            "transfer": transfer["results"],
        }
    first, second = (
        [
            (r["key"], r["lang"], r["page"])
            for r in load(folder / label / "latency.json")["rows"]
        ]
        + [
            (r["id"], r["items"])
            for r in load(folder / label / "transfer.json")["rows"]
        ]
        for label in ("list1", "list2")
    )
    info["same"] = sum(a == b for a, b in zip(first, second, strict=True))
    return info


def effort(root):
    trial = load(root / "effort.json")
    require(
        trial["model"] == MODEL
        and trial["origin_sha"] == load(BASE / "runtime.json")["origin_sha"],
        "预试模型有变化",
    )
    groups = {}
    for arm in ("default", "low", "none"):
        rows = [r for r in trial["rows"] if r["effort"] == arm]
        require(
            sorted(r["task"] for r in rows) == list(range(12))
            and all(
                r["ok"] and r["status"] == 200 and r.get("model_match") for r in rows
            ),
            "API 参数预试记录不完整",
        )
        groups[arm] = {
            key: round(median(x[key] for x in rows), 3)
            for key in (
                "headers_ms",
                "token_ms",
                "sentence_ms",
                "line_ms",
                "total_ms",
                "completion_tokens",
            )
        }
    return groups


def verify_station(root, stage, full, build, common):
    run = load(root / stage / "run.json")
    index = load(common / "titles.json")
    data = run["data"]
    require(
        run["protocol"] == FROZEN
        and build == run["build"]
        and data["documents"] == index["count"] == full["mysql_posts"]
        and data["index"] == index["index_sha"]
        and data["snapshot"] == index["build"]["config"]["snapshot"]
        and data["blog_sha"] == load(common / "blogs.json")["sha256"],
        "应用、题集、库规模或标题索引不一致",
    )
    if stage == "rag":
        require(
            run["origin_sha"] == load(BASE / "runtime.json")["origin_sha"]
            and run["model"] == MODEL
            and run["limit"] <= MAX_WORKERS
            and run.get("capacity_protocol") == sha(ROOT / "bench/blog/CONCURRENCY.md")
            and run["temperature"] == 0
            and run["top_p"] == 0.85,
            "远端参数与冻结计划不符",
        )
    else:
        end = load(root / stage / "complete.json")
        require(
            all(end[k] == v for k, v in data.items() if k != "at"), "测量期间索引变化"
        )


def ann_coverage(root):
    from statistics import mean

    from blog_cases import BOOK

    index = load(root / "titles.json")
    data = load(root / "ann.json")
    require(
        data["index_sha"] == index["index_sha"]
        and data["count"] == index["count"]
        and data["blogs"] == sha(BOOK / "recent.json")
        and data["topics"] == sha(BOOK.parent / "assessment/topics.json"),
        "近邻检验的题面或索引有变",
    )
    rows = data["rows"]
    require(
        len(rows) == len({(r["key"], r["lang"]) for r in rows}) == 126, "近邻题量不符"
    )
    for r in rows:
        require(
            len(set(r["exact"])) == 20
            and len(set(r["approx"])) == 64
            and all(0 <= i < index["count"] for i in r["exact"] + r["approx"]),
            "近邻结果错误",
        )
    for key, result in data["coverage"].items():
        subset = [r for r in rows if key == "all" or r["lang"] == key]
        for k in (20, 64):
            value = mean(
                len(set(r["exact"]) & set(r["approx"][:k])) / 20 for r in subset
            )
            require(value == result[str(k)], "近邻召回率与行号不符")
    return data["coverage"]


def widths(root):
    from probe_width import WIDTHS, overlap, summary

    trial = load(root / "widths.json")
    require(trial["source"] == sha(root / "ann.json"), "检验所用的参考近邻有变")
    rows = load(root / "ann.json")["rows"]
    pairs = [(r, n) for r in rows for n in WIDTHS]
    for item, (ref, k) in zip(trial["rows"], pairs, strict=True):
        require(
            (item["key"], item["lang"], item["probes"]) == (ref["key"], ref["lang"], k)
            and len(item["ms"]) == 3
            and min(item["ms"]) >= 0
            and overlap(ref["exact"], item["hits"]) == (item["overlap"], item["first"])
            and (k != 96 or item["hits"] == ref["approx"]),
            "未能复核近邻搜索",
        )
    require(trial["summary"] == summary(trial), "近邻统计有变")
    return trial["summary"]


def compute(root):
    check_freeze()
    common = root if (root / "blogs.json").is_file() else OUT
    full = check_data(common)
    if root.resolve() == OUT.resolve():
        # 用保存的差异逐项核对首轮版本。
        recover_version(BLOG_STAGE, BLOG_DELTA)
        current = load(BLOG_STAGE)["sha256"]
    elif root.resolve() == (OUT.parent / "blog-final").resolve():
        from focus_build import sources

        current = sources()[1]["before"]
    else:
        current = version(ROOT)["sha256"]
    build = load(root / "search/run.json")["build"]
    require(
        set(build["binaries"]) == set(ARMS)
        and build["binaries"]["before"] == BEFORE
        and build["binaries"]["before"] != build["binaries"]["after"]
        and build["releases"]["before"] == load(API_RELEASE)["sha256"]
        and build["releases"]["after"] == current
        and build["protocol"] == FROZEN,
        "版本或构建指纹有变",
    )
    for stage in ("search", "rag"):
        verify_station(root, stage, full, build, common)
    extra = {}
    if root.resolve() == (OUT.parent / "blog-final").resolve():
        extra["repeat"] = summarize_repeat(root / "repeat", root / "search")
        repeat_data = load(root / "repeat/summary.json")
        require(extra["repeat"] == repeat_data, "追加负载测量的统计变化")
        replay = load(root / "replay.json")
        extra["replay"] = verify_replay(replay, root)
        require(extra["replay"] == replay["comparison"], "选段回放结果有变")
        for key in ("answers", "snippets"):
            older = load(OUT / "rag/ratings.json")[key]
            newer = load(root / "rag/ratings.json")[key]
            common_keys = older.keys() & newer.keys()
            require(
                all(older[k] == newer[k] for k in common_keys),
                "相同问题和内容的判读发生变化",
            )
            extra[key + "_reused"] = len(common_keys)
    return {
        **extra,
        "evidence": fingerprints(root),
        "protocol": FROZEN,
        "verified": full,
        "pilot": effort(common),
        "capacity": sensitivity(common / "capacity"),
        "pilot_load": verify_probes(common / "capacity"),
        "ann": ann_coverage(common),
        "widths": widths(common),
        "development": latency(common),
        "article_probe": diagnosis(load(common / "diagnosis.json")),
        "search": search_metrics(load(root / "search/paired.json")),
        "graded": pool_score(root / "search/paired.json", load(root / "pool.json")),
        "known": known_metrics(load(root / "search/known.json")),
        "pressure": pressure(root / "search"),
        "rag": answers(root / "rag"),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("stage", choices=("compute", "verify"))
    parser.add_argument("--root", type=Path, help="只处理指定一轮")
    args = parser.parse_args()
    final = OUT.parent / "blog-final"
    roots = [args.root] if args.root else [OUT, final]
    for root in roots:
        target = root / "metrics.json"
        summary = compute(root)
        if args.stage == "compute":
            save(target, summary)
        else:
            require(load(target) == summary, f"{root.name} 复算结果变化")
        print(
            root.name,
            "已核验",
            len(summary["evidence"]),
            "份证据与两版逐题记录",
            sha(target),
        )


if __name__ == "__main__":
    main()
