"""启动隔离的本机测量实例。仅可读取指定实验卷，密钥只进入受控 API 子进程。"""

import json
import os
import re
import socket
import subprocess
import sys
import tempfile
import time
from contextlib import contextmanager
from http.client import HTTPConnection
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "rag"))

from rag_remote import MODEL, origin
from rag_trace import BASE, load, require, sha

# isort: split
from local import ES, ROOT, now, request

BASE_SIZE = 2_086_416
BEFORE = "5e31f8b4c5675504e73034d0fdd1a11f89bbc31a743fd5f50025a047701ce4f6"
SITE = ROOT / "tmp/xnsscaleblog"
ADDR = "127.0.0.1"
PORTS = (28080, 28081)
MAX_WORKERS = 40
DEFAULT_WORKERS = 20


def health(port, path):
    conn = HTTPConnection(ADDR, port, timeout=4)
    try:
        conn.request("GET", path)
        reply = conn.getresponse()
        require(reply.status == 200, "本机服务不可用")
        return json.loads(reply.read(65536))
    finally:
        conn.close()


def volume(index, data=None):
    baseline = load(BASE.parent.parent / "scale/full-load.json")["verified"]
    n = BASE_SIZE
    digest = ""
    if data is not None:
        info = load(data)
        require(
            info["target"] >= 1024**3 and info["text_bytes"] >= info["target"],
            "博客净正文未达标",
        )
        digest = info["sha256"]
        n += info["posts"]
    titles = load(index / "ready.json")
    served = health(18452, "/health")
    require(
        baseline["indexed_posts"] == BASE_SIZE
        and n == request(ES + "_count")["count"] == titles["count"] == served["count"]
        and served["version"] == titles["index_sha"],
        "快照、ES 与线上标题索引不一致",
    )
    return {
        "documents": n,
        "blog_sha": digest,
        "at": now(),
        "index": titles["index_sha"],
        "snapshot": titles["build"]["config"]["snapshot"],
    }


def environment(port, base=None, key=None, workers=DEFAULT_WORKERS, probe=False):
    require(1 <= workers <= MAX_WORKERS, "并发设置超出范围")
    require(port in PORTS and bool(base) == bool(key), "实验设置错误")
    env = {
        k: v
        for k, v in os.environ.items()
        if not k.upper().startswith(("XNS_", "FOLIO_"))
        and k.upper() not in ("HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY")
    }
    env.update(
        GIN_MODE="release",
        XNS_LOCAL_CODES="0",
        XNS_ANSWER_MODE="off",
        XNS_TITLE_URL="http://127.0.0.1:18452",
        XNS_API=f"http://{ADDR}:{port}",
    )
    if probe:
        # 仅测检索到选段，不调用本机或外部生成服务。
        require(not base and not key, "诊断进程禁止配置生成端")
        env.update(
            XNS_ANSWER_MODE="chat",
            XNS_RETRIEVAL="rerank",
            XNS_ANSWER_CONCURRENCY=str(workers),
            XNS_ANSWER_RATE=str(max(12, workers)),
        )
    if key:
        host = origin(base)
        require(sha(host) == load(BASE / "runtime.json")["origin_sha"], "实验站点不符")
        env.update(
            XNS_ANSWER_MODE="chat",
            XNS_RETRIEVAL="rerank",
            XNS_AUTHORIZED_ORIGIN=host,
            XNS_ANSWER_URL=base + "/chat/completions",
            XNS_API_KEY=key,
            XNS_MODEL=MODEL,
            XNS_ANSWER_CONCURRENCY=str(workers),
            XNS_ANSWER_RATE=str(max(12, workers)),
            XNS_DAILY_BUDGET="5000000",
        )
    return env


@contextmanager
def local_api(
    binary,
    digest,
    port=28080,
    base=None,
    key=None,
    workers=DEFAULT_WORKERS,
    probe=False,
):
    # 仅运行工作目录中由本次构建清单绑定的程序。避免接管已有站点。
    binary = Path(binary).resolve(strict=True)
    require(
        binary.is_relative_to((ROOT / "tmp").resolve())
        and port in PORTS
        and re.fullmatch(r"api-[\w-]+\.exe", binary.name)
        and sha(binary) == digest,
        "实验程序不在本机清单内",
    )
    with socket.socket() as sock:
        sock.bind((ADDR, port))
    settings = (SITE / "local.yaml").read_text("utf-8-sig")
    current = 'addr: "127.0.0.1:28080"'
    require(settings.count(current) == 1, "只允许回环实验站")
    env = environment(port, base, key, workers, probe)
    with tempfile.TemporaryDirectory(dir=SITE) as tmp:
        config = Path(tmp) / "local.yaml"
        config.write_text(
            settings.replace(current, f'addr: "{ADDR}:{port}"'), encoding="utf8"
        )
        with subprocess.Popen(
            [str(binary), "-config", str(config)],
            cwd=ROOT,
            env=env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            creationflags=getattr(subprocess, "CREATE_NO_WINDOW", 0),
        ) as server:
            env.pop("XNS_API_KEY", None)
            try:
                for _ in range(90):
                    require(server.poll() is None, "实验 API 意外退出")
                    try:
                        live = health(port, "/readyz")
                        if live.get("status") == "ok":
                            break
                    except (OSError, ValueError, RuntimeError):
                        pass
                    time.sleep(0.4)
                else:
                    raise TimeoutError("实验 API 未就绪")
                yield
                require(
                    server.poll() is None and sha(binary) == digest,
                    "采集进程或程序有变",
                )
            finally:
                if server.poll() is None:
                    server.terminate()
                    server.wait(timeout=10)
