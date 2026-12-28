"""只访问隔离站，通过真实客户端连接记录搜索和流式解答。"""

import json
import re
import time
import uuid
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPConnection
from urllib.parse import urlencode

from runtime import ADDR, PORTS, require, sha

# isort: split
from dialog import matches, parse
from local import API


def elapsed(start):
    return round((time.perf_counter_ns() - start) / 1e6, 3)


def call(port, path, body=None, rid="", stream=None):
    require(port in PORTS and path.startswith(API), "非测量站")
    conn = HTTPConnection(ADDR, port, timeout=40)
    try:
        data = None if body is None else json.dumps(body).encode()
        conn.request(
            "GET" if data is None else "POST",
            path,
            body=data,
            headers={
                "X-Search-Request": rid,
                "Content-Type": "application/json",
            },
        )
        response = conn.getresponse()
        if response.status != 200:
            raise RuntimeError("HTTP " + str(response.status))
        if stream is not None:
            require(
                response.getheader("Content-Type", "").startswith("text/event-stream"),
                "应为事件流",
            )
            return events(response, rid, stream)
        size = 8 << 20
        payload = response.read(size + 1)
        require(len(payload) <= size, "响应过大")
        return json.loads(payload)
    finally:
        conn.close()


def search(port, query, rid="", cursor=""):
    path = API + "search?" + urlencode({"q": query, "tag": "", "cursor": cursor})
    start = time.perf_counter_ns()
    result = call(port, path, rid=rid)
    ms = elapsed(start)
    ids = [row["id"] for row in result["items"]]
    require(len(ids) == len(set(ids)) <= 20, "列表重复或过长")
    next_cursor = result.get("next_cursor") or ""
    return {
        "ids": ids,
        "ms": ms,
        "ranked": "~" in next_cursor,
        "cursor": next_cursor,
    }


def events(stream, request, ms):
    # 每读到一个完整 SSE 事件就记时。解析完毕即丢弃对话凭据。
    chunks = []
    size = 0
    clock = {"source_ms": None, "prose_ms": None, "total_ms": None}
    while True:
        header = stream.readline(256)
        if not header:
            break
        line = stream.readline(256 * 1024)
        size += len(header) + len(line)
        require(
            size < 2**20
            and header.startswith(b"event: ")
            and line.startswith(b"data: ")
            and stream.readline(4) in (b"\n", b"\r\n"),
            "流式响应格式错误",
        )
        stamp = ms()
        name = header[7:].strip().decode("ascii")
        data = json.loads(line[6:])
        require(
            data.get("request_id") == request and clock["total_ms"] is None,
            "响应标识或结束状态错误",
        )
        if name == "prose" and data["text"].strip() and clock["prose_ms"] is None:
            clock["prose_ms"] = stamp
        if name == "sources" and clock["source_ms"] is None:
            clock["source_ms"] = stamp
        chunks.append(header.rstrip() + b"\n" + line.rstrip() + b"\n\n")
        if name in ("done", "error"):
            clock["total_ms"] = stamp
    require(clock["total_ms"] is not None, "事件流没有正常终止")
    result, _ = parse(b"".join(chunks).decode("utf-8"), request)
    result.update(clock)
    return result


def references(port, row):
    sources = row.pop("sources")
    paras = row.pop("paragraphs")
    require(len(sources) == len(paras), "引文数量不一致")
    out = []
    for i, (src, para) in enumerate(zip(sources, paras, strict=True), 1):
        post = src["post_id"]
        rev = src["revision"]
        require(
            str(uuid.UUID(post)) == post and type(rev) is int and rev > 0,
            "来源或版本无效",
        )
        require(re.fullmatch(r"L[1-9][0-9]*", src["anchor"]), "来源锚点无效")
        path = API + f"posts/{post}/passages?revision={rev}"
        original = call(port, path)
        blocks = {b["anchor"]: b["text"] for b in original["blocks"]}
        ok = src["number"] == i and matches(src, para, blocks)
        out.append(
            {
                "post": post,
                "anchor": src["anchor"],
                "revision": rev,
                "sha": sha(src["quote"]),
                "ok": ok,
                "quote": src["quote"],
            }
        )
    return out


def ask(port, query):
    request_id = str(uuid.uuid4())
    body = {"request_id": request_id, "question": query, "tag": ""}
    with ThreadPoolExecutor(max_workers=1) as executor:
        start = time.perf_counter_ns()
        page = executor.submit(search, port, query, request_id)
        response = call(
            port, API + "search/answer", body, request_id, lambda: elapsed(start)
        )
        try:
            listing = page.result()
            response.update(
                ids=listing["ids"], list_ms=listing["ms"], ranked=listing["ranked"]
            )
        except (OSError, ValueError, RuntimeError) as error:
            response.update(ids=[], list_ms=None, list_error=type(error).__name__)
    # 客户端终结时间已确定，回查耗时不计入模型或传输时延。
    response["refs"] = references(port, response)
    return response
