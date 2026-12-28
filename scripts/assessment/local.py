"""仅访问本机隔离实验库。"""

import hashlib
import json
import re
import uuid
from datetime import UTC, datetime
from http.client import HTTPConnection
from pathlib import Path
from urllib.parse import urlencode

ROOT = Path(__file__).resolve().parents[2]
BENCH = ROOT / "bench/assessment"
PROOF = ROOT / "docs/tech-community/evidence/assessment"
ES = "/folio_posts_read/"
API = "/api/v1/"


def load(path):
    return json.loads(Path(path).read_text(encoding="utf-8-sig"))


def sha(value):
    if isinstance(value, Path):
        value = value.read_bytes()
    if isinstance(value, str):
        value = value.encode()
    return hashlib.sha256(value).hexdigest()


def save(path, data):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("x", encoding="utf-8", newline="\n") as out:
        json.dump(data, out, ensure_ascii=False, separators=(",", ":"), allow_nan=False)
        out.write("\n")


def now():
    return datetime.now(UTC).isoformat(timespec="milliseconds")


def stable_id(row):
    """与 scripts/scale/loader/record.go 一致，使用公开题号和发布时间。"""
    key = f"stack-v1/{row['site']}/{row['parts'][0]['id']}"
    stamp = datetime.fromisoformat(row["created"])
    millis = int(stamp.timestamp()) * 1000 + stamp.microsecond // 1000
    raw = bytearray(millis.to_bytes(6, "big") + bytes.fromhex(sha(key))[:10])
    raw[6] = raw[6] & 15 | 112
    raw[8] = raw[8] & 63 | 128
    return str(uuid.UUID(bytes=bytes(raw)))


def request(path, data=None, headers=None, stream=False):
    """固定回环端口，不跟随重定向，不接收外部凭据。"""
    route = path.split("?")[0]
    if route in (ES + "_search", ES + "_mget", ES + "_count"):
        port = 29200
    elif route in (API + "search", API + "search/answer") or re.fullmatch(
        r"/api/v1/posts/[a-f0-9-]{36}/passages", route
    ):
        port = 28080
    else:
        raise ValueError("仅允许隔离实验站的检索、回查和问答")
    conn = HTTPConnection("127.0.0.1", port, timeout=60)
    try:
        body = json.dumps(data).encode() if data is not None else None
        conn.request(
            "POST" if body else "GET",
            path,
            body=body,
            headers={"Content-Type": "application/json", **(headers or {})},
        )
        res = conn.getresponse()
        if res.status != 200:
            raise RuntimeError(f"本机 {port} HTTP {res.status}")
        buf = res.read(16 * 1024 * 1024)
        return buf.decode("utf8") if stream else json.loads(buf)
    finally:
        conn.close()


def search(query, request_id="", cursor="", tag=""):
    params = urlencode({"q": query, "tag": tag, "cursor": cursor})
    page = request(API + "search?" + params, headers={"X-Search-Request": request_id})
    ids = [p["id"] for p in page["items"]]
    if len(ids) > 20 or len(ids) != len(set(ids)):
        raise ValueError("搜索列表重复或过长")
    return page


def documents(ids, fields):
    docs = request(
        ES + "_mget?" + urlencode({"_source": ",".join(fields)}), {"ids": ids}
    )["docs"]
    if [d["_id"] for d in docs] != ids or any("error" in d for d in docs):
        raise ValueError("批量读取索引返回异常")
    return {d["_id"]: d["_source"] for d in docs if d.get("found")}


def inventory():
    expected = load(PROOF.parent / "scale/full-load.json")["verified"]
    count = request(ES + "_count")["count"]
    vectors = request(ES + "_count", {"query": {"exists": {"field": "embedding"}}})[
        "count"
    ]
    if count != expected["indexed_posts"] or count != 2_086_416:
        raise ValueError("请先核实 5 GiB 的独立实验卷")
    return {"documents": count, "vectors": vectors, "at": now()}
