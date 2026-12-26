"""重新核对采集文件及清洗产物，只输出元数据和摘要，排除未选分片。"""

import argparse
import json
from pathlib import Path

import fetch


def summarize(parts):
    return {
        "files": len(parts),
        "download_bytes": sum(p["source"]["size"] for p in parts),
        "stage_bytes": sum(p["size"] for p in parts),
        "clean_text_bytes": sum(p["text_bytes"] for p in parts),
        "questions": sum(p["posts"] for p in parts),
        "answers": sum(p["answers"] for p in parts),
    }


def inspect(root, entries):
    parts = []
    for i, source in enumerate(entries, 1):
        raw = fetch.location(root, source["path"])
        ready = root / "ready" / f"{i:03}.jsonl"
        meta = json.loads(ready.with_suffix(".meta.json").read_text("utf-8"))
        if (
            meta["source"] != source
            or not fetch.verify(raw, source)
            or not fetch.verify(ready, meta)
        ):
            raise ValueError(f"第 {i} 个分片不一致")
        parts.append(
            {
                k: meta[k]
                for k in (
                    "source",
                    "sha256",
                    "size",
                    "posts",
                    "answers",
                    "text_bytes",
                )
            }
        )
    return parts


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    parts = inspect(fetch.ROOT, fetch.sources())
    meta = summarize(parts)
    with args.out.open("x", encoding="utf-8") as out:
        json.dump(dict(meta, shards=parts), out, indent=2)
        out.write("\n")
    print(meta)


if __name__ == "__main__":
    main()
