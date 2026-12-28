"""以首轮已冻结的列表复查选段。只归档行号和摘要，不复制文章。"""

import argparse
import json
from pathlib import Path

from blog_cases import OUT, cases
from runtime import load, require, sha

# isort: split
from local import save

# 观察错题后选的开发样本，不能解释为独立测试集。
SAMPLE = [
    "B03",
    "D1.zh",
    "B14",
    "B25",
    "B19",
    "B04",
    "B32",
    "B18",
    "B17",
    "B24",
    "B30",
    "B02",
    "B34",
    "B21",
    "S2.zh",
    "B26",
    "G4.en",
    "B22",
    "S1.en",
    "S1.zh",
    "G4.zh",
    "B05",
]


def online(folder):
    return {
        r["key"]: r
        for r in load(folder / "rag/answers.json")["rows"]
        if r["arm"] == "after"
    }


def rank_input():
    page = online(OUT)
    by_key = {q.key: q.question for q in cases()}
    return {
        "rows": [
            {"key": key, "prompt": by_key[key], "ids": page[key]["ids"]}
            for key in SAMPLE
        ]
    }


def digest_block(record):
    parts, sources = [], []
    for label, subject, part in zip(
        record["labels"] or [],
        record["topics"] or [],
        record["selected"] or [],
        strict=True,
    ):
        parts.append(
            [
                label,
                subject,
                part["post_id"],
                part["revision"],
                part["anchor"],
                part["heading"],
                part["quote"],
            ]
        )
        sources.append(
            {
                "post": part["post_id"],
                "revision": part["revision"],
                "anchor": part["anchor"],
                "quote_sha": sha(part["quote"]),
            }
        )
    data = json.dumps(parts, ensure_ascii=False, separators=(",", ":"))
    # 与 Go encoding/json 生成摘要时的 HTML 转义一致。
    for char in "<>&\u2028\u2029":
        data = data.replace(char, f"\\u{ord(char):04x}")
    require(sha(data) == record["digest"], "原句摘要与行号不一致")
    return {"digest": sha(data), "sources": sources}


def extract(path):
    rows = [json.loads(b) for b in path.read_bytes().splitlines()]
    require([r["key"] for r in rows] == SAMPLE, "开发题集顺序不符")
    return {r["key"]: digest_block(r) for r in rows}


def verify(data, final):
    result = {}
    for key, folder in [("initial", OUT), ("final", final)]:
        measured = online(folder)
        replay = data[key]
        require(set(replay) == set(SAMPLE), "回放题集有变")
        result[key] = [
            name
            for name in SAMPLE
            if replay[name]["digest"] == measured[name]["timings"].get("archive_digest")
        ]
    require(result["initial"] == SAMPLE, "无法还原首轮选段")
    result["changed"] = [
        key
        for key in SAMPLE
        if data["initial"][key]["digest"] != data["final"][key]["digest"]
    ]
    return result


def main():
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("action", choices=["input", "publish", "verify"])
    cli.add_argument("--out", type=Path, required=True)
    cli.add_argument("--initial", type=Path)
    cli.add_argument("--final", type=Path)
    args = cli.parse_args()
    if args.action == "input":
        save(args.out, rank_input())
        return
    if args.action == "publish":
        if not args.initial or not args.final:
            cli.error("两次回放记录均必需")
        data = {"initial": extract(args.initial), "final": extract(args.final)}
        data["comparison"] = verify(data, args.out.parent)
        save(args.out, data)
    data = load(args.out)
    expected = verify(data, args.out.parent)
    require(data["comparison"] == expected, "回放与实测不符")
    print("首轮吻合、复测吻合、前后改变", [len(v) for v in expected.values()])


if __name__ == "__main__":
    main()
