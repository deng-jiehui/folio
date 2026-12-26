"""采集固定版本的公开技术问答归档。每片校验原始长度和 LFS SHA-256。"""

import argparse
import hashlib
import json
import re
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from urllib.parse import urlsplit

import requests

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1] / "tmp" / "scale-01"
REV = "fe382c48856f4eae5d8402cd4aa9be55ee1e1ee0"
BASE = (
    "https://huggingface.co/datasets/HuggingFaceTB/"
    f"stackexchange_2025_md/resolve/{REV}/"
)
NAME = re.compile(
    r"[a-z]+(?:\.stackexchange)?\.com/train-\d{5}-of-\d{5}"
    r"\.parquet"
)


S3_HOST = "datasets-documentation.s3.eu-west-3.amazonaws.com"
S3 = f"https://{S3_HOST}/stackoverflow/parquet/posts/by_month/"


def is_month(name):
    return bool(
        re.fullmatch(
            r"stackoverflow\.com/by_month/20[0-9]{2}(?:0[1-9]|1[0-2])\.parquet",
            name,
        )
    )


def source_url(name):
    if is_month(name):
        return S3 + name.split("/")[-1]
    if NAME.fullmatch(name):
        return BASE + name
    raise ValueError("来源路径不在白名单中")


def location(root, name):
    if is_month(name):
        return root / "s3" / name.split("/")[-1]
    return root / "data" / name.replace("/", "--")


def sources(manifest=HERE / "sources.jsonl"):
    entries = []
    names = set()
    for line in manifest.read_text("utf-8").splitlines():
        row = json.loads(line)
        if (
            not (NAME.fullmatch(row["path"]) or is_month(row["path"]))
            or row["path"] in names
            or not re.fullmatch("[a-f0-9]{64}", row["sha256"])
            or not 0 < row["size"] < 2**30
        ):
            raise ValueError("归档清单有误")
        entries.append(row)
        names.add(row["path"])
    return entries


def verify(path, meta):
    if not path.is_file() or path.stat().st_size != meta["size"]:
        return False
    with path.open("rb") as stream:
        actual = hashlib.file_digest(stream, "sha256").hexdigest()
        return actual == meta["sha256"]


def transfer(session, meta, out):
    if out.exists():
        if not verify(out, meta):
            raise ValueError(f"{out.name} 校验失败，保留原文件")
        return
    part = out.with_suffix(out.suffix + ".part")
    size = meta["size"]
    start = part.stat().st_size if part.exists() else 0
    if start < size:
        headers = {"Accept-Encoding": "identity"}
        if start:
            headers["Range"] = f"bytes={start}-"
        with session.get(
            source_url(meta["path"]),
            timeout=(18, 90),
            headers=headers,
            stream=True,
        ) as res:
            url = urlsplit(res.url)
            host = url.hostname or ""
            if url.scheme != "https" or not (
                host in ("huggingface.co", S3_HOST) or host.endswith(".hf.co")
            ):
                raise ValueError("下载地址不属于归档服务")
            res.raise_for_status()
            if res.status_code == 206:
                expect = f"bytes {start}-{size - 1}/{size}"
                if res.headers.get("Content-Range") != expect:
                    raise ValueError("分段位置不匹配")
            elif res.status_code == 200:
                start = 0
            else:
                raise ValueError("异常响应")
            pos = start
            with part.open("ab" if start else "wb") as fp:
                for chunk in res.iter_content(512 * 1024):
                    pos += len(chunk)
                    if pos > size:
                        raise ValueError("归档长度超过清单")
                    fp.write(chunk)
    if part.stat().st_size < size:
        raise ValueError("下载不完整")
    if not verify(part, meta):
        part.rename(part.with_suffix(f".bad-{time.time_ns()}"))
        raise ValueError("临时文件校验失败，已隔离")
    part.rename(out)


def download(meta, data, attempts=8):
    out = location(data.parent, meta["path"])
    out.parent.mkdir(parents=True, exist_ok=True)
    started = time.monotonic()
    with requests.Session() as session:
        for attempt in range(attempts):
            try:
                transfer(session, meta, out)
                print(
                    "校验通过",
                    out.name,
                    meta["size"],
                    round(time.monotonic() - started, 2),
                    "s",
                    flush=True,
                )
                return True
            except (requests.RequestException, ValueError, OSError) as exc:
                # 避免把重定向 URL 中的临时签名写到日志。
                print(
                    "下载失败",
                    out.name,
                    attempt + 1,
                    type(exc).__name__,
                    getattr(
                        getattr(exc, "response", None), "status_code", None
                    ),
                    flush=True,
                )
                if out.exists() or attempt + 1 >= attempts:
                    break
                time.sleep(min(45, 2 ** (attempt + 1)))
    return False


def options(description, *, downloading=False):
    parser = argparse.ArgumentParser(description=description)
    parser.add_argument("--root", type=Path, default=ROOT)
    parser.add_argument(
        "--manifest", type=Path, default=HERE / "sources.jsonl"
    )
    parser.add_argument(
        "--start", type=int, default=1, help="第一片编号，从 1 开始"
    )
    parser.add_argument("--end", type=int, default=12, help="最后一片编号，含")
    parser.add_argument("--jobs", type=int, choices=range(1, 5), default=2)
    if downloading:
        parser.add_argument("--attempts", type=int, default=8)
    opts = parser.parse_args()
    if downloading and not 1 <= opts.attempts <= 60:
        parser.error("单片尝试次数限定为 1 到 60")
    items = sources(opts.manifest)
    if not 1 <= opts.start <= opts.end <= len(items):
        parser.error("超出清单范围")
    return opts, items[opts.start - 1 : opts.end]


if __name__ == "__main__":
    args, selection = options(__doc__, downloading=True)
    folder = args.root / "data"
    folder.mkdir(exist_ok=True, parents=True)
    with ThreadPoolExecutor(max_workers=args.jobs) as pool:
        result = list(
            pool.map(
                lambda item: download(item, folder, args.attempts), selection
            )
        )
    if not all(result):
        raise SystemExit("部分分片未通过校验，重新运行此命令可续传")
