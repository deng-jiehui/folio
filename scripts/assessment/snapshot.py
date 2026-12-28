"""对搜索响应的所有公开字段取摘要。"""

import argparse
import json
import re
from pathlib import Path

from local import BENCH, ROOT, inventory, load, now, save, search, sha


def digest(page):
    return sha(
        json.dumps(
            page,
            sort_keys=True,
            ensure_ascii=False,
            separators=(",", ":"),
            allow_nan=False,
        )
    )


def hot_queries():
    source = ROOT / "scripts/scale/bench/workload.go"
    raw = source.read_text(encoding="utf-8")
    body = raw.split("var terms = []string{", 1)[1].split("}", 1)[0]
    words = re.findall(r'"([^"]+)"', body)
    if len(set(words)) != 32:
        raise ValueError("历史热词集已改变")
    return words


def workload():
    pairs = [(q, "") for q in hot_queries()]
    for item in load(BENCH / "topics.json"):
        pairs.extend((q, "") for q in item["queries"].values())
    pairs.extend([("", tag) for tag in ("数据库", "Git", "Linux", "容器")])
    pairs.extend(
        [
            ("docker", "容器"),
            ("mysql", "数据库"),
            ("git", "Git"),
            ("python", "Python"),
            ("go语言有什么特点", ""),
            ("zzznomatchxns271828", ""),
        ]
    )
    return pairs


def pages(requests, get, repeat=False):
    rows = []
    for query, tag in requests:
        cursor = ""
        for number in (1, 2):
            page = get(query, cursor=cursor, tag=tag)
            if repeat and get(query, cursor=cursor, tag=tag) != page:
                raise ValueError(f"重复访问结果变化 {query} {tag} 第 {number} 页")
            rows.append(
                {
                    "q": query,
                    "tag": tag,
                    "page": number,
                    "n": len(page["items"]),
                    "sha": digest(page),
                }
            )
            cursor = page.get("next_cursor", "")
            if not cursor:
                break
    return rows


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("out", type=Path)
    cli.add_argument("--repeat", action="store_true")
    args = cli.parse_args()
    info = inventory()
    results = pages(workload(), search, args.repeat)
    save(args.out, {**info, "rows": results, "end": now(), "repeated": args.repeat})
    print("已记录", len(results), "页")
