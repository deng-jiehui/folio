"""对照在线原文摘要还原模型输入。只保存命中的短句和许可，丢弃没有送入模型的原文候选。"""

import argparse
import json
import sys
from itertools import batched, groupby
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parents[1]
for folder in ("assessment", "relevance"):
    sys.path.insert(0, str(SCRIPTS / folder))

from compare import BENCH, OUT, load, save, sha
from credits import anchored_credit
from local import documents
from scores import require

RUNS = OUT.parent / "rag"
BOOK = BENCH.parent / "rag"
ARMS = ("control", "after")
BASE = RUNS / "control"
PART = ("post_id", "revision", "anchor", "heading", "quote")
FIELDS = ("group", "topic", *PART)


def subject(key):
    return key.partition("-")[0]


def pick(item):
    return {k: item[k] for k in PART}


def encoded(parts):
    # 与 Go 的 JSON 字符串转义保持一致，禁止按空格、换行或标点归一化。
    raw = json.dumps(parts, ensure_ascii=False, separators=(",", ":"))
    for char in "<>&\u2028\u2029":
        raw = raw.replace(char, f"\\u{ord(char):04x}")
    return sha(raw)


def part_id(key, doc):
    return encoded([subject(key), *pick(doc).values()])


def digest(rows):
    return encoded([[p[k] for k in FIELDS] for p in rows])


def validate(rows):
    anchors = set()
    versions = {}
    for i, (group, parts) in enumerate(groupby(rows, lambda p: p["group"]), 1):
        seq = list(parts)
        require(group == i <= 3 and 1 <= len(seq) <= 2, "组数或原文顺序有误")
        require(
            sum(len(p["quote"]) + 4 for p in seq) <= 300
            and len({(p["post_id"], p["heading"]) for p in seq}) == 1,
            "跨回答拼接或超过原文上限",
        )
        for part in seq:
            key, version = part["post_id"], part["revision"]
            anchor = (key, part["anchor"])
            require(
                part["quote"].strip()
                and version > 0
                and versions.setdefault(key, version) == version
                and anchor not in anchors,
                "引用为空、重复或同一帖版本不一致",
            )
            anchors.add(anchor)


def agree(row, rows):
    meta = row["timings"]
    visible = meta.get("archive_choice", 0)
    validate(rows)
    require(
        rows
        and meta["archive_digest"] == digest(rows)
        and rows[-1]["group"] == meta["archive_windows"]
        and 0 <= visible <= meta["archive_windows"],
        "回放与 API 实际选中的证据摘要不同",
    )
    group = [pick(p) for p in rows if p["group"] == visible]
    shown = [pick(s) for s in row["sources"]]
    # 明确记录两项建议时，只能从同文同版同节的两个原始组各取一句。
    extra = meta.get("archive_secondary", 0)
    if extra:
        require(
            0 < visible < extra <= meta["archive_windows"] and len(shown) == 2,
            "补充引用组号或数量有误",
        )
        chosen = [
            p
            for p in rows
            if any(
                p["group"] == number and pick(p) == sentence
                for number, sentence in zip((visible, extra), shown, strict=True)
            )
        ]
        require(
            len(chosen) == 2
            and len(
                {
                    (p["post_id"], p["revision"], p["heading"], p["topic"])
                    for p in chosen
                }
            )
            == 1
            and sum(len(p["quote"]) + 4 for p in chosen) <= 300,
            "不得跨文、跨节、改写或颠倒原句",
        )
        return
    # 其他情况每组最多两段，只允许展示同组的有序子集。
    require(
        bool(visible) == bool(shown)
        and (shown == group or (len(shown) == 1 and shown[0] in group)),
        "页面原句有误",
    )


def candidates(filename):
    found = {}
    with filename.open("r", encoding="utf-8-sig") as reader:
        for line in reader:
            item = json.loads(line)
            key = item["key"]
            parts = [
                dict(pick(p), group=n, topic=topic)
                for p, n, topic in zip(
                    item["selected"] or [],
                    item["labels"] or [],
                    item["topics"] or [],
                    strict=True,
                )
            ]
            validate(parts)
            require(key not in found and digest(parts) == item["digest"], key)
            found[key] = parts
    require(len(found) == 90, "离线候选不完整")
    return found


def rows_for(path):
    items = {}
    for name in ("facts", "chinese"):
        for row in load(path / f"{name}.json")["rows"]:
            require(row["key"] not in items, "题号重复")
            items[row["key"]] = row
    require(len(items) == 90, "主问题数量变化")
    return items


def verify_archive(packets):
    origins = {}
    ids = sorted({p["post_id"] for parts in packets.values() for p in parts})
    for keys in batched(ids, 30):
        origins.update(
            documents(
                list(keys),
                ["visible", "post_id", "revision", "blocks", "body"],
            )
        )
    for parts in packets.values():
        for p in parts:
            doc = origins[p["post_id"]]
            credit = anchored_credit(doc["blocks"], p)
            require(
                doc["visible"]
                and doc["post_id"] == p["post_id"]
                and doc["revision"] == p["revision"]
                and p["quote"] in doc["body"]
                and credit in doc["body"],
                "候选不在本次实验的可见原文中",
            )
            p["credit"] = credit


def validate_all(answers, packets):
    expected = {
        key for key, row in answers.items() if row["timings"].get("archive_digest")
    }
    require(expected == packets.keys(), "遗漏或增加了材料")
    for key in expected:
        agree(answers[key], packets[key])
        require(all(p["credit"].startswith("[原回答]") for p in packets[key]), key)


def recover(row, extended, primary):
    meta = row["timings"]
    # 超时或缺少检索线索时，线上模型只能使用首屏。无论走哪条路径都要核对有序摘要。
    if primary is not None and (
        meta.get("body_fallback")
        or not meta.get("body_ms")
        and not meta.get("body_added")
    ):
        chosen = primary
    else:
        chosen = extended
    agree(row, chosen)
    return chosen


def capture(path, raw, fallback=None):
    recorded = candidates(raw)
    primary = candidates(fallback) if fallback is not None else {}
    answers = rows_for(path)
    require(
        answers.keys() == recorded.keys()
        and (not primary or primary.keys() == answers.keys()),
        "回放题号有变",
    )
    packets = {}
    for key, row in answers.items():
        if row["timings"].get("archive_digest"):
            try:
                packets[key] = recover(row, recorded[key], primary.get(key))
            except ValueError as error:
                raise ValueError(f"{key} 摘要或来源不符") from error
    verify_archive(packets)
    validate_all(answers, packets)
    save(path / "packets.json", packets)
    print("证据摘要与在线记录一致", len(packets), "题")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    parser.add_argument("raw", type=Path)
    parser.add_argument("--primary", type=Path)
    args = parser.parse_args()
    capture(args.folder, args.raw, args.primary)
