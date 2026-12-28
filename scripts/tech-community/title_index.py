"""只在本机发布、读取由 build_titles 生成的可信索引。"""

import argparse
import json
import math
import struct
import time
import uuid
from pathlib import Path

from build_titles import save
from multilingual import DIM, MODEL_SHA, SCHEMA, Encoder, decode_row, sha256, verify

NEIGHBORS = 64
INDEX = "titles.faiss"
KEYS = "versions.bin"
OFFSETS = "offsets.bin"
SOURCE = "titles.jsonl"
MANIFEST = "ready.json"


def publish(directory: Path, threads: int):
    import faiss
    import numpy as np

    started = time.perf_counter()
    progress = directory / "progress.json"
    if not progress.is_file():
        raise ValueError("尚未生成标题向量")
    meta = json.loads(progress.read_text("utf-8"))
    count = meta["rows"]
    data = directory / "vectors.f32"
    keys = directory / KEYS
    if (
        not meta.get("done")
        or meta["config"]["schema"] != SCHEMA
        or count < 1
        or data.stat().st_size != count * DIM * 4
        or keys.stat().st_size != count * 24
    ):
        raise ValueError("快照不完整或编码器不兼容")
    verify(directory / "titles.jsonl", meta["config"]["snapshot"])
    if (directory / MANIFEST).exists():
        raise FileExistsError("索引已发布，请使用新目录")

    faiss.omp_set_num_threads(threads)
    matrix = np.memmap(data, mode="r", shape=(count, DIM), dtype="<f4")
    if count < 4000:
        index = faiss.IndexFlatIP(DIM)
        buckets, probes = 1, 1
    else:
        # 训练样本均匀覆盖整个快照。向量已归一化，用内积检索。
        buckets = min(2048, count // 48)
        probes = min(96, buckets)
        index = faiss.IndexIVFScalarQuantizer(
            faiss.IndexFlatIP(DIM),
            DIM,
            buckets,
            faiss.ScalarQuantizer.QT_8bit,
            faiss.METRIC_INNER_PRODUCT,
        )
        index.cp.spherical = True
        index.cp.seed = 2026
        index.cp.niter = 12
        index.nprobe = probes
        index.train(matrix[np.linspace(0, count - 1, buckets * 48, dtype=np.int64)])
    for pos in range(0, count, 32768):
        block = matrix[pos : pos + 32768]
        norms = np.linalg.norm(block, axis=1)
        if not np.isfinite(norms).all() or not np.allclose(norms, 1, atol=0.001):
            raise ValueError("遇到不完整或未归一化的向量")
        index.add(block)
    if index.ntotal != count:
        raise ValueError("索引条数与快照不符")
    temp = directory / (INDEX + ".tmp")
    faiss.write_index(index, str(temp))
    temp.replace(directory / INDEX)
    # 偏移表让重排只读取数十个标题，避免在内存中复制两百万个 Python 字符串。
    offset = 0
    with (
        (directory / SOURCE).open("rb") as src,
        (directory / OFFSETS).open("wb") as out,
    ):
        for line in src:
            out.write(struct.pack("<Q", offset))
            offset += len(line)
    if (directory / OFFSETS).stat().st_size != 8 * count:
        raise ValueError("标题偏移表与向量数量不符")
    manifest = {
        "engine": f"faiss-cpu-{faiss.__version__}",
        "schema": SCHEMA,
        "model": MODEL_SHA,
        "count": count,
        "dim": DIM,
        "buckets": buckets,
        "probes": probes,
        "build": meta,
        "index_sha": sha256(directory / INDEX),
        "keys_sha": sha256(keys),
        "offsets_sha": sha256(directory / OFFSETS),
        "bytes": sum(
            (directory / f).stat().st_size for f in (INDEX, KEYS, OFFSETS, SOURCE)
        ),
        "seconds": time.perf_counter() - started,
    }
    save(directory / MANIFEST, manifest)
    return manifest


class TitleIndex:
    def __init__(self, directory: Path, model: Path):
        import faiss

        meta = json.loads((directory / MANIFEST).read_text("utf-8"))
        if (
            meta["schema"] != SCHEMA
            or meta["model"] != MODEL_SHA
            or meta["dim"] != DIM
            or meta["count"] < 1
        ):
            raise ValueError("标题索引与本机模型不兼容")
        # 先校验字节再反序列化。清单与索引都必须来自本机受信任的构建目录。
        verify(directory / INDEX, meta["index_sha"])
        verify(directory / KEYS, meta["keys_sha"])
        self.source = directory / SOURCE
        verify(self.source, meta["build"]["config"]["snapshot"])
        verify(directory / OFFSETS, meta["offsets_sha"])
        self.offsets = (directory / OFFSETS).read_bytes()
        self.keys = (directory / KEYS).read_bytes()
        self.index = faiss.read_index(str(directory / INDEX))
        self.count = meta["count"]
        self.version = meta["index_sha"]
        if (
            len(self.offsets) != self.count * 8
            or len(self.keys) != 24 * self.count
            or self.index.ntotal != self.count
            or self.index.d != DIM
            or self.index.metric_type != faiss.METRIC_INNER_PRODUCT
            or not self.index.is_trained
        ):
            raise ValueError("标题索引与版本表不一致")
        self.encoder = Encoder(model, 2)

    def locate(self, key, revision):
        start, end = 0, self.count
        while start < end:
            mid = (start + end) // 2
            raw, version = struct.unpack_from("<16sQ", self.keys, mid * 24)
            if key == raw:
                if revision != version:
                    return None
                return struct.unpack_from("<Q", self.offsets, mid * 8)[0]
            if key > raw:
                start = mid + 1
            else:
                end = mid
        return None

    def read_titles(self, pairs):
        results = []
        with self.source.open("rb") as stream:
            for name, version in pairs:
                key = uuid.UUID(name).bytes
                pos = self.locate(key, version)
                if pos is None:
                    results.append(None)
                    continue
                stream.seek(pos)
                raw, revision, text = decode_row(stream.readline())
                if (raw, revision) != (key, version):
                    raise ValueError("快照和偏移表不一致")
                results.append(text)
        return results

    def related(self, text):
        return TitleIndex.related_many(self, [text], expanded=False)[0]

    def related_many(self, texts, *, expanded=True):
        import faiss

        if not 1 <= len(texts) <= 2 or any(
            not isinstance(text, str) or not text.strip() or len(text) > 1024
            for text in texts
        ):
            raise ValueError("无效输入")
        faiss.omp_set_num_threads(1)
        vectors = self.encoder.encode(texts, query=True)
        options = {}
        # 只在新版批量路径扩大候选范围，逐请求传参，不改共享索引或旧客户端的参数。
        if expanded and hasattr(self.index, "nlist"):
            probes = min(self.index.nlist, max(192, self.index.nprobe))
            options["params"] = faiss.SearchParametersIVF(nprobe=probes)
        scores, hits = self.index.search(vectors, min(NEIGHBORS, self.count), **options)
        if len(hits) != len(texts) or len(scores) != len(texts):
            raise ValueError("召回批次不完整")
        return [
            TitleIndex.decode_neighbors(self, score, hit)
            for score, hit in zip(scores, hits, strict=True)
        ]

    def decode_neighbors(self, scores, hits):
        rows = []
        for score, pos in zip(scores, hits, strict=True):
            if pos < 0:
                continue
            if not math.isfinite(score) or pos >= self.count:
                raise ValueError("非法召回项")
            key, revision = struct.unpack_from("<16sQ", self.keys, 24 * int(pos))
            rows.append(
                {
                    "id": str(uuid.UUID(bytes=key)),
                    "revision": revision,
                    "score": round(float(score), 6),
                }
            )
        return sorted(rows, key=lambda r: (-r["score"], r["id"]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--index", required=True, type=Path)
    parser.add_argument("--threads", type=int, default=4)
    args = parser.parse_args()
    if args.threads < 1:
        parser.error("线程数必须为正")
    print(json.dumps(publish(args.index, args.threads), indent=2))


if __name__ == "__main__":
    main()
