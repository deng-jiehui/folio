"""用初始四个分片复核标题检索、详情和连续翻页。输出不包含原文及账户资料。"""

import argparse
import hashlib
import json
import re
import uuid
from datetime import datetime
from itertools import islice
from pathlib import Path

import fetch
import requests


def post_id(row):
    source = row["parts"][0]["id"]
    seed = f"stack-v1/{row['site']}/{source}".encode()
    created = datetime.fromisoformat(row["created"])
    ms = int(created.timestamp()) * 1000 + created.microsecond // 1000
    value = bytearray(ms.to_bytes(6) + hashlib.sha256(seed).digest()[:10])
    value[6] = (value[6] & 15) | 112
    value[8] = (value[8] & 63) | 128
    return str(uuid.UUID(bytes=bytes(value)))


def fixtures(root):
    # 固定起始 1 万帖。每个站各取 25 个原题、80 个不同的短查询。
    titles = []
    phrases = {}
    for index in range(1, 5):
        file = root / "ready" / f"{index:03}.jsonl"
        with file.open(encoding="utf-8") as stream:
            rows = [json.loads(line) for line in islice(stream, 2500)]
        titles.extend(rows[::100])
        chosen = 0
        for row in rows:
            words = re.findall(r"\b[a-zA-Z]{3,24}\b", row["title"].lower())
            if len(words) < 4:
                continue
            phrase = " ".join(words[-4:])
            if phrase not in phrases:
                phrases[phrase] = True
                chosen += 1
            if chosen >= 80:
                break
    if len(titles) != 100 or len(phrases) != 320:
        raise ValueError("抽样不足")
    return titles, list(phrases)


def read(session, url, **params):
    result = session.get(
        url, params=params, timeout=(3, 15), allow_redirects=False
    )
    if result.status_code != 200:
        raise ValueError(f"接口 {url} 返回 {result.status_code}")
    return result


def check(base, titles):
    ranks = []
    details = 0
    with requests.Session() as client:
        client.trust_env = False
        for i, row in enumerate(titles):
            pid = post_id(row)
            data = read(client, base + "/search", q=row["title"]).json()
            found = [item["id"] for item in data["items"]]
            ranks.append(found.index(pid) + 1 if pid in found else 0)
            if i % 5 != 0:
                continue
            post = base + "/posts/" + pid
            detail = read(client, post).json()
            if detail["title"] != row["title"] or detail["revision"] != 1:
                raise ValueError("已发布详情与原始记录不符")
            body = read(client, post + "/content", revision=1).content.decode()
            for j, part in enumerate(row["parts"]):
                kind = "q" if not j else "a"
                url = f"https://{row['site']}/{kind}/{part['id']}"
                if url not in body or part["licence"] not in body:
                    raise ValueError("归档缺少原帖链接或许可")
            mismatch = client.get(
                post + "/content?revision=2", timeout=5, allow_redirects=False
            )
            if mismatch.status_code != 409:
                raise ValueError("错误版本未被拒绝")
            details += 1
        ids = set()
        cursor = ""
        for _ in range(10):
            data = read(
                client, base + "/search", q="linux", cursor=cursor
            ).json()
            for item in data["items"]:
                if item["id"] in ids:
                    raise ValueError("相邻页有重复 ID")
                ids.add(item["id"])
            cursor = data["next_cursor"]
            if not cursor:
                break
        control = read(
            client, base + "/search", q="zzznomatchxns271828"
        ).json()
        if control["items"]:
            raise ValueError("无匹配控制项出现结果")
    return dict(
        queries=len(ranks),
        top1=ranks.count(1),
        top20=sum(bool(x) for x in ranks),
        ranks=ranks,
        verified_details=details,
        wrong_version_blocked=details,
        unique_paged_items=len(ids),
        negative_control_empty=True,
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--root", type=Path, default=fetch.ROOT)
    parser.add_argument("--port", type=int, default=28080)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    titles, phrases = fixtures(args.root)
    (args.root / "unique.json").write_text(json.dumps(phrases), "utf-8")
    results = check(f"http://127.0.0.1:{args.port}/api/v1", titles)
    with args.out.open("x", encoding="utf-8") as fp:
        json.dump(results, fp, indent=2)
    results.pop("ranks")
    print(results)


if __name__ == "__main__":
    main()
