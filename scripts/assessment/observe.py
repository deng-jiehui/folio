"""测量隔离站点的组件增量。只有采集时需要 psutil 和本地 Docker。"""

import argparse
import json
import re
import subprocess
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection
from pathlib import Path
from time import monotonic

from local import ROOT, inventory, load, now, save, sha

STACK = ROOT / "tmp/xnsscale01"
DATASET = ROOT / "tmp/scale-01/endurance.json"
HEADER = ["id", "ms", "hits", "status"]
TRACE = [
    "handler_us",
    "es_us",
    "redis_us",
    "mysql_us",
    "refill_us",
    "took_ms",
    "miss",
    "pool_waits",
    "pool_wait_us",
    "in_use",
]


def compact(row, trace):
    failed = bool(row.get("error"))
    data = [
        row["id"],
        row["ms"],
        row["hits"],
        -row["status"] if failed else row["status"],
    ]
    if not failed and trace != bool(row.get("trace")):
        raise ValueError("客户端与服务构建不匹配")
    if trace and not failed:
        extra = json.loads(row["trace"])
        if len(extra) != len(TRACE) or any(type(v) is not int for v in extra):
            raise ValueError("无效的计时头")
        data.extend(extra)
    return data


def part(words, section, n):
    if (
        len(set(words)) != len(words)
        or n <= 0
        or section < 1
        or section * n > len(words)
    ):
        raise ValueError("长尾分组无效")
    return words[(section - 1) * n : section * n]


def fresh(words, section, variant):
    """额外长尾实验，按相邻位置交替分配，第二组交换奇偶位置。"""
    if section not in (5, 6) or variant not in ("baseline", "current"):
        raise ValueError("额外实验只能从余下的长尾词中取样")
    values = part(words, section, 3200)
    offset = int(variant == "current") ^ (section - 5)
    return values[offset::2]


def cgroup(raw):
    fields = dict(re.findall(r"^(\w+) (\d+)$", raw, re.MULTILINE))
    numbers = re.findall(r"^\d+$", raw, re.MULTILINE)
    if len(numbers) != 2 or "usage_usec" not in fields:
        raise ValueError("需要有内存限制的 cgroup v2 环境")

    def total(key):
        return sum(map(int, re.findall(r"\b" + key + r"=(\d+)", raw)))

    return {
        "cpu_us": int(fields["usage_usec"]),
        "throttled_us": int(fields["throttled_usec"]),
        "memory": int(numbers[0]),
        "limit": int(numbers[1]),
        "oom": int(fields["oom_kill"]),
        "limit_events": int(fields["max"]),
        "read_bytes": total("rbytes"),
        "write_bytes": total("wbytes"),
    }


def docker(service, *args):
    cmd = ["docker", "exec", "xnsscale01-" + service + "-1", *args]
    return subprocess.check_output(cmd, timeout=15).decode().replace("\r", "")


def container(service):
    files = ["cpu.stat", "memory.current", "memory.max", "memory.events", "io.stat"]
    paths = ["/sys/fs/cgroup/" + x for x in files]
    return {**cgroup(docker(service, "cat", *paths)), "at": now()}


def redis():
    raw = docker("redis", "redis-cli", "INFO", "stats")
    keys = (
        "keyspace_hits",
        "keyspace_misses",
        "evicted_keys",
        "rejected_connections",
        "total_commands_processed",
    )
    values = dict(re.findall(r"^(\w+):(\d+)$", raw, re.MULTILINE))
    return {k: int(values[k]) for k in keys}


def es(path):
    conn = HTTPConnection("127.0.0.1", 29200, timeout=8)
    try:
        conn.request("GET", path)
        response = conn.getresponse()
        if response.status != 200:
            raise RuntimeError("节点指标采集异常")
        return json.loads(response.read())
    finally:
        conn.close()


def index_stats():
    raw = es("/folio_posts_read/_stats/search,request_cache?filter_path=_all.primaries")
    return raw["_all"]["primaries"]


def node_stats():
    raw = es(
        "/_nodes/stats/thread_pool,jvm,process?filter_path="
        "nodes.*.thread_pool.search,nodes.*.jvm.gc.collectors,"
        "nodes.*.jvm.mem.heap_used_in_bytes,nodes.*.process.cpu.total_in_millis"
    )
    (node,) = raw["nodes"].values()
    thread = node["thread_pool"]["search"]
    collectors = node["jvm"]["gc"]["collectors"]
    return {
        "at": now(),
        "queue": thread["queue"],
        "active": thread["active"],
        "threads": thread["threads"],
        "rejected": thread["rejected"],
        "completed": thread["completed"],
        "heap": node["jvm"]["mem"]["heap_used_in_bytes"],
        "gc_ms": sum(c["collection_time_in_millis"] for c in collectors.values()),
        "process_ms": node["process"]["cpu"]["total_in_millis"],
    }


def host(process):
    import psutil

    times = psutil.cpu_times()
    app = process.cpu_times()
    return {
        "busy": times.user + times.system,
        "idle": times.idle,
        "available": psutil.virtual_memory().available,
        "api_s": app.user + app.system,
        "api_rss": process.memory_info().rss,
        "t": monotonic(),
    }


def sql_stats():
    # 密码只在原有 MySQL 容器内使用，读取有限的全局状态计数器。
    cmd = (
        'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot '
        '--batch --skip-column-names -e "SHOW GLOBAL STATUS"'
    )
    raw = docker("mysql", "sh", "-c", cmd)
    values = dict(re.findall(r"^(\w+)\s+(\d+)$", raw, re.MULTILINE))
    return {
        k: int(values[k])
        for k in ("Connections", "Aborted_connects", "Threads_created", "Slow_queries")
    }


def connections():
    stats = es("/_nodes/stats/http?filter_path=nodes.*.http.total_opened")
    (node,) = stats["nodes"].values()
    return node["http"]["total_opened"]


def opened(before, after, n):
    # 每个采样点单独连接，每次快照两条 HTTP 连接、一个 MySQL 会话。
    return {
        "es_new": after["http"] - before["http"] - n - 2,
        "mysql_new": after["Connections"] - before["Connections"] - 1,
    }


def waiting():
    import psutil

    counts = {"all": 0, "es": 0, "sql": 0}
    for conn in psutil.net_connections(kind="tcp4"):
        if conn.status != psutil.CONN_TIME_WAIT:
            continue
        counts["all"] += 1
        if conn.raddr and conn.raddr.ip == "127.0.0.1":
            counts["es"] += conn.raddr.port == 29200
            counts["sql"] += conn.raddr.port == 23306
    return counts


def snapshot():
    with ThreadPoolExecutor(max_workers=5) as pool:
        sql = pool.submit(sql_stats)
        stats = pool.submit(redis)
        services = ("elasticsearch", "mysql", "redis")
        result = {s: pool.submit(container, s) for s in services}
        return {
            "index": index_stats(),
            "http": connections(),
            **sql.result(),
            "time_wait": waiting(),
            "redis_stats": stats.result(),
            **{k: r.result() for k, r in result.items()},
        }


def capture(process, command):
    before = snapshot()
    series = [node_stats()]
    start = host(process)
    with subprocess.Popen(command) as client:
        while True:
            try:
                status = client.wait(timeout=0.4)
                break
            except subprocess.TimeoutExpired:
                series.append(node_stats())
    finish = host(process)
    series.append(node_stats())
    after = snapshot()
    if status:
        raise RuntimeError("客户端异常退出")
    return {
        "before": before,
        "after": after,
        "start": start,
        "end": finish,
        "node_samples": series,
        "opened": opened(before, after, len(series)),
    }


def run(directory, output, workers, cycles, section, count, split=False, pct=0):
    import psutil

    version = load(directory / "version.json")
    pid = load(STACK / "api.json")["pid"]
    process = psutil.Process(pid)
    if (
        Path(process.exe()).resolve() != (STACK / "api.exe").resolve()
        or sha(STACK / "api.exe") != version["binaries"]["api"]
        or sha(directory / "bench.exe") != version["binaries"]["bench"]
    ):
        raise ValueError("只对预期的应用与客户端运行")
    info = inventory()
    output.parent.mkdir(parents=True, exist_ok=True)
    raw = output.with_suffix(".raw.json")
    mode = "unique" if section else "keyword"
    if pct:
        if (
            split
            or not section
            or workers != 40
            or cycles != 1
            or sha(directory / "words.json") != version["words"]
        ):
            raise ValueError("混合负载参数或数据有误")
        mode = "blend"
    command = [
        str(directory / "bench.exe"),
        "-mode",
        mode,
        "-port",
        "28080",
        "-cycles",
        str(cycles),
        "-levels",
        str(workers),
        "-out",
        str(raw),
    ]
    if section:
        path = output.with_suffix(".input.json")
        if pct:
            from blend import select

            selected = select(load(directory / "words.json"), section, pct)
        else:
            words = load(DATASET)
            selected = (
                fresh(words, section, version["variant"])
                if split
                else part(words, section, count)
            )
        save(path, selected)
        command.extend(["-input", str(path)])
    measured = capture(process, command)
    result = load(raw)
    (test,) = result["runs"]
    trace = version["trace"]
    samples = [compact(s, trace) for s in test["samples"]]
    first = result.get("first_pass", {}).get("summary")
    save(
        output,
        {
            **info,
            "version": version,
            "start": result["started"],
            "host_cpus": psutil.cpu_count(),
            "physical_bytes": psutil.virtual_memory().total,
            "workers": workers,
            "mode": mode,
            "section": section,
            "interleaved": split,
            **({"hot_percent": pct} if pct else {}),
            "workload": result["workload_sha256"],
            "warmup": first,
            "summary": test["summary"],
            "measurements": measured,
            "columns": HEADER + (TRACE if trace else []),
            "samples": samples,
        },
    )


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("directory", type=Path)
    cli.add_argument("output", type=Path)
    cli.add_argument("workers", type=int)
    cli.add_argument("--cycles", type=int, default=100)
    cli.add_argument("--part", type=int, default=0)
    cli.add_argument("--count", type=int, default=3200)
    cli.add_argument("--interleaved", action="store_true")
    cli.add_argument("--hot-percent", type=int, choices=[50, 80], default=0)
    args = cli.parse_args()
    run(
        args.directory,
        args.output,
        args.workers,
        args.cycles,
        args.part,
        args.count,
        args.interleaved,
        args.hot_percent,
    )
