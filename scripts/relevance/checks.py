"""离线复核候选覆盖、索引版本、首屏指纹与实际测时的对应关系。"""

import math
import re
from collections import Counter
from datetime import datetime
from statistics import mean

from compare import BENCH, OUT, PROOF, TRANSFER, load, sha
from latency import TOPICS, cases, summary
from load_quality import verify_load
from pool_compare import FILES
from scores import LANGS, dataset, require
from snapshot import workload


def intersection(expected, observed, count, k):
    for group in (expected, observed):
        require(
            len(group) == len(set(group))
            and all(type(i) is int and 0 <= i < count for i in group),
            "向量编号重复或越界",
        )
    require(expected and 0 < k <= len(observed), "空的近邻集合或无效截点")
    return len(set(expected).intersection(observed[:k])) / len(expected)


def verify_ann():
    run = load(OUT / "ann.json")
    index = load(OUT / "title-index.json")
    build = index["build"]
    require(
        run["count"] == index["count"] == build["rows"] == 2_086_416
        and run["index_sha"] == index["index_sha"]
        and run["probes"] == index["probes"] == 96
        and index["buckets"] == 2048
        and build["done"]
        and index["dim"] == 384
        and run["topics"] == sha(TOPICS),
        "近邻评测、标题索引或原题不匹配",
    )
    planned = [(t["key"], lang) for t in load(TOPICS) for lang in t["queries"]]
    rows = run["rows"]
    require(
        planned == [(r["key"], r["lang"]) for r in rows]
        and all(len(r["exact"]) == 20 and len(r["approx"]) == 64 for r in rows),
        "近邻核对缺少样本",
    )
    result = {}
    for lang in (*LANGS, "all"):
        group = [r for r in rows if lang == "all" or r["lang"] == lang]
        result[lang] = {
            str(k): mean(
                intersection(r["exact"], r["approx"], index["count"], k) for r in group
            )
            for k in (20, 64)
        }
    require(result == run["coverage"], "近邻覆盖率不符")
    return result


def verify_trial(row, ids):
    require(
        all(math.isfinite(row[key]) and row[key] > 0 for key in ("first", "repeat"))
        and row["equal"] is (row["page"] == row["second_page"]),
        "延迟或两次首屏一致性有误",
    )
    return row["page"] == sha(",".join(ids)) == row["second_page"]


def verify_latency(stage):
    run = dataset(f"latency-{stage}", proof=OUT)
    pool = load(OUT / FILES[stage])["cases"]
    rows = run["rows"]
    require(
        run["topics"] == sha(TOPICS)
        and [(r["key"], r["lang"]) for r in rows]
        == [(key, lang) for key, lang, _ in cases(load(TOPICS))],
        "测时题目或顺序与原题不符",
    )
    same = sum(verify_trial(r, pool[r["key"]]["pages"][r["lang"]]) for r in rows)
    require(summary(rows) == run["summary"], "测时汇总不符")
    return {"matching": same, "summary": run["summary"]}


def snapshots(proof):
    sample = dataset("pages-after", proof=proof)
    require(sample["repeated"], "没有复查第二次返回的页面")
    rows = sample["rows"]
    unique = {(r["q"], r["tag"], r["page"]): r for r in rows}
    require(
        len(unique) == len(rows)
        and [(q, t) for q, t, p in unique if p == 1] == workload()
        and all(
            (p == 1 or (p == 2 and (q, t, 1) in unique))
            and 0 <= r["n"] <= 20
            and re.fullmatch("[0-9a-f]{64}", r["sha"])
            for (q, t, p), r in unique.items()
        ),
        "回归请求有遗漏或重复",
    )
    return unique


def verify_pages():
    old, new = snapshots(PROOF), snapshots(OUT)
    report = {}
    for name, chinese in [("unchanged_path", False), ("chinese", True)]:

        def relevant(key, chinese=chinese):
            return bool(re.search(r"[\u3400-\u9fff]", key[0])) == chinese

        previous = {k for k in old if relevant(k)}
        current = {k for k in new if relevant(k)}
        report[name] = {
            "before": len(previous),
            "after": len(current),
            "only_before": len(previous - current),
            "only_after": len(current - previous),
            "equal": sum(old[k] == new[k] for k in previous & current),
        }
    return report


def verify_transfer():
    rows = load(TRANSFER)
    planned = load(BENCH / "manifest.json")["picks"][::40]
    require(
        len(rows) == len(planned) == 25
        and all(
            a["id"] == b["id"] and a["shard"] == b["shard"] and a["q"].strip()
            for a, b in zip(rows, planned, strict=True)
        ),
        "补充中文样本不符合分片抽取规则",
    )


def describe_batch(groups):
    """把缺失、拒答等所有位置放入分母，只从原始批次提取时间和调用量。"""
    require(groups, "空批次")
    for mode, item in groups.items():
        require(
            item["mode"] == mode
            and datetime.fromisoformat(item["at"])
            <= datetime.fromisoformat(item["end"]),
            "批次组别或计时错误",
        )
    rows = [row for item in groups.values() for row in item["rows"]]
    return {
        "start": min(item["at"] for item in groups.values()),
        "end": max(item["end"] for item in groups.values()),
        "slots": len(rows),
        "calls": sum(r["timings"].get("model_calls", 0) for r in rows),
        "tokens": sum(r["timings"].get("completion_tokens", 0) for r in rows),
        "titles": sum(r["timings"].get("title_ranked", False) for r in rows),
        "status": dict(Counter(f"{r['event']}/{r['code']}" for r in rows)),
    }


def generation_controls(runs):
    """两版必须使用同一个在线生成端和标题快照，不能用本机模型结果冒充对照。"""
    require(set(runs) == {"control", "after"}, "需要完整的两版 API 记录")
    seen = set()
    for arm in ("control", "after"):
        item = runs[arm]
        require(
            item.get("mode") == "chat"
            and item.get("model") == "gpt-6.1-terra"
            and item.get("transport") == "https"
            and 0 < item.get("workers", 0) <= 40,
            "API 模式、模型或并发不符",
        )
        for field in ("api", "index", "origin_sha"):
            require(re.fullmatch("[a-f0-9]{64}", item.get(field, "")), "运行摘要不完整")
        seen.add(item["api"])
    for field in ("model", "workers", "index", "origin_sha", "timeout"):
        require(
            runs["control"].get(field) == runs["after"].get(field),
            "两组 API 参数不一致",
        )
    require(len(seen) == 2, "对照组和实验组使用了同一个程序")
    return runs["control"]["model"]


def verify_iterations():
    root = OUT.parent / "rag"
    runs = {arm: load(root / arm / "runtime.json") for arm in ("control", "after")}
    model = generation_controls(runs)
    summaries = load(root / "scores.json")
    for name, runtime in runs.items():
        require(runtime == summaries["runs"][name]["runtime"], "API 运行参数与报告不符")
    return {"sha": sha(root / "scores.json"), "arms": sorted(runs), "model": model}


def other_measures():
    from client_load import verify as verify_clients

    verify_transfer()
    return {
        "iterations": verify_iterations(),
        "load": verify_load(),
        "clients": verify_clients(),
        "pages": verify_pages(),
        "ann": verify_ann(),
        "latency": {name: verify_latency(name) for name in FILES},
    }
