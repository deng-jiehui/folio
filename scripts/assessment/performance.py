"""离线复算各档百分位、组件开销与配对实验结果。"""

import argparse
import json
from pathlib import Path
from statistics import mean, median

from local import PROOF, load, save, sha
from observe import HEADER, TRACE
from scores import require

PERF = PROOF / "performance"
SCHEDULE = ((20, 40, 60), (60, 40, 20), (40, 20, 60), (60, 20, 40))
DIAGNOSIS = {
    "diagnosis": (20, 40, 60),
    "trace-one": (1,),
    "trace-nohighlight": (40,),
    "trace-totals": (40,),
    "trace-cache": (40,),
    "trace-both": (40,),
    "trace-repeat2": (40,),
    "trace-transport": (40,),
    "trace-drain": (40,),
    "trace-sqlidle": (40,),
    "trace-ports": (40,),
    "trace-final": (20, 40, 60),
    "trace-final-one": (1,),
    "pool-1a": (40, 60),
    "pool-1b": (40, 60),
    "pool-2b": (60, 40),
    "pool-2a": (60, 40),
}


def quantile(values, percent):
    return sorted(values)[(len(values) * percent + 99) // 100 - 1]


def delta(before, after, key):
    value = after[key] - before[key]
    require(value >= 0, "计数器出现重置 " + key)
    return value


def busy(start, end):
    active = delta(start, end, "busy")
    return 100 * active / (active + delta(start, end, "idle"))


def compare(a, b):
    for key in ("workload", "workers", "mode", "section"):
        require(a[key] == b[key], "两版请求不配对 " + key)
    changes = 0
    for left, right in zip(a["samples"], b["samples"], strict=True):
        require(left[0] == right[0], "客户端生成的输入顺序不同")
        changes += left[2:4] != right[2:4]
    return changes


def breakdown(samples):
    require(all(len(row) == 14 for row in samples), "缺少阶段计时")
    cols = list(zip(*samples, strict=True))
    result = {}
    for i, name in enumerate(["handler", "es", "redis", "mysql", "refill"]):
        values = cols[i + 4]
        result[name + "_ms"] = mean(values) / 1000
        result[name + "_p95_ms"] = quantile(values, 95) / 1000
    result["outside_ms"] = mean(cols[1]) - result["handler_ms"]
    result["other_ms"] = result["handler_ms"] - sum(
        result[k + "_ms"] for k in ("es", "redis", "mysql", "refill")
    )
    result["es_share"] = 100 * result["es_ms"] / mean(cols[1])
    result["took_ms"] = mean(cols[9])
    result["miss_rows"] = sum(cols[10])
    result["miss_pages"] = sum(m > 0 for m in cols[10])
    # DBStats 记录全池累计量，不能把每个请求上读到的计数相加。
    result["waits_delta"] = max(cols[11]) - min(cols[11])
    result["wait_ms_delta"] = (max(cols[12]) - min(cols[12])) / 1000
    result["in_use_max"] = max(cols[13])
    return result


def instrument_stats(counters, n):
    start, finish = counters["start"], counters["end"]
    before, after = counters["before"], counters["after"]
    nodes = counters["node_samples"]
    result = {
        "host_busy_pct": busy(start, finish),
        "host_free_gib_min_endpoint": min(start["available"], finish["available"])
        / 2**30,
        "api_cpu_ms": 1000 * delta(start, finish, "api_s") / n,
        "api_end_mib": finish["api_rss"] / 2**20,
        "window_s": delta(start, finish, "t"),
        "node_samples": len(nodes),
        "queue_max": max(r["queue"] for r in nodes),
        "queue_positive": sum(r["queue"] > 0 for r in nodes),
        "active_max": max(r["active"] for r in nodes),
        "rejected": delta(nodes[0], nodes[-1], "rejected"),
        "gc_ms": delta(nodes[0], nodes[-1], "gc_ms"),
        "max_heap_mib": max(r["heap"] for r in nodes) / 2**20,
    }
    for label, name in (("es", "elasticsearch"), ("sql", "mysql"), ("redis", "redis")):
        a, b = before[name], after[name]
        result[label + "_cpu_ms"] = delta(a, b, "cpu_us") / 1000 / n
        result[label + "_read_mib"] = delta(a, b, "read_bytes") / 2**20
        result[label + "_mem_limit_events"] = delta(a, b, "limit_events")
        result[label + "_throttled_us"] = delta(a, b, "throttled_us")
        result[label + "_oom"] = delta(a, b, "oom")
    a, b = before["index"], after["index"]
    for phase in ("query", "fetch"):
        ms = delta(a["search"], b["search"], phase + "_time_in_millis")
        result[phase + "_ms_per_request"] = ms / n
        result[phase + "_count"] = delta(a["search"], b["search"], phase + "_total")
    for key in ("hit_count", "miss_count", "evictions"):
        result["cache_" + key] = delta(a["request_cache"], b["request_cache"], key)
    for key in (
        "keyspace_hits",
        "keyspace_misses",
        "evicted_keys",
        "rejected_connections",
    ):
        result[key] = delta(before["redis_stats"], after["redis_stats"], key)
    if "opened" in counters:
        result.update(counters["opened"])
        result["slow_sql"] = delta(before, after, "Slow_queries")
        result["sql_aborted"] = delta(before, after, "Aborted_connects")
        result["time_wait_start"] = before["time_wait"]["all"]
        result["time_wait_end"] = after["time_wait"]["all"]
    return result


def expected_size(data):
    if data.get("interleaved"):
        require(
            data["section"] in (5, 6)
            and data["mode"] == "unique"
            and data["workers"] == 20,
            "交替分组错误",
        )
        return 1600
    return 384 if data["workers"] == 1 else 3200


def summarize(data, traced):
    records = data["samples"]
    info = data["summary"]
    require(
        data["documents"] == 2_086_416 and data["vectors"] == 0,
        "实验库覆盖范围发生变化",
    )
    require(
        data["version"]["trace"] == traced
        and data["columns"] == HEADER + (TRACE if traced else []),
        "诊断与正式结果混淆",
    )
    require(info["n"] == len(records), "样本不完整")
    require(info["n"] == expected_size(data), "样本数和方案不符")
    require(info["failures"] == sum(r[3] != 200 for r in records), "失败数不一致")
    require(
        info["nonempty"] == sum(r[3] == 200 and r[2] > 0 for r in records),
        "非空结果数不一致",
    )
    latency = [r[1] for r in records]
    for percentile in (50, 95, 99):
        require(
            info[f"p{percentile}_ms"] == quantile(latency, percentile),
            "百分位计算不一致",
        )
    require(abs(info["n"] / info["qps"] - info["duration_s"]) < 0.001, "吞吐和耗时不符")
    warm = data.get("warmup")
    require(not warm or (warm["n"] == 32 and not warm["failures"]), "预热异常")
    total = len(records) + (warm["n"] if warm else 0)
    result = {
        "start": data["start"],
        "variant": data["version"]["variant"],
        **info,
        "mean_ms": mean(latency),
        **instrument_stats(data["measurements"], total),
    }
    if traced:
        result["phases"] = breakdown(records)
    return result


def aggregate(sample):
    cols = [
        "qps",
        "p50_ms",
        "p95_ms",
        "p99_ms",
        "mean_ms",
        "host_busy_pct",
        "es_cpu_ms",
        "api_cpu_ms",
        "sql_cpu_ms",
        "redis_cpu_ms",
        "es_new",
        "mysql_new",
        "cache_hit_count",
        "es_read_mib",
    ]
    result = {k: median(row[k] for row in sample) for k in cols}
    for field in (
        "n",
        "failures",
        "empty",
        "rejected",
        "sql_aborted",
        "rejected_connections",
    ):
        result[field] = sum(row[field] for row in sample)
    for k in ("qps", "p95_ms"):
        result[k + "_range"] = [min(x[k] for x in sample), max(x[k] for x in sample)]
    return result


def analyze(folder=PERF):
    result = {"runs": {}, "hashes": {}, "pairs": {}, "diff": {}}

    def include(label, trace):
        filename = folder / (label + ".json")
        data = load(filename)
        result["hashes"][label] = sha(filename)
        result["runs"][label] = summarize(data, trace)
        return data

    for key, workers in DIAGNOSIS.items():
        for concurrency in workers:
            row = include(f"{key}/hot-{concurrency}", True)
            require(row["workers"] == concurrency, "诊断并发不符")
    binaries = {"a": set(), "b": set()}
    inputs = set()
    for i, levels in enumerate(SCHEDULE, 1):
        prior_time = ""
        pairs = {}
        for variant in "ab" if i % 2 else "ba":
            for kind in [*(f"hot-{n}" for n in levels), "unique"]:
                key = f"ab-{i}{variant}/{kind}"
                item = include(key, False)
                version = item["version"]
                binaries[variant].add(version["binaries"]["api"])
                expected = {"a": "baseline", "b": "current"}[variant]
                require(version["variant"] == expected, "对照版本错误")
                require(item["start"] > prior_time, "实测顺序与计划不符")
                prior_time = item["start"]
                if kind == "unique":
                    require(
                        item["section"] == i
                        and item["mode"] == "unique"
                        and item["workers"] == 20,
                        "长尾分组错误",
                    )
                    inputs.add(item["workload"])
                else:
                    require(
                        item["mode"] == "keyword" and item["workers"] == int(kind[4:]),
                        "高频关键词并发错误",
                    )
                if kind in pairs:
                    result["diff"][f"{i}/{kind}"] = compare(item, pairs[kind])
                else:
                    pairs[kind] = item
    require(len(inputs) == len(SCHEDULE), "长尾分组复用")
    require(all(len(b) == 1 for b in binaries.values()), "同组构建不一致")
    for kind in ("hot-20", "hot-40", "hot-60", "unique"):
        runs = {}
        for v in "ab":
            runs[v] = [
                result["runs"][f"ab-{i}{v}/{kind}"] for i in range(1, len(SCHEDULE) + 1)
            ]
        a, b = aggregate(runs["a"]), aggregate(runs["b"])
        result["pairs"][kind] = {
            "before": a,
            "after": b,
            "ratio": b["qps"] / a["qps"],
            "p95_drop": 100 * (1 - b["p95_ms"] / a["p95_ms"]),
            "paired_ratios": [
                y["qps"] / x["qps"] for x, y in zip(runs["a"], runs["b"], strict=True)
            ],
        }
    disjoint = set()
    for suffix in ("5a", "5b", "6b", "6a"):
        row = include("split-" + suffix + "/unique", True)
        expected = "baseline" if suffix[1] == "a" else "current"
        require(
            row["interleaved"]
            and row["section"] == int(suffix[0])
            and row["version"]["variant"] == expected,
            "额外长尾组有误",
        )
        disjoint.add(row["workload"])
    require(len(disjoint) == 4 and not inputs.intersection(disjoint), "额外长尾词重复")
    return result


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--record", action="store_true")
    cli.add_argument("--runs", type=Path)
    args = cli.parse_args()
    report = analyze(args.runs or PERF)
    target = (args.runs or PROOF) / "throughput.json"
    if args.record or args.runs:
        save(target, report)
    else:
        require(load(target) == report, "复算结果与已存档的结果不同")
    print(json.dumps(report["pairs"], ensure_ascii=False, indent=2))
