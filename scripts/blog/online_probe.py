"""以 18 道旧留出题和两道新问题检查真实 Go 应用的并发与来源复核。"""

import argparse
import json
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from answers import OnlineGate, reachable, wait_for_origin
from blog_build import validate
from blog_http import ask
from runtime import (
    BASE,
    MODEL,
    ROOT,
    load,
    local_api,
    now,
    origin,
    require,
    sha,
    volume,
)

# isort: split
from local import save
from rag_remote import check_activity, token

QUESTIONS = ROOT / "bench/relevance/holdout.json"
EXTRA = [
    "Go 的 defer 在一个函数中注册了多次，执行顺序是什么，参数何时求值？",
    "为什么 Redis 缓存热点键过期会导致大量请求同时读数据库，怎样减轻这种冲击？",
]


def run(args):
    host = origin(args.base)
    require(sha(host) == load(BASE / "runtime.json")["origin_sha"], "未授权的地址")
    require(not args.out.exists(), "结果已存在")
    secret = token()
    config = validate(args.build)
    info = volume(args.index)
    digest = config["binaries"]["after"]
    gate = OnlineGate(host, args.workers, args.gap)
    tasks = [v["prompt"] for v in load(QUESTIONS)] + EXTRA
    require(len(tasks) == len(set(tasks)) == 20, "开发题遗漏或重复")
    wait_for_origin(lambda: reachable(host))

    def capture(job):
        n, text = job
        label = f"D{n + 1:02d}"
        with gate.slot(label):
            try:
                row = ask(28080, text)
            except (OSError, RuntimeError, ValueError) as exc:
                row = {
                    "code": type(exc).__name__,
                    "timings": {},
                    "event": "failure",
                    "refs": [],
                }
            gate.watch(row)
            for item in row["refs"]:
                item.pop("quote")
            row.update(key=label, question=text)
            return row

    with local_api(
        args.build / "api-after.exe",
        digest,
        base=args.base,
        key=secret,
        workers=args.workers,
    ):
        at = now()
        start = time.perf_counter_ns()
        with ThreadPoolExecutor(max_workers=gate.limit) as pool:
            rows = list(pool.map(capture, enumerate(tasks)))
        wall = (time.perf_counter_ns() - start) / 1e9
    require(secret not in json.dumps(rows, ensure_ascii=False), "检测到异常响应")
    activity = check_activity(gate.data(), [r["key"] for r in rows])
    save(
        args.out,
        {
            "api": digest,
            "at": at,
            "model": MODEL,
            "origin_sha": sha(host),
            "data": info,
            "activity": activity,
            "load": gate.data(),
            "seconds": wall,
            "rows": rows,
        },
    )
    print(
        "完成", activity, "请求成功", sum(r["code"] == "ok" for r in rows), flush=True
    )


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    for field in ("index", "build", "out"):
        cli.add_argument("--" + field, required=True, type=Path)
    cli.add_argument("--base", required=True)
    cli.add_argument("--workers", type=int, default=20)
    cli.add_argument("--gap", type=float, default=0.14)
    run(cli.parse_args())
