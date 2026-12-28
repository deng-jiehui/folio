"""在旧归档中为引用原句、标题补齐出处和授权信息，不复制整篇帖子。"""

import argparse
import re
from pathlib import Path

from local import BENCH, PROOF, documents, load, save, sha

CREDIT = re.compile(
    r"^\[原(?:问题|回答)\]\(https://[a-z.]+/[aq]/\d+\) · .+ · "
    r"\[CC BY-SA [234]\.[05]\]\(https://creativecommons.org/licenses/by-sa/"
    r"[234]\.[05]/\)$",
    re.MULTILINE,
)


def credit(body, quote=None):
    if quote is not None and body.count(quote) != 1:
        raise ValueError("引文原位有歧义，请人工定位")
    start = body.index(quote) + len(quote) if quote is not None else 0
    match = CREDIT.search(body, start)
    if not match:
        raise ValueError("原文缺署名")
    return match[0]


def anchored_credit(blocks, source):
    """以跳转锚点为准，避免把问题中重复的代码算给提问者。"""
    where = [i for i, block in enumerate(blocks) if block["anchor"] == source["anchor"]]
    if len(where) != 1 or not source["quote"]:
        raise ValueError("引文锚点缺失或重复")
    index = where[0]
    heading = source.get("heading", "")
    if (
        source["quote"] not in blocks[index]["text"]
        or blocks[index].get("heading", "") != heading
    ):
        raise ValueError("引用段落内容或分节不符")
    for block in blocks[index:]:
        if block.get("heading", "") != heading:
            break
        match = CREDIT.search(block["text"])
        if match:
            return match[0]
    raise ValueError("引用所在节缺少署名")


def collect(proof=PROOF):
    entries = load(BENCH / "topics.json")
    titles = load(proof / "titles.json")["rows"]
    origins = {entry["post"] for entry in entries}
    refs = {}
    for name in ("facts", "chinese", "titles", "unknown", "context", "code", "example"):
        for row in load(proof / (name + ".json"))["rows"]:
            for num, source in enumerate(row["sources"], 1):
                key = f"{name}/{row['key']}/{num}"
                refs[key] = source
                origins.add(source["post_id"])
    posts = documents(
        sorted(origins), ["title", "body", "visible", "revision", "blocks"]
    )
    if len(posts) != len(origins) or not all(p["visible"] for p in posts.values()):
        raise ValueError("缺少可见来源")
    questions, citations = {}, {}
    for topic, row in zip(entries, titles, strict=True):
        doc = posts[topic["post"]]
        attribution = credit(doc["body"])
        if doc["title"] != row["prompt"] or topic["source"] not in attribution:
            raise ValueError("原题归属不符")
        questions[topic["key"]] = attribution
    for key, source in refs.items():
        doc = posts[source["post_id"]]
        if source["revision"] != doc["revision"] or doc["title"] != source["title"]:
            raise ValueError("引用版本或标题发生变化")
        author = anchored_credit(doc["blocks"], source)
        if source["quote"] not in doc["body"] or author not in doc["body"]:
            raise ValueError("引用或署名不在原始正文中")
        citations[key] = {
            "source": author,
            "quote_sha": sha(source["quote"]),
        }
    return {
        "titles": questions,
        "citations": citations,
        "note": "引文来自 Stack Exchange 公开归档，已脱敏并转换格式。"
        "原帖及相应作者、许可与链接按题号和引用顺序列出。",
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    parser.add_argument("--proof", type=Path, default=PROOF)
    args = parser.parse_args()
    record = collect(args.proof)
    save(args.out, record)
    print("题目", len(record["titles"]), "引文", len(record["citations"]))
