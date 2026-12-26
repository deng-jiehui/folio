"""流式解出问题和回答，保留代码缩进和逐条署名。全局去重及截量在入库端执行。"""

import hashlib
import json
import re
import time
from concurrent.futures import ProcessPoolExecutor
from html import unescape
from html.parser import HTMLParser

import fetch
import monthly
import pyarrow.parquet as pq

LICENCES = {"CC BY-SA 2.5", "CC BY-SA 3.0", "CC BY-SA 4.0"}
COMMON = [
    "Id",
    "PostTypeId",
    "OwnerUserId",
    "UserDisplayName",
    "ContentLicense",
    "Body",
]
COLUMNS = (
    COMMON
    + ["Title", "Tags", "CreationDate"]
    + [
        f"Answers.list.element.{k}"
        for k in COMMON + ["ParentId", "IsAccepted", "Score"]
    ]
)
PRIVATE = re.compile(r"-----BEGIN [A-Z ]{0,40}PRIVATE KEY-----")
CONTROL = re.compile(
    r"[\0-\x08\x0b\x0c\x0e-\x1f\x7f\u202a-\u202e\u2066-\u2069]"
)
EMAIL = re.compile(r"[\w.+-]{1,128}@[\w.-]{1,160}\.[a-zA-Z]{2,}")
URL = re.compile(r"(?i)\b[\w+-]{1,16}://[^\s<>]+")
ADDRESS = re.compile(r"\b(?:\d{1,3}\.){3}\d{1,3}\b|\b(?:\+?86)?1[3-9]\d{9}\b")
SECRET = re.compile(
    r"(?i)\b(?:bearer|basic)\s+[a-z0-9_+./=-]+|"
    r"\b(?:sk-|gh[pousr]_|glpat-|AKIA)[a-z0-9_-]{10,}|"
    r"\b(?:token|secret|api[_-]?key|password|passwd|access[_-]?key|"
    r"authorization|cookie|密钥|密码)\s*['\"]?\s*[:=]\s*['\"]?"
    r"(?:(?:bearer|basic)\s+)?[^\s,;\"']+"
)
BOUNDARIES = {
    "br",
    "p",
    "div",
    "li",
    "ul",
    "ol",
    "blockquote",
    "h1",
    "h2",
    "h3",
    "h4",
    "h5",
    "h6",
    "table",
    "tr",
    "td",
    "th",
    "hr",
}
MASK = "[已脱敏]"


def redact(text):
    text = CONTROL.sub("", text)
    if "://" in text:
        text = URL.sub(
            lambda m: MASK if "?" in m[0] or "@" in m[0] else m[0], text
        )
    if "@" in text:
        text = EMAIL.sub(MASK, text)
    if "." in text or "1" in text:
        text = ADDRESS.sub(MASK, text)
    return SECRET.sub(MASK, text)


class TextParser(HTMLParser):
    """只取可见文字和代码。绝不解析外部实体或加载图片和链接目标。"""

    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.code = False
        self.hide = False
        self.buffer = []
        self.blocks = []

    def finish(self):
        text = "".join(self.buffer).replace("\r\n", "\n").replace("\r", "\n")
        self.buffer.clear()
        if self.code:
            text = text.strip("\n")
        else:
            text = " ".join(text.split())
        if text.strip():
            self.blocks.append({"text": redact(text), "code": self.code})

    def handle_data(self, data):
        if not self.hide:
            self.buffer.append(data)

    def handle_starttag(self, tag, attrs):
        if tag in {"script", "style"}:
            self.hide = True
        elif tag == "pre":
            self.finish()
            self.code = True
        elif not self.code and tag in BOUNDARIES:
            self.finish()

    def handle_endtag(self, tag):
        if tag in {"script", "style"}:
            self.hide = False
        elif tag == "pre":
            self.finish()
            self.code = False
        elif not self.code and tag in BOUNDARIES:
            self.finish()


def part(row):
    raw = row.get("Body") or ""
    licence = row.get("ContentLicense")
    if (
        not raw
        or len(raw) > 128 * 1024
        or PRIVATE.search(raw)
        or licence not in LICENCES
        or (row.get("Id") or 0) < 1
    ):
        return None
    parser = TextParser()
    parser.feed(raw)
    parser.close()
    parser.finish()
    if not parser.blocks or any(
        PRIVATE.search(b["text"]) for b in parser.blocks
    ):
        return None
    name = " ".join(unescape(row.get("UserDisplayName") or "").split())
    return {
        "id": row["Id"],
        "uid": row.get("OwnerUserId") or 0,
        "name": redact(name)[:80],
        "licence": licence,
        "accepted": bool(row.get("IsAccepted")),
        "blocks": parser.blocks,
    }


def thread(row, site):
    title = redact(" ".join(unescape(row.get("Title") or "").split()))
    if not title or row["PostTypeId"] != 1 or not row["CreationDate"]:
        return None
    question = part(row)
    if not question:
        return None
    parts = [question]
    answers = sorted(
        row.get("Answers") or [],
        reverse=True,
        key=lambda a: (bool(a.get("IsAccepted")), a.get("Score") or 0),
    )
    for answer in answers:
        if (
            answer.get("PostTypeId") == 2
            and answer.get("ParentId") == question["id"]
        ):
            item = part(answer)
            if item:
                parts.append(item)
    return {
        "title": title[:127] + "…" if len(title) > 128 else title,
        "site": site,
        "created": row["CreationDate"],
        "parts": parts,
        "tags": re.findall(r"<([^<>]{1,32})>", row.get("Tags") or "")[:8],
    }


def archive_questions(table):
    for batch in table.iter_batches(256, columns=COLUMNS, use_threads=False):
        yield from batch.to_pylist()


def write_shard(task):
    root, number, meta = task
    output = root / "ready" / f"{number:03}.jsonl"
    manifest = output.with_suffix(".meta.json")
    source = fetch.location(root, meta["path"])
    by_month = fetch.is_month(meta["path"])
    site = meta["path"].split("/")[0]
    if manifest.exists() and output.exists():
        saved = json.loads(manifest.read_text("utf-8"))
        if saved["source"] != meta or not fetch.verify(output, saved):
            raise ValueError(f"已有清洗文件校验失败 {number}")
        print("已验证", number, flush=True)
        return
    if not fetch.verify(source, meta):
        raise ValueError(f"第 {number} 片缺失或下载文件校验失败")
    start = time.monotonic()
    digest = hashlib.sha256()
    temp = output.with_suffix(".partial")
    info = dict(source=meta, rows=0, posts=0, answers=0, text_bytes=0)
    print("开始清洗", number, site, flush=True)
    with pq.ParquetFile(source) as table, temp.open("wb") as stream:
        rows = monthly.questions if by_month else archive_questions
        info["raw_rows"] = table.metadata.num_rows
        for row in rows(table):
            info["rows"] += 1
            record = thread(row, site)
            if not record:
                continue
            n = sum(
                len(block["text"].encode("utf-8"))
                for item in record["parts"]
                for block in item["blocks"]
            )
            if not 80 <= n <= 256 * 1024:
                continue
            data = (
                json.dumps(
                    record, ensure_ascii=False, separators=(",", ":")
                ).encode()
                + b"\n"
            )
            info["posts"] += 1
            info["answers"] += len(record["parts"]) - 1
            info["text_bytes"] += n
            digest.update(data)
            stream.write(data)
        if not by_month and info["rows"] != table.metadata.num_rows:
            raise RuntimeError("归档行数不符")
    info.update(size=temp.stat().st_size, sha256=digest.hexdigest())
    temp.replace(output)
    manifest.write_text(json.dumps(info, indent=2) + "\n", "utf-8")
    print(
        "完成清洗",
        number,
        info["posts"],
        info["text_bytes"],
        round(time.monotonic() - start, 2),
        "s",
        flush=True,
    )


if __name__ == "__main__":
    args, selection = fetch.options(__doc__)
    (args.root / "ready").mkdir(exist_ok=True, parents=True)
    tasks = [
        (args.root, num, entry)
        for num, entry in enumerate(selection, args.start)
    ]
    with ProcessPoolExecutor(max_workers=args.jobs) as pool:
        list(pool.map(write_shard, tasks))
