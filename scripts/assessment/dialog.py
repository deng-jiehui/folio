"""在真实应用上采集搜索页和多轮解答，凭据只留在当前进程内。"""

import argparse
import json
import re
import time
import uuid
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from local import (
    API,
    BENCH,
    documents,
    inventory,
    load,
    now,
    request,
    save,
    search,
    sha,
)

TOPICS = BENCH / "topics.json"


def pool(key, source, pages):
    """先按题去重和打散，判读时隐藏原查询、检索名次及来源提示。"""
    ids = {source}
    for rows in pages.values():
        ids.update(rows[:5])
    return sorted(ids, key=lambda item: sha(key + "|" + item))


def parse(stream, expected):
    prose, sources, paras = [], [], []
    terminal = None
    for block in stream.strip().split("\n\n"):
        event, line = block.split("\n", 1)
        name = event.removeprefix("event: ")
        data = json.loads(line.removeprefix("data: "))
        if data.get("request_id") != expected or terminal is not None:
            raise ValueError("事件编号错误或出现多次终结")
        if name == "prose":
            prose.append(data["text"])
        elif name == "sources":
            sources.extend(data["sources"])
        elif name == "paragraph":
            paras.append({"text": data["text"], "citations": data["citations"]})
        elif name in ("error", "done"):
            terminal = (name, data)
        elif name != "status":
            raise ValueError("未知 SSE 事件")
    if not terminal:
        raise ValueError("缺少终结事件")
    name, end = terminal
    return {
        "event": name,
        "mode": end.get("mode"),
        "code": end.get("code"),
        "text": "".join(prose),
        "timings": end.get("timings", {}),
        "sources": sources,
        "paragraphs": paras,
    }, end.get("continuation", "")


def matches(src, para, blocks):
    link = f"/post/{src['post_id']}?revision={src['revision']}#{src['anchor']}"
    return bool(
        src["quote"]
        and src["revision"] > 0
        and src["url"] == link
        and para.get("citations") == [src["number"]]
        and para["text"].endswith(src["quote"])
        and src["quote"] in blocks.get(src["anchor"], "")
    )


def check_references(answer):
    sources = answer["sources"]
    paras = answer["paragraphs"]
    checks = []
    for i in range(max(len(paras), len(sources))):
        if i >= min(len(paras), len(sources)):
            checks.append(False)
            continue
        src = sources[i]
        path = f"posts/{src['post_id']}/passages?revision={src['revision']}"
        try:
            page = request(API + path)
            blocks = {b["anchor"]: b["text"] for b in page["blocks"]}
            ok = src["number"] == i + 1 and matches(src, paras[i], blocks)
        except (ValueError, RuntimeError, OSError):
            ok = False
        checks.append(ok)
    return checks


def turn(q, follow="", token=""):
    rid = str(uuid.uuid4())
    body = {
        "request_id": rid,
        "question": q,
        "tag": "",
        "follow_up": follow,
        "continuation": token,
    }
    with ThreadPoolExecutor(max_workers=1) as worker:
        # 复现 Web 首轮列表与回答并发，续答只向问答端点发送历史。
        page = None if follow else worker.submit(search, q, rid)
        raw = request(API + "search/answer", body, stream=True)
        result, next_token = parse(raw, rid)
        if page:
            result["ids"] = [r["id"] for r in page.result()["items"]]
    result["checks"] = check_references(result)
    return result, next_token


def origin(doc):
    hit = re.search(r"\[原问题\]\((https://[a-z.]+/q/\d+)\)", doc["body"])
    if not hit:
        raise ValueError("未找到该帖来源")
    return hit[1]


def collect(topics, path):
    result = {**inventory(), "topics": sha(TOPICS), "cases": {}}
    for entry in topics:
        key = entry["key"]
        pages = {
            form: [r["id"] for r in search(q)["items"]]
            for form, q in entry["queries"].items()
        }
        ids = pool(key, entry["post"], pages)
        found = documents(ids, ["body", "visible"])
        if not all(found[x]["visible"] for x in ids):
            raise ValueError("出现不可见候选")
        links = [origin(found[x]) for x in ids]
        if links[ids.index(entry["post"])] != entry["source"]:
            raise ValueError("标注来源与原文不符")
        result["cases"][key] = {"pages": pages, "pool": ids, "links": links}
    result["end"] = now()
    save(path, result)


def sessions(mode, topics):
    if mode in ("facts", "chinese"):
        styles = ("zh",) if mode == "chinese" else ("mix", "en")
        for entry in topics:
            for style in styles:
                yield entry["key"] + "-" + style, [entry["queries"][style]]
    elif mode == "titles":
        for entry in topics:
            doc = documents([entry["post"]], ["title"])[entry["post"]]
            yield entry["key"], [doc["title"]]
    else:
        for case in load(BENCH / (mode + ".json")):
            yield case["key"], case["prompts"]


def paced_start(last, interval, clock=time.monotonic, pause=time.sleep):
    current = clock()
    if last is not None and (delay := last + interval - current) > 0:
        pause(delay)
        current = clock()
    return current


def capture(mode, topics, path, interval_ms=0, *, observed=None):
    common = mode in ("facts", "chinese", "titles")
    source = TOPICS if common else BENCH / (mode + ".json")
    info = {**inventory(), "mode": mode, "questions": sha(source)}
    if interval_ms < 0:
        raise ValueError("请求间隔不能为负")
    if interval_ms:
        info["interval_ms"] = interval_ms
    path.mkdir(parents=True, exist_ok=False)
    rows = []
    last = None
    for key, prompts in sessions(mode, topics):
        token = ""
        for i, prompt in enumerate(prompts):
            label = f"{key}.{i + 1}"
            last = paced_start(last, interval_ms / 1000)
            entry = {"key": label, "at": now(), "prompt": prompt}
            try:
                if i and not token:
                    raise ValueError("上轮没有凭据")
                response, token = turn(prompts[0], prompt if i else "", token)
                entry.update(response)
            except (OSError, ValueError, RuntimeError) as exc:
                entry.update(
                    event="failure",
                    code=type(exc).__name__,
                    text="",
                    checks=[],
                    sources=[],
                    timings={},
                )
                token = ""
            rows.append(entry)
            save(path / f"{label}.json", entry)
            if observed is not None:
                observed(entry)
            print(
                label,
                entry["event"],
                entry["code"],
                len(entry["text"]),
                "引用",
                len(entry["sources"]),
                flush=True,
            )
    save(path / "result.json", {**info, "end": now(), "rows": rows})


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "mode",
        choices=[
            "pool",
            "facts",
            "titles",
            "context",
            "unknown",
            "code",
            "example",
            "chinese",
        ],
    )
    parser.add_argument("out", type=Path)
    parser.add_argument(
        "--interval-ms", type=int, default=0, help="仅控制相邻问答开始时间的最短间隔"
    )
    args = parser.parse_args()
    topics = load(TOPICS)
    if args.mode == "pool":
        collect(topics, args.out)
    else:
        capture(args.mode, topics, args.out, args.interval_ms)


if __name__ == "__main__":
    main()
