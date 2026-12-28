"""通过本机 HTTP 接口，在全部分片上测量目标帖子能否找回。"""

import argparse
import json
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from local import ROOT, documents, inventory, load, now, save, search, sha, stable_id
from ranking import anchor_metrics, variants


def offsets(size, count):
    return [size * (2 * i + 1) // (2 * count) for i in range(count)]


def rank(target, ids):
    return ids.index(target) + 1 if target in ids else 0


def order_digest(ids):
    return sha("\n".join(ids))


def choose():
    """按文件字节等距取样，再只按资格、入库情况过滤，禁止根据排名选题。"""
    ready = ROOT / "tmp/scale-01/ready"
    seen = set()
    picks = []
    for index in range(1, 26):
        path = ready / f"{index:03}.jsonl"
        size = path.stat().st_size
        if size != load(path.with_suffix(".meta.json"))["size"]:
            raise ValueError(f"分片 {index} 文件大小不匹配")
        with path.open("rb") as stream:
            for pos in offsets(size, 40):
                stream.seek(pos)
                stream.readline()
                # 末尾存在达到 5 GiB 后未导入的题目，顺延或回到开头。
                for _ in range(5000):
                    line = stream.readline()
                    if not line:
                        stream.seek(0)
                        continue
                    row = json.loads(line)
                    target = stable_id(row)
                    if not variants(row["title"]) or target in seen:
                        continue
                    doc = documents([target], ["title", "visible"]).get(target)
                    if not doc or not doc["visible"] or doc["title"] != row["title"]:
                        continue
                    picks.append(
                        {
                            "shard": index,
                            "offset": stream.tell() - len(line),
                            "id": target,
                            "site": row["site"],
                            "title_sha": sha(row["title"]),
                        }
                    )
                    seen.add(target)
                    break
                else:
                    raise ValueError("候选不足")
    return picks


def read_titles(picks):
    output = {}
    for start in range(0, len(picks), 100):
        group = picks[start : start + 100]
        docs = documents([r["id"] for r in group], ["title", "visible"])
        for row in group:
            doc = docs[row["id"]]
            if sha(doc["title"]) != row["title_sha"] or not doc["visible"]:
                raise ValueError("题目发生变化")
            output[row["id"]] = variants(doc["title"])
    return output


def measure(target, forms):
    record = {}
    for key, query in forms.items():
        try:
            page = search(query)
            ids = [p["id"] for p in page["items"]]
            record[key] = {
                "rank": rank(target, ids),
                "hits": len(ids),
                "order": order_digest(ids),
            }
        except (OSError, ValueError, RuntimeError) as exc:
            record[key] = {"rank": 0, "hits": 0, "error": type(exc).__name__}
    return {"id": target, **record}


def main():
    cmd = argparse.ArgumentParser(description=__doc__)
    cmd.add_argument("mode", choices=("sample", "measure"))
    cmd.add_argument("manifest", type=Path)
    cmd.add_argument("--out", type=Path)
    args = cmd.parse_args()
    info = inventory()
    if args.mode == "sample":
        save(args.manifest, {**info, "picks": choose(), "frozen": now()})
        return
    if not args.out or args.out.exists():
        raise ValueError("需要新的 --out 文件")
    picks = load(args.manifest)["picks"]
    titles = read_titles(picks)
    with ThreadPoolExecutor(max_workers=4) as pool:
        rows = list(pool.map(measure, titles, titles.values()))
    save(args.out, {**info, "manifest": sha(args.manifest), "end": now(), "rows": rows})
    for key in ("title", "partial", "keywords"):
        print(
            key,
            anchor_metrics([row[key]["rank"] for row in rows]),
            "errors",
            sum("error" in r[key] for r in rows),
        )


if __name__ == "__main__":
    main()
