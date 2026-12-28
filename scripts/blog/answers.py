"""通过两个真实 Go API 做配对问答，令牌不进入命令行、文件或回放记录。"""

import argparse
import json
import time
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPSConnection
from pathlib import Path
from urllib.parse import urlsplit

from blog_build import servers, validate
from blog_cases import ARMS, FROZEN, cases, pairs
from blog_http import ask, search
from runtime import (
    BASE,
    DEFAULT_WORKERS,
    MAX_WORKERS,
    MODEL,
    ROOT,
    load,
    now,
    origin,
    require,
    sha,
    volume,
)

# isort: split
from local import save
from rag_remote import Gate, check_activity, token

GAP = 0.50


def wait_for_origin(check, pause=time.sleep):
    # 仅重试 TLS 握手。请求正文已经发出后不会静默重问或替换失分样本。
    for n, delay in enumerate((30, 60, 120, 240, 480, 600, 0), 1):
        if check():
            return n
        if not delay:
            raise TimeoutError("连续握手失败，请稍后复查同一站点")
        pause(delay)


def reachable(host):
    url = urlsplit(host)
    if url.scheme != "https" or sha(host) != load(BASE / "runtime.json")["origin_sha"]:
        raise ValueError("实验站点改变")
    conn = HTTPSConnection(url.hostname, url.port or 443, timeout=10)
    try:
        conn.connect()
        return True
    except OSError:
        return False
    finally:
        conn.close()


class OnlineGate(Gate):
    def __init__(self, host, workers=DEFAULT_WORKERS, gap=GAP):
        require(0 < workers <= MAX_WORKERS and 0 <= gap <= 30, "并发或启动间隔无效")
        super().__init__(workers, gap)
        self.host = host
        self.recoveries = 0

    def watch(self, entry):
        problem = entry["event"] == "failure" or entry["timings"].get("fallback") in (
            "model_error",
            "model_timeout",
        )
        if problem:
            # 等待期间不派发新问题。若站点仍在线，交由原有连续错误和额度保护处理。
            with self.start:
                if self.recoveries < 3 and not reachable(self.host):
                    self.recoveries += 1
                    print("等待原 API 恢复，保留本次失败", flush=True)
                    try:
                        wait_for_origin(lambda: reachable(self.host))
                    except TimeoutError:
                        self.halted.set()
                        raise
                    return
        super().watch(entry)


def observe(routes, folder, tasks, gate, credential):
    jobs = list(pairs(tasks))

    def collect(job):
        arm, question = job
        name = f"{arm}/{question.key}"
        with gate.slot(name):
            item = {"arm": arm, "key": question.key, "start": now()}
            try:
                result = ask(routes[arm], question.question)
                require(
                    credential not in json.dumps(result, ensure_ascii=False),
                    "上游返回异常",
                )
                item.update(result)
            except (OSError, RuntimeError, ValueError, KeyError, TypeError) as exc:
                item.update(
                    event="failure",
                    code=type(exc).__name__,
                    mode="",
                    text="",
                    ids=[],
                    refs=[],
                    timings={},
                    prose_ms=None,
                    source_ms=None,
                    total_ms=None,
                )
            save(folder / (name + ".json"), item)
            gate.watch(item)
            print(
                name,
                item["code"],
                item["prose_ms"],
                item["total_ms"],
                len(item["refs"]),
                flush=True,
            )
            return item

    start = time.perf_counter_ns()
    try:
        with ThreadPoolExecutor(max_workers=gate.limit) as workers:
            results = list(workers.map(collect, jobs))
    finally:
        save(folder / "activity.json", gate.data())
    wall = round((time.perf_counter_ns() - start) / 1e9, 4)
    activity = check_activity(gate.data(), [f"{a}/{q.key}" for a, q in jobs])
    require(not gate.halted.is_set(), "连续生成故障，本次采集已保留")
    return {"elapsed_s": wall, "activity": activity, "rows": results, "end": now()}


def main(args):
    host = origin(args.base)
    require(sha(host) == load(BASE / "runtime.json")["origin_sha"], "只允许指定 API")
    require(not args.out.exists(), "输出目录已存在")
    key = token()
    tasks = cases()
    build = validate(args.build)
    info = volume(args.index, args.meta)
    attempts = wait_for_origin(lambda: reachable(host))
    gate = OnlineGate(host, args.workers, args.gap)
    config = {
        "data": info,
        "build": build,
        "protocol": FROZEN,
        "origin_sha": sha(host),
        "model": MODEL,
        "temperature": 0,
        "top_p": 0.85,
        "limit": gate.limit,
        "start_interval": gate.interval,
        "capacity_protocol": sha(ROOT / "bench/blog/CONCURRENCY.md"),
        "handshakes": attempts,
        "started": now(),
    }
    save(args.out / "run.json", config)
    with servers(args.build, args.base, key, gate.limit) as routes:
        for arm in ARMS:
            for text in ("request timeout header", "技术文档怎样设置超时"):
                search(routes[arm], text)
        data = observe(routes, args.out, tasks, gate, key)
    final = volume(args.index, args.meta)
    require(
        all(v == final[k] for k, v in info.items() if k != "at"), "评测期间索引发生变化"
    )
    save(args.out / "answers.json", data)
    print("已关闭两版 API", len(data["rows"]), data["activity"]["peak"], flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for name in ("build", "index", "meta", "out"):
        parser.add_argument("--" + name, type=Path, required=True)
    parser.add_argument("--base", required=True)
    parser.add_argument("--workers", type=int, default=DEFAULT_WORKERS)
    parser.add_argument("--gap", type=float, default=GAP)
    main(parser.parse_args())
