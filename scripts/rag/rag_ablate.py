"""在固定提示和同一组 远端模型参数下，仅替换归档资料。"""

import argparse
import json
import random
from concurrent.futures import ThreadPoolExecutor
from http.client import HTTPSConnection
from itertools import groupby
from pathlib import Path
from time import monotonic

from rag_remote import MODEL, WORKERS, Gate, check_activity, origin, token
from rag_trace import BASE, digest, load, require, save, sha, validate

# 复用上轮的固定指令、入参摘要和可见输出检查。
# isort: split
from language_pairs import payload as fixed_payload
from language_pairs import result, schedule
from local import now


def material(parts):
    return "\n\n".join(
        "\n".join(p["quote"] for p in group)
        for _, group in groupby(parts, key=lambda p: p["group"])
    )


def base_jobs():
    pages = {r["key"]: r for r in load(BASE / "chinese.json")["rows"]}
    entries = []
    for job in schedule():
        if job["arm"] != "short":
            continue
        hit = pages[job["key"] + "-zh.1"]
        require(
            hit["prompt"] == job["question"]
            and len(hit["sources"]) <= 1
            and hit["checks"] == [True] * len(hit["sources"]),
            "原始问题和 API 引文不匹配",
        )
        note = hit["sources"][0]["quote"] if hit["sources"] else ""
        entries.append(job | {"arm": "auto", "note": note})
    return entries


def design(packets):
    jobs = base_jobs()
    require({j["key"] + "-zh.1" for j in jobs} == packets.keys(), "问题数量有变")
    order = [True, False] * 15
    random.Random(20261227).shuffle(order)
    batch = []
    for first, original in zip(order, jobs, strict=True):
        parts = packets[original["key"] + "-zh.1"]
        validate(parts)
        old = original | {"arm": "old"}
        new = original | {"arm": "new", "note": material(parts)}
        batch.extend((old, new) if first else (new, old))
    return batch


def payload(item):
    return {**fixed_payload(item), "model": MODEL}


def fingerprint(item):
    return sha(json.dumps(payload(item), ensure_ascii=False, sort_keys=True))


def check(row, job):
    require(
        row["key"] == job["key"]
        and row["arm"] == job["arm"]
        and row["request"] == fingerprint(job),
        "问题、材料或请求有变",
    )


def check_profile(profile):
    require(
        profile["model"] == MODEL
        and profile["workers"] == WORKERS
        and len(profile["origin_sha"]) == 64
        and profile["timeout"] == 60,
        "对照服务设置不符",
    )


def generate(host, secret, job):
    conn = HTTPSConnection(host.removeprefix("https://"), timeout=60)
    try:
        conn.request(
            "POST",
            "/v1/chat/completions",
            body=json.dumps(payload(job)).encode(),
            headers={
                "Content-Type": "application/json",
                "Authorization": "Bearer " + secret,
            },
        )
        response = conn.getresponse()
        require(response.status == 200, f"HTTP {response.status}")
        data = json.loads(response.read(2 * 1024 * 1024))
        require(data.get("model") == MODEL, "服务返回的模型标识有变")
        answer = result(data)
        require(secret not in answer["text"], "不能保存含凭据的结果")
        return {**answer, "completion_tokens": data["usage"]["completion_tokens"]}
    finally:
        conn.close()


def capture(folder, source, host, secret):
    folder.mkdir(parents=True, exist_ok=False)
    destination = folder / "answers.json"
    packets = load(source)
    tasks = design(packets)
    gate = Gate(WORKERS, 0.25)
    profile = {
        "model": MODEL,
        "workers": WORKERS,
        "timeout": 60,
        "origin_sha": sha(host),
    }

    def pair(offset):
        rows = []
        for i in (offset, offset + 1):
            job = tasks[i]
            with gate.slot(job["key"] + "/" + job["arm"]):
                item = {
                    "key": job["key"],
                    "arm": job["arm"],
                    "at": now(),
                    "request": fingerprint(job),
                }
                start = monotonic()
                try:
                    item.update(generate(host, secret, job))
                except (OSError, ValueError, KeyError, TypeError) as error:
                    item.update(
                        event="failure", mode="chat", code=type(error).__name__, text=""
                    )
                gate.watch(dict(item, timings={"model_calls": 1}))
                item["ms"] = round(1000 * (monotonic() - start), 3)
                save(folder / "steps" / f"{i + 1:02}.json", item)
                print(i + 1, item["code"], flush=True)
                check(item, job)
                rows.append(item)
        return rows

    with ThreadPoolExecutor(max_workers=WORKERS) as executor:
        rows = [
            r for group in executor.map(pair, range(0, len(tasks), 2)) for r in group
        ]
    check_activity(gate.data(), [x["key"] + "/" + x["arm"] for x in tasks])
    save(
        destination,
        {
            "profile": profile,
            "end": now(),
            "selected": {k: digest(v) for k, v in packets.items()},
            "input": sha(source),
            "activity": gate.data(),
            "rows": rows,
        },
    )


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("source", type=Path)
    parser.add_argument("--base", required=True)
    args = parser.parse_args()
    capture(args.folder, args.source, origin(args.base), token())
