"""只在旧标题逐字节构成新快照前缀时，复用经过校验的 E5 向量。"""

import argparse
import hashlib
import json
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "tech-community"))

from multilingual import DIM, MODEL_SHA, SCHEMA, sha256

CHUNK = 4 * 1024**2


def prefix_hash(path, length):
    digest = hashlib.sha256()
    with path.open("rb") as f:
        while length:
            block = f.read(min(CHUNK, length))
            if not block:
                raise ValueError("扩容快照过短")
            digest.update(block)
            length -= len(block)
        if not f.read(1):
            raise ValueError("没有新增标题")
    return digest.hexdigest()


def verified_copy(source, dest, expected):
    digest = hashlib.sha256()
    with source.open("rb") as src, dest.open("xb") as out:
        while data := src.read(CHUNK):
            digest.update(data)
            out.write(data)
    if digest.hexdigest() != expected:
        raise ValueError(f"{source.name} 摘要不符")


def extend(old, new, vector_sha):
    start = time.perf_counter()
    progress = json.loads((old / "progress.json").read_text("utf-8"))
    manifest = json.loads((old / "ready.json").read_text("utf-8"))
    origin = old / "titles.jsonl"
    snapshot = new / "titles.jsonl"
    rows = progress["rows"]
    config = progress["config"]
    offset = progress["offset"]
    if any(
        (new / name).exists()
        for name in ("vectors.f32", "versions.bin", "progress.json", "ready.json")
    ):
        raise FileExistsError("目标目录已有向量或编码进度")
    if (
        not progress.get("done")
        or rows < 1
        or progress != manifest["build"]
        or manifest["schema"] != SCHEMA
        or config["schema"] != SCHEMA
        or manifest["model"] != MODEL_SHA
        or manifest["dim"] != DIM
        or manifest["count"] != rows
        or offset != origin.stat().st_size
        or (old / "versions.bin").stat().st_size != 24 * rows
        or (old / "vectors.f32").stat().st_size != 4 * DIM * rows
        or sha256(origin) != config["snapshot"]
        or prefix_hash(snapshot, offset) != config["snapshot"]
    ):
        raise ValueError("原有标题快照或向量不满足安全复用条件")
    # 不使用硬链接，增量编码会写入向量和版本文件。
    verified_copy(old / "versions.bin", new / "versions.bin", manifest["keys_sha"])
    verified_copy(old / "vectors.f32", new / "vectors.f32", vector_sha)
    seed = {
        "config": {**config, "snapshot": sha256(snapshot)},
        "rows": rows,
        "offset": offset,
        "seconds": 0,
    }
    with (new / "progress.json").open("x", encoding="utf8") as out:
        json.dump(seed, out, indent=2)
    return {
        "rows": rows,
        "vector_sha256": vector_sha,
        "source": config["snapshot"],
        "prefix_bytes": offset,
        "snapshot": seed["config"]["snapshot"],
        "seconds": round(time.perf_counter() - start, 3),
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--old", type=Path, required=True)
    parser.add_argument("--new", type=Path, required=True)
    parser.add_argument("--vector-sha", required=True)
    args = parser.parse_args()
    print(json.dumps(extend(args.old, args.new, args.vector_sha.lower())))
