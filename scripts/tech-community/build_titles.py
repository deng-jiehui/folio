"""只读导出公开帖，分块生成可恢复的标题向量。索引目录仅用于本地实验。"""

import argparse
import json
import os
import re
import struct
import subprocess
import time
from itertools import islice
from pathlib import Path

from multilingual import DIM, SCHEMA, Encoder, decode_row, encode_rows, sha256

SQL = b"""
SELECT JSON_ARRAY(LOWER(HEX(id)), revision, title, tags)
FROM posts
WHERE visibility='public' AND deleted_at IS NULL AND hidden_at IS NULL
ORDER BY id;
"""
MYSQL = (
    'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -uroot --quick --batch '
    "--raw --skip-column-names --default-character-set=utf8mb4 folio"
)
BLOCK = 4096


def save(path, data):
    temp = path.with_suffix(".pending")
    temp.write_text(json.dumps(data, sort_keys=True, indent=2) + "\n", encoding="utf-8")
    temp.replace(path)


def export_stream(lines, path, expected):
    last = b""
    count = 0
    partial = path.with_suffix(".part")
    with partial.open("wb") as file:
        for line in lines:
            key, _, _ = decode_row(line)
            if key <= last:
                raise ValueError("快照 ID 重复或无序")
            last = key
            file.write(line)
            count += 1
    if not count or (expected is not None and count != expected):
        raise ValueError(f"导出数量异常 {count}，期望 {expected}")
    partial.replace(path)
    return count


def export(index, container, expected):
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,100}", container):
        raise ValueError("无效容器名")
    path = index / "titles.jsonl"
    if path.exists() or (index / "progress.json").exists():
        raise FileExistsError("快照已存在，请另建目录")
    with subprocess.Popen(
        ["docker", "exec", "-i", container, "sh", "-c", MYSQL],
        stdin=subprocess.PIPE,
        stdout=subprocess.PIPE,
    ) as proc:
        proc.stdin.write(SQL)
        proc.stdin.close()
        pending = index / "titles.export"
        count = export_stream(proc.stdout, pending, expected)
        if proc.wait():
            raise RuntimeError("读取快照失败")
    pending.replace(path)
    print(f"已导出 {count} 条公开标题，SHA256 {sha256(path)}", flush=True)


def resume(path, length):
    if length and (not path.is_file() or path.stat().st_size < length):
        raise ValueError("临时文件短于进度记录，请从新目录重建")
    file = path.open("a+b")
    file.truncate(length)
    file.seek(length)
    return file


def make_vectors(index, model, threads, batch):
    source = index / "titles.jsonl"
    progress = index / "progress.json"
    config = {
        "schema": SCHEMA,
        "snapshot": sha256(source),
        "batch": batch,
        "block": BLOCK,
        "threads": threads,
    }
    state = (
        json.loads(progress.read_text("utf-8"))
        if progress.exists()
        else {
            "config": config,
            "offset": 0,
            "rows": 0,
            "seconds": 0,
        }
    )
    if config != state["config"]:
        raise ValueError("快照或编码参数已变化，请使用新目录")
    encoder = Encoder(model, threads)
    began = time.perf_counter()
    previous = state["seconds"]
    with (
        source.open("rb") as lines,
        resume(index / "vectors.f32", state["rows"] * 4 * DIM) as vectors,
        resume(index / "versions.bin", state["rows"] * 24) as versions,
    ):
        lines.seek(state["offset"])
        while chunk := list(islice(lines, BLOCK)):
            rows = [decode_row(line) for line in chunk]
            matrix = encode_rows(encoder, [r[2] for r in rows], batch)
            vectors.write(matrix.astype("<f4", copy=False).tobytes())
            versions.write(b"".join(struct.pack("<16sQ", k, v) for k, v, _ in rows))
            for file in (vectors, versions):
                file.flush()
                os.fsync(file.fileno())
            state["offset"] = lines.tell()
            state["rows"] += len(rows)
            state["seconds"] = previous + time.perf_counter() - began
            save(progress, state)
            print(
                f"{state['rows']} 条，{state['rows'] / state['seconds']:.1f} 条/秒",
                flush=True,
            )
    if not state["rows"]:
        raise ValueError("没有可用的公开标题")
    state["done"] = True
    save(progress, state)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("stage", choices=["export", "encode"])
    parser.add_argument("--index", type=Path, required=True)
    parser.add_argument("--container")
    parser.add_argument("--expected", type=int)
    parser.add_argument("--model", type=Path)
    parser.add_argument("--threads", type=int, default=6)
    parser.add_argument("--batch", type=int, default=64)
    args = parser.parse_args()
    args.index.mkdir(parents=True, exist_ok=True)
    if args.stage == "export" and args.container:
        export(args.index, args.container, args.expected)
    elif args.stage == "encode" and args.model and args.threads > 0 and args.batch > 0:
        make_vectors(args.index, args.model, args.threads, args.batch)
    else:
        parser.error("export 需 --container，encode 需 --model 和正的批量、线程数")


if __name__ == "__main__":
    main()
