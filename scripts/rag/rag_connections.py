"""在原指定帖题集上将短连接改为四个复用的 HTTP 连接，其余检索参数相同。"""

import argparse
import json
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection, HTTPException
from pathlib import Path
from urllib.parse import urlencode

from rag_trace import BENCH, load, require, save, sha

# 从原始测量脚本读标题和计算名次。
# isort: split
from known import order_digest, rank, read_titles
from local import API, inventory, now

WORKERS = 4


class CountedConnection(HTTPConnection):
    def __init__(self):
        super().__init__("127.0.0.1", 28080, timeout=60)
        self.connections = 0

    def connect(self):
        self.connections += 1
        super().connect()


def one(conn, query, target):
    params = urlencode({"q": query, "tag": "", "cursor": ""})
    try:
        conn.request("GET", API + "search?" + params, headers={"X-Search-Request": ""})
        response = conn.getresponse()
        body = response.read(16 * 1024 * 1024)
        require(response.status == 200, f"HTTP {response.status}")
        ids = [p["id"] for p in json.loads(body)["items"]]
        require(len(ids) <= 20 and len(ids) == len(set(ids)), "搜索列表有误")
        return {"rank": rank(target, ids), "hits": len(ids), "order": order_digest(ids)}
    except (OSError, HTTPException, RuntimeError, KeyError, ValueError) as exc:
        conn.close()
        return {
            "rank": 0,
            "hits": 0,
            "error": type(exc).__name__,
            "errno": getattr(exc, "winerror", None) or getattr(exc, "errno", None),
        }


def block(batch):
    conn = CountedConnection()
    try:
        rows = {}
        for target, queries in batch:
            rows[target] = {
                "id": target,
                **{form: one(conn, q, target) for form, q in queries.items()},
            }
        return rows, conn.connections
    finally:
        conn.close()


def measure(output):
    require(not output.exists(), "不覆盖已有数据")
    source = BENCH / "manifest.json"
    meta = inventory()
    titles = read_titles(load(source)["picks"])
    batches = [list(titles.items())[i::WORKERS] for i in range(WORKERS)]
    with ThreadPoolExecutor(max_workers=WORKERS) as executor:
        runs = list(executor.map(block, batches))
    by_id = {k: v for batch, _ in runs for k, v in batch.items()}
    connects = sum(n for _, n in runs)
    require(len(titles) == len(by_id) == 1000, "题数有误")
    save(
        output,
        {
            **meta,
            "manifest": sha(source),
            "end": now(),
            "connections": connects,
            "rows": [by_id[k] for k in titles],
        },
    )
    print("复用连接复查", len(titles) * 3, "条，连接", connects)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    measure(parser.parse_args().output)
