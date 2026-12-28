"""追溯中文查询结果高亮的具体来源。"""

import argparse
import html
import re
from collections import Counter
from pathlib import Path

from local import BENCH, PROOF, documents, inventory, load, save, search, sha
from scores import require


def tag_at(body, offset):
    lines = body[:offset].split("\n")
    line = body[body.rfind("\n", 0, offset) + 1 :].split("\n")[0].lstrip()
    if line.startswith(("[原问题](", "[回答](", "节选自 ")) or (
        "creativecommons.org/licenses/" in line and "](" in line
    ):
        return "credit"
    if sum(t.lstrip().startswith("```") for t in lines[:-1]) % 2 or line.startswith(
        ("//", "# ", "-- ", "/*", "* ")
    ):
        return "example"
    return "body"


def origin(body, highlighted):
    spans = re.split(r"</?em>", highlighted)
    if len(spans) < 3 or len(spans) % 2 == 0:
        return "unknown"
    raw = "".join(spans)
    if raw not in body:
        spans = [html.unescape(x) for x in spans]
        raw = "".join(spans)
    if not raw or body.count(raw) != 1:
        return "unknown"
    offset = body.index(raw)
    marks = set()
    for i, piece in enumerate(spans):
        if i % 2 and piece:
            marks.add(tag_at(body, offset))
        offset += len(piece)
    return marks.pop() if len(marks) == 1 else ("mixed" if marks else "unknown")


def capture():
    info = inventory()
    baseline = load(PROOF / "pool.json")["cases"]
    rows = []
    for topic in load(BENCH / "topics.json"):
        key = topic["key"]
        hits = search(topic["queries"]["zh"])["items"][:5]
        ids = [r["id"] for r in hits]
        require(ids == baseline[key]["pages"]["zh"][:5], "中文搜索顺序变化")
        docs = documents(ids, ["body"])
        for rank, hit in enumerate(hits, 1):
            text = hit.get("highlight", {}).get("body", "")
            rows.append(
                {
                    "topic": key,
                    "id": hit["id"],
                    "rank": rank,
                    "origin": origin(docs[hit["id"]]["body"], text),
                    "highlight_sha": sha(text),
                }
            )
    return {
        **info,
        "counts": dict(Counter(r["origin"] for r in rows)),
        "unique": len({r["id"] for r in rows}),
        "rows": rows,
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    data = capture()
    save(parser.parse_args().out, data)
    print(data["counts"], data["unique"])
