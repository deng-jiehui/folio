"""用独立开发题核实远程生成、上下文续接和来源回查，不进入正式评分。"""

import argparse
import json
import time
from pathlib import Path

from blog_build import validate
from blog_http import elapsed
from runtime import MODEL, local_api, now, require, sha, volume

# isort: split
from dialog import turn
from local import save
from rag_remote import origin, token

QUESTIONS = (
    "go语言有什么特点",
    "上面说的并发有什么好处？以同时查询三个城市的天气为例说明，不用写代码。",
)


def run(args):
    base = args.base
    key = token()
    require(not args.out.exists(), "记录已存在")
    runtime = validate(args.build)
    data = volume(args.index, args.meta)
    digest = runtime["binaries"]["after"]
    rows = []
    with local_api(args.build / "api-after.exe", digest, base=base, key=key):
        suffix = ""
        for n, q in enumerate(QUESTIONS):
            start = time.perf_counter_ns()
            result, suffix = turn(QUESTIONS[0], q if n else "", suffix)
            clock = elapsed(start)
            require(
                suffix
                and result["event"] == "done"
                and result["code"] == "ok"
                and result["mode"] == "chat"
                and result["timings"]["model_calls"] == 1
                and result["text"].strip()
                and all(result["checks"]),
                "实际对话未完成或来源回查失败",
            )
            rows.append(
                {
                    "at": now(),
                    "question": q,
                    "answer": result["text"],
                    "stats": result["timings"],
                    "client_with_checks_ms": clock,
                    "verified": len(result["checks"]),
                }
            )
            print("通过", n + 1, len(result["text"]), clock, flush=True)
    require(key not in json.dumps(rows, ensure_ascii=False), "模型响应异常")
    save(
        args.out,
        {
            "data": data,
            "api": digest,
            "model": MODEL,
            "origin_sha": sha(origin(base)),
            "rows": rows,
        },
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--build", required=True, type=Path)
    parser.add_argument("--index", required=True, type=Path)
    parser.add_argument("--meta", type=Path)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument("--base", required=True)
    run(parser.parse_args())
