"""冻结的题面、意图分组和已知文章编号。"""

import hashlib
import json
import random
from dataclasses import dataclass
from urllib.parse import urlsplit

from runtime import ROOT, load, require, sha

# isort: split
from local import BENCH, stable_id

BOOK = ROOT / "bench/blog"
OUT = ROOT / "docs/tech-community/evidence/blog"
FROZEN = "5e0aa6366ebc09c2db5c507bbd433d456a7250bdacb6c2b45fe6a064a55396f3"
ARMS = ("before", "after")
SEED = 20261227


@dataclass(frozen=True)
class Question:
    key: str
    cluster: str
    family: str
    lang: str
    question: str
    post: str
    facts: tuple
    origin: str = ""
    published: str = ""
    specific: bool = False


def check_freeze():
    path = BOOK / "frozen.json"
    require(sha(path) == FROZEN, "冻结清单变更")
    for name, checksum in load(path).items():
        require(sha(ROOT / name) == checksum, "冻结文件变更 " + name)


def cases():
    check_freeze()
    rows = []
    for obj in load(BENCH / "topics.json"):
        for lang, text in obj["queries"].items():
            key = obj["key"]
            rows.append(
                Question(
                    f"{key}.{lang}",
                    key,
                    "topic",
                    lang,
                    text,
                    obj["post"],
                    tuple(obj["facts"]),
                    obj["source"],
                )
            )
    for b in load(BOOK / "recent.json"):
        rows.append(
            Question(
                b["key"],
                b["key"],
                "blog",
                b["site"],
                b["question"],
                b["post"],
                tuple(b["facts"]),
                b["source"],
                b["published"],
                b["specific"],
            )
        )
    for u in load(BENCH / "unknown.json"):
        cluster, family = u["key"].split("-")
        rows.append(
            Question(
                u["key"], cluster, family, "zh", u["prompts"][0], "", (u["expected"],)
            )
        )
    require(len(rows) == len({r.key for r in rows}) == 146, "题目缺失或重复")
    require(len({r.question for r in rows}) == 146, "题面重复")
    return rows


def search_cases():
    rows = [q for q in cases() if q.post]
    for row in load(ROOT / "bench/relevance/transfer.json"):
        key = f"T{row['shard']:02d}"
        rows.append(Question(key, key, "transfer", "zh", row["q"], row["id"], ()))
    require(len(rows) == len({r.key for r in rows}) == 151, "找帖题缺失或重复")
    return rows


def pairs(questions, seed=SEED):
    rng = random.Random(seed)
    entries = list(questions)
    rng.shuffle(entries)
    for n, item in enumerate(entries):
        for arm in ARMS[:: 1 if n % 2 == 0 else -1]:
            yield arm, item


def blog_id(url, date):
    # 与 Go 导入器一致。完整 URL 在本地键计算后即不再用于生成。
    ident = int(sha(url)[:16], 16) >> 1
    return stable_id(
        {
            "site": "blog/" + urlsplit(url).netloc,
            "created": date,
            "parts": [{"id": ident}],
        }
    )


def check_articles(source, meta):
    expected = {v["source"]: v for v in load(BOOK / "recent.json")}
    result = {}
    digest = hashlib.sha256()
    total = count = 0
    with source.open("rb") as stream:
        for raw in stream:
            digest.update(raw)
            article = json.loads(raw)
            count += 1
            total += article["bytes"]
            url = article["url"]
            if url not in expected:
                continue
            ref = expected.pop(url)
            require(
                sha(article["title"]) == ref["title_sha"]
                and article["published"] == ref["published"]
                and blog_id(url, article["published"]) == ref["post"]
                and all(
                    sha(article["blocks"][int(key)]["text"]) == value
                    for key, value in ref["passages"].items()
                ),
                "博客题与原文不符 " + ref["key"],
            )
            result[ref["key"]] = {
                "row": count,
                "sha": sha(raw),
                "segments": len(ref["passages"]),
            }
    require(
        not expected
        and count == meta["posts"]
        and total == meta["text_bytes"]
        and digest.hexdigest() == meta["sha256"]
        and source.stat().st_size == meta["size"],
        "博客数据变化或缺少题源",
    )
    return result
