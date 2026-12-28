"""在已完成导入的隔离库上交错测试两个真实 API 进程。无生成调用。"""

import argparse
import hashlib
import json
import random
import re
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from threading import Event, Lock

from answers import origin, reachable
from blog_build import servers, validate
from blog_cases import ARMS, BENCH, FROZEN, SEED, blog_id, pairs, search_cases
from blog_http import elapsed, search
from runtime import health, load, now, require, sha, volume

# isort: split
from known import order_digest, rank, read_titles
from local import documents, save

LEVELS = (1, 4, 12, 24, 40)
TRIALS = 160
TAIL_SIZE = len(LEVELS) * TRIALS


def checked_directory(args):
    info = volume(args.index, args.source.with_suffix(".jsonl.meta.json"))
    require(sha_file(args.source) == info["blog_sha"], "与导入文件不符")
    build = validate(args.build)
    args.out.mkdir(parents=True, exist_ok=False)
    save(args.out / "run.json", {"data": info, "build": build, "protocol": FROZEN})
    return info


def sha_file(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def probe(port, query, target="", cursor=""):
    start = time.perf_counter_ns()
    try:
        page = search(port, query, cursor=cursor)
        ids = page["ids"]
        return {
            "ms": page["ms"],
            "rank": rank(target, ids),
            "hits": len(ids),
            "order": order_digest(ids),
            "ranked": page["ranked"],
        }, page
    except (RuntimeError, ValueError, OSError) as error:
        return {
            "ms": elapsed(start),
            "rank": 0,
            "hits": 0,
            "error": type(error).__name__,
            "ranked": False,
            "order": order_digest([]),
        }, {"ids": [], "cursor": ""}


def paired(pages, routes):
    for p in routes.values():
        for query in ("HTTP client timeout", "如何设置请求超时时间"):
            search(p, query)
    result = {arm: [] for arm in ARMS}
    for i, (arm, case) in enumerate(pairs(pages)):
        port = routes[arm]
        x, page = probe(port, case.question, case.post)
        y, again = probe(port, case.question, case.post)
        row = {
            "key": case.key,
            "first": x,
            "repeat": y,
            "items": page["ids"],
            "equal": page["ids"] == again["ids"],
            "sequence": i,
        }
        if i // 2 % 5 == 0 and page["cursor"]:
            other, second = probe(port, case.question, case.post, page["cursor"])
            row["continuation"] = other
            row["duplicates"] = len(set(page["ids"]) & set(second["ids"]))
        result[arm].append(row)
        if i % 50 == 0:
            print("交错首屏与复查", i, now(), flush=True)
    return result


def anchors(routes):
    picks = load(BENCH / "manifest.json")["picks"]
    queries = read_titles(picks)
    result = {arm: [] for arm in ARMS}

    def task(item):
        index, (target, forms) = item
        rows = {arm: {"id": target} for arm in ARMS}
        for name, query in forms.items():
            for arm in ARMS[:: 1 if index % 2 == 0 else -1]:
                rows[arm][name] = probe(routes[arm], query, target)[0]
        return rows

    with ThreadPoolExecutor(max_workers=4) as pool:
        for i, records in enumerate(pool.map(task, enumerate(queries.items()))):
            for arm, row in records.items():
                result[arm].append(row)
            if (i + 1) % 100 == 0:
                print("旧帖", i + 1, now(), flush=True)
    return result


def long_tail(source, count=TAIL_SIZE):
    # 从未参与问答的文章按 URL 摘要取样。每个并发档各一半中文、一半英文。
    require(count > 0 and count % 2 == 0, "需要成对抽取中英文标题")
    seen = {q.post for q in search_cases()}
    raw = {"cn": [], "dev": []}
    with source.open("rb") as s:
        for line in s:
            item = json.loads(line)
            site = "dev" if item["source"] == "dev" else "cn"
            title = item["title"]
            if not 9 <= len(title) <= 95:
                continue
            if bool(re.search(r"[\u4e00-\u9fff]", title)) != (site == "cn"):
                continue
            if site == "dev" and len(re.findall("[a-zA-Z]{2,}", title)) < 4:
                continue
            post = blog_id(item["url"], item["published"])
            if post not in seen:
                raw[site].append((sha(item["url"]), post, sha(title)))
    ids = []
    for left, right in zip(sorted(raw["cn"]), sorted(raw["dev"])):
        ids.extend((left, right))
        if len(ids) >= count:
            break
    require(len(ids) == count, "长尾博客不足")
    out = []
    for i in range(0, len(ids), 50):
        part = ids[i : i + 50]
        rows = documents([k for _, k, _ in part], ["title", "visible"])
        for j, (_, key, digest) in enumerate(part):
            doc = rows[key]
            require(
                doc["visible"] and sha(doc["title"]) == digest, "题目与数据库不一致"
            )
            out.append((key, doc["title"], key, j % 2 == 0))
    return out


def es_stats():
    data = health(29200, "/folio_posts_read/_stats/search,request_cache")["_all"][
        "total"
    ]
    return {
        key: data[family][key]
        for family, fields in [
            (
                "search",
                (
                    "query_total",
                    "query_time_in_millis",
                    "fetch_total",
                    "fetch_time_in_millis",
                ),
            ),
            ("request_cache", ("hit_count", "miss_count", "evictions")),
        ]
        for key in fields
    }


def difference(before, after):
    require(
        before.keys() == after.keys()
        and all(type(v) is int and 0 <= before[k] <= v for k, v in after.items()),
        "统计计数回退或丢失，检查是否发生重启",
    )
    return {k: v - before[k] for k, v in after.items()}


def transport_check(host, start, clock=None, reach=reachable):
    # 只建立经证书验证的 TLS 连接，不发送请求正文、API 密钥或其他 HTTP 数据。
    if clock is None:

        def clock():
            return elapsed(start)

    began = clock()
    ok = reach(host)
    return {"ok": ok, "begin_ms": began, "end_ms": clock()}


def workload(port, jobs, concurrency, host=None):
    require(1 <= concurrency <= 40 and len(jobs) == TRIALS, "测量负载错误")

    counter = Lock()
    started = Event()
    active = peak = 0

    def task(job):
        nonlocal active, peak
        key, q, target, cn = job
        with counter:
            active += 1
            peak = max(peak, active)
            if active == concurrency:
                started.set()
        try:
            row, _ = probe(port, q, target)
            return {"key": key, "cn": cn, **row}
        finally:
            with counter:
                active -= 1

    def observe():
        started.wait(timeout=1.0)
        with counter:
            n = active
        return {"active": n, **transport_check(host, start)}

    initial = es_stats()
    with (
        ThreadPoolExecutor(max_workers=concurrency) as pool,
        ThreadPoolExecutor(max_workers=1) as watch,
    ):
        at = now()
        start = time.perf_counter_ns()
        trace = watch.submit(observe) if host else None
        rows = list(pool.map(task, jobs))
        wall = elapsed(start)
        final = es_stats()
        check = trace.result() if trace else None
    return {
        "concurrency": concurrency,
        "peak": peak,
        "start": at,
        "transport": check,
        "seconds": wall / 1000,
        "rows": rows,
        "start_counters": initial,
        "end_counters": final,
        "es": difference(initial, final),
    }


def sweep(routes, pages, source, path, host=None):
    rng = random.Random(SEED)
    hot = []
    for lang in ("zh", "mix", "en", "cn", "dev"):
        selected = [r for r in pages if r.lang == lang and r.family != "transfer"]
        for row in rng.sample(selected, 4):
            hot.append((row.key, row.question, row.post, row.lang != "en"))
    warm = {}
    for arm, port in routes.items():
        warm[arm] = [
            dict(key=k, **probe(port, text, target)[0]) for k, text, target, _ in hot
        ]
    save(path / "warm.json", warm)
    tail = long_tail(source)
    for index, level in enumerate(LEVELS):
        hotset = hot * (TRIALS // len(hot))
        rng.shuffle(hotset)
        for j, (kind, tasks) in enumerate(
            [
                ("hot", hotset),
                ("unique", tail[index * TRIALS : (index + 1) * TRIALS]),
            ]
        ):
            for arm in ARMS[:: 1 if (index + j) % 2 == 0 else -1]:
                data = workload(routes[arm], tasks, level, host)
                save(path / f"{kind}-{level}-{arm}.json", data)
                print(
                    kind,
                    level,
                    arm,
                    round(data["seconds"], 2),
                    sum("error" in x for x in data["rows"]),
                    flush=True,
                )


def main(args):
    info = checked_directory(args)
    pages = search_cases()
    with servers(args.build) as routes:
        save(args.out / "paired.json", paired(pages, routes))
        if not args.paired_only:
            save(args.out / "known.json", anchors(routes))
            sweep(
                routes,
                pages,
                args.source,
                args.out,
                origin(args.tls_base) if args.tls_base else None,
            )
    final = volume(args.index, args.source.with_suffix(".jsonl.meta.json"))
    require(
        all(v == final[k] for k, v in info.items() if k != "at"), "测量期间语料有变"
    )
    save(args.out / "complete.json", final)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    for field in ("build", "index", "source", "out"):
        parser.add_argument("--" + field, required=True, type=Path)
    parser.add_argument("--paired-only", action="store_true")
    parser.add_argument(
        "--tls-base", help="可选，测量期间单路复查同一授权站点的 TLS 连通性"
    )
    main(parser.parse_args())
