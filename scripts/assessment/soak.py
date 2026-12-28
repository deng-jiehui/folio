"""固定当前应用进程，让热查询跨越两分钟片段有效期，保留每批摘要与延迟分布。"""

import argparse
import math
import subprocess
from collections import Counter
from pathlib import Path
from time import monotonic

import observe
from local import inventory, load, now, save, sha
from performance import require


def histogram(values):
    # 压测程序返回三位小数的毫秒，向上取整到 0.1 ms，规避浮点边界。
    return Counter((round(value * 1000) + 99) // 100 for value in values)


def percentile(hist, p):
    rank = math.ceil(sum(hist.values()) * p / 100)
    for bucket, n in sorted(hist.items(), key=lambda pair: int(pair[0])):
        rank -= n
        if rank <= 0:
            return int(bucket) / 10
    raise ValueError("延迟直方图不完整")


def totals(windows):
    result = {
        k: sum(w[k] for w in windows) for k in ("n", "duration_s", "empty", "failures")
    }
    result["qps"] = result["n"] / result["duration_s"]
    return result


def verify(record):
    batches = record["windows"]
    require(record["elapsed_s"] >= 150 and record["workers"] == 60, "时长或并发不符")
    require(
        record["version"]["variant"] == "current" and not record["version"]["trace"],
        "非普通新版构建",
    )
    require(all(w["n"] == 3200 for w in batches), "批次有缺失")
    require(totals(batches) == record["total"], "批次与总数不符")
    require(sum(record["histogram"].values()) == record["total"]["n"], "直方图不符")
    for p in (50, 95, 99):
        require(record[f"p{p}"] == percentile(record["histogram"], p), "百分位不符")


def soak(directory, output):
    import psutil

    version = load(directory / "version.json")
    api = observe.STACK / "api.exe"
    pid = load(observe.STACK / "api.json")["pid"]
    proc = psutil.Process(pid)
    require(
        Path(proc.exe()).resolve() == api.resolve()
        and sha(api) == version["binaries"]["api"]
        and sha(directory / "bench.exe") == version["binaries"]["bench"],
        "压测目标与二进制清单不符",
    )
    info = inventory()
    windows, nodes = [], []
    hist = Counter()
    before = observe.snapshot()
    start = observe.host(proc)
    first = monotonic()
    workload = ""
    warm_fail = 0
    while monotonic() - first < 150 and len(windows) < 120:
        raw = output.with_suffix(f".{len(windows)}.raw.json")
        cmd = [
            str(directory / "bench.exe"),
            "-port",
            "28080",
            "-levels",
            "60",
            "-cycles",
            "100",
            "-mode",
            "keyword",
            "-out",
            str(raw),
        ]
        subprocess.run(cmd, check=True, stdout=subprocess.DEVNULL, timeout=90)
        item = load(raw)
        if workload and workload != item["workload_sha256"]:
            raise ValueError("热词发生变化")
        workload = item["workload_sha256"]
        warm_fail += item["first_pass"]["summary"]["failures"]
        (r,) = item["runs"]
        times = [v["ms"] for v in r["samples"]]
        hist.update(histogram(times))
        windows.append(
            {
                "at": item["started"],
                "elapsed_s": round(monotonic() - first, 3),
                **r["summary"],
                "warm_ms": item["first_pass"]["summary"]["duration_s"] * 1000,
                "rss": proc.memory_info().rss,
                "sha": sha(raw),
            }
        )
        nodes.append(observe.node_stats())
        if len(windows) % 10 == 0:
            print(
                len(windows), "批，已运行", windows[-1]["elapsed_s"], "秒", flush=True
            )
    elapsed = monotonic() - first
    finish = observe.host(proc)
    after = observe.snapshot()
    record = {
        **info,
        "version": version,
        "end_at": now(),
        "workload": workload,
        "workers": 60,
        "windows": windows,
        "total": totals(windows),
        "warm_fail": warm_fail,
        "histogram": dict(sorted(hist.items())),
        "elapsed_s": elapsed,
        "start": start,
        "finish": finish,
        "nodes": nodes,
        "before": before,
        "after": after,
        "opened": observe.opened(before, after, len(nodes)),
        **{f"p{p}": percentile(hist, p) for p in (50, 95, 99)},
    }
    verify(record)
    save(output, record)
    print(record["total"], record["opened"], "P95", record["p95"])


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("directory", type=Path)
    cli.add_argument("output", type=Path)
    args = cli.parse_args()
    soak(args.directory, args.output)
