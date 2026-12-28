"""小规模、等提问的 API 试验。记录可见内容，绝不落盘请求头或原始响应。"""

import argparse
import json
import random
import re
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import httpx

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "rag"))

from rag_remote import MODEL, origin, token
from rag_trace import BASE, load, require, save, sha

TESTS = [
    "Go 里往已关闭的 channel 发送值会发生什么？如何避免？",
    "Python 列表切片复制后，为什么修改里面的嵌套字典会影响原列表？",
    "JavaScript 如何等待一批任务全部结束，并保留每一个失败的原因？",
    "Go 中 sync.Once 能不能在同一个实例上反复执行闭包？",
    "Linux 如何只输出普通文件最后 20 行，并继续看新增行？",
    "Redis 的 TTL 命令返回 -1 和 -2 分别表示什么？",
    "HTTP 204 和 304 为什么都没有正文，含义有什么不同？",
    "PostgreSQL 的 count(*) 与 count(col) 对空值的处理一样吗？",
    "TypeScript 中 unknown 为何通常比 any 更安全？",
    "Docker 里 COPY 和 ADD 处理本地 tar 包有什么差别？",
    "Python 怎么把字典按值降序排列并保持值相等时的原顺序？",
    "git log 如何只显示最近三个提交的简短哈希和标题？",
]
EFFORTS = ("default", "low", "none")
ADVICE = "用中文准确直接回答。先给关键结论，再用两三句话解释，必要时给出一条可用写法。不要写思考过程。"


def check_host(base):
    host = origin(base)
    require(sha(host) == load(BASE / "runtime.json")["origin_sha"], "实验站点有变化")
    return host


def request_one(endpoint, client, job, *, prompt=None, advice=ADVICE, limit=512):
    task, option = job
    payload = {
        "model": MODEL,
        "messages": [
            {"role": "system", "content": advice},
            {"role": "user", "content": prompt or TESTS[task]},
        ],
        "stream_options": {"include_usage": True},
        "stream": True,
        "max_tokens": limit,
        "temperature": 0,
        "top_p": 0.85,
    }
    if option != "default":
        payload["reasoning_effort"] = option
    start = time.perf_counter_ns()
    record = {"task": task, "effort": option, "ok": False, "text": ""}

    def ms():
        return round((time.perf_counter_ns() - start) / 1e6, 3)

    try:
        with client.stream("POST", endpoint, json=payload) as reply:
            record["status"] = reply.status_code
            record["headers_ms"] = ms()
            if reply.status_code != 200:
                return record
            size = 0
            stopped = False
            for line in reply.iter_lines():
                size += len(line)
                if size > 2**20:
                    break
                if not line.startswith("data:"):
                    continue
                data = line[5:].strip()
                if data == "[DONE]":
                    record["ok"] = stopped and bool(record["text"].strip())
                    break
                msg = json.loads(data)
                if "model" in msg:
                    record["model_match"] = msg["model"] == MODEL
                if msg.get("usage"):
                    for key in ("prompt_tokens", "completion_tokens"):
                        n = msg["usage"].get(key)
                        if type(n) is int:
                            record[key] = n
                for part in msg.get("choices", []):
                    stopped = stopped or part.get("finish_reason") == "stop"
                    content = part.get("delta", {}).get("content") or ""
                    if content:
                        if content.strip():
                            record.setdefault("token_ms", ms())
                        record["text"] += content
                        if re.search(r"[。！？\n]", content):
                            record.setdefault("sentence_ms", ms())
                        if "\n" in content:
                            record.setdefault("line_ms", ms())
    except (httpx.HTTPError, ValueError, KeyError, TypeError) as error:
        record["error"] = type(error).__name__
    finally:
        record["total_ms"] = ms()
        if record.get("ok"):
            record.setdefault("line_ms", ms())
            record.setdefault("sentence_ms", ms())
    return record


def run(base, dest, tasks):
    require(not dest.exists(), "试验文件已存在")
    start = check_host(base)
    key = token()
    rows = []
    trials = list(EFFORTS)
    rng = random.Random(44122)
    with (
        httpx.Client(
            headers={"Authorization": "Bearer " + key},
            timeout=30,
            trust_env=False,
            follow_redirects=False,
        ) as client,
        ThreadPoolExecutor(max_workers=3) as pool,
    ):

        def call(job):
            return request_one(base + "/chat/completions", client, job)

        for i in range(tasks):
            rng.shuffle(trials)
            batch = list(pool.map(call, [(i, eff) for eff in trials]))
            rows.extend(batch)
            print(
                i,
                [(r["effort"], r.get("status"), r.get("total_ms")) for r in batch],
                flush=True,
            )
            if any(r.get("status") in (401, 403, 429) for r in batch):
                break
            trials = [r["effort"] for r in batch if r["ok"]]
            if "default" not in trials or len(trials) < 2:
                break
    if key in json.dumps(rows, ensure_ascii=False):
        raise RuntimeError("上游返回异常")
    save(
        dest,
        {
            "origin_sha": sha(start),
            "model": MODEL,
            "concurrency": 3,
            "rows": rows,
            "prompts": TESTS[:tasks],
            "instruction": ADVICE,
        },
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", required=True)
    parser.add_argument("--out", required=True, type=Path)
    parser.add_argument(
        "--tasks", choices=range(1, len(TESTS) + 1), type=int, default=12
    )
    args = parser.parse_args()
    run(args.base, args.out, args.tasks)
