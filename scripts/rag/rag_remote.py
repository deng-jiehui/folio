"""只向指定 HTTPS 站点发送经应用筛选的技术问答。令牌由终端无回显输入。"""

import argparse
import getpass
import os
import re
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from contextlib import contextmanager
from pathlib import Path
from threading import Event, Lock
from urllib.parse import urlsplit

import rag_build
import rag_pairs
from rag_collect import GROUPS
from rag_trace import ARMS, BENCH, OUT, SCRIPTS, load, require, save, sha

# 通过 rag_trace 确认原有基准目录。
# isort: split
import credits
import dialog
import holdout
from local import ROOT, inventory, now

MODEL = "gpt-6.1-terra"
WORKERS = 6
INTERVAL = 1.05


def origin(base):
    url = urlsplit(base)
    require(
        url.scheme == "https"
        and url.path == "/v1"
        and not url.query
        and not url.fragment
        and re.fullmatch(r"[A-Za-z0-9.-]+(?::[0-9]{1,5})?", url.netloc)
        and url.hostname
        and base == f"https://{url.netloc}/v1",
        "基址应为不带凭据、查询串和片段的 HTTPS /v1 地址",
    )
    return f"https://{url.netloc}"


def token():
    require(sys.stdin.isatty(), "请在交互终端输入凭据")
    value = getpass.getpass("Token (masked): ").strip()
    require(value and value.isascii() and not re.search(r"\s", value), "无效凭据")
    return value


class Gate:
    """固定最大并发，按启动间隔给本地重排器留出时间。"""

    def __init__(self, limit, interval):
        require(0 < limit <= 40 and interval >= 0, "并发或间隔设置错误")
        self.limit = limit
        self.interval = interval
        self.start = Lock()
        self.lock = Lock()
        self.last = None
        self.log = []
        self.active = 0
        self.halted = Event()
        self.failures = 0

    @contextmanager
    def slot(self, key):
        with self.start:
            self.last = dialog.paced_start(self.last, self.interval)
            require(not self.halted.is_set(), "连续生成故障，停止采集")
            item = {"key": key, "begin": time.perf_counter_ns()}
            with self.lock:
                require(self.active < self.limit, "同时运行的请求超过上限")
                self.active += 1
                self.log.append(item)
        try:
            yield
        finally:
            with self.lock:
                item["end"] = time.perf_counter_ns()
                self.active -= 1

    def watch(self, entry):
        meta = entry["timings"]
        if "budget" in (entry["code"], meta.get("fallback")):
            self.halted.set()
            return
        if not meta.get("model_calls") and entry["event"] != "failure":
            return
        failed = entry["event"] == "failure" or meta.get("fallback", entry["code"]) in {
            "model_error",
            "model_timeout",
            "disabled_model",
            "budget",
        }
        with self.lock:
            self.failures = self.failures + 1 if failed else 0
            if self.failures >= 2:
                self.halted.set()

    def data(self):
        return {
            "limit": self.limit,
            "interval": self.interval,
            "observations": self.log,
        }


def check_activity(data, keys):
    observations = data["observations"]
    require(
        sorted(x["key"] for x in observations) == sorted(keys), "并发记录遗漏或重复"
    )
    events = []
    for item in observations:
        require(item["end"] >= item["begin"], "起止时刻错误")
        events.extend([(item["begin"], 1), (item["end"], -1)])
    count = peak = 0
    for _, direction in sorted(events):
        count += direction
        peak = max(peak, count)
    require(count == 0 and 0 < peak <= data["limit"] <= 40, "并发超过限制")
    return {
        "n": len(keys),
        "peak": peak,
        "limit": data["limit"],
        "interval": data["interval"],
    }


def check_config(current, arm, build):
    fixed = load(OUT / "title-index.json")
    require(
        current["api"] == rag_build.check(build)[arm]
        and current["model"] == MODEL
        and current["index"] == fixed["index_sha"]
        and current["workers"] == WORKERS
        and current["timeout"] == 25
        and current["mode"] == "chat"
        and current["transport"] == "https"
        and re.fullmatch(r"[0-9a-f]{64}", current["origin_sha"]),
        "远端采集的应用、生成配置或索引有变",
    )


def sets_for(mode, topics):
    if mode == "aligned":
        return [(k.removesuffix(".1"), [q]) for k, q in rag_pairs.plan()]
    if mode == "holdout":
        return [(x["key"], [x["prompt"]]) for x in holdout.prompts()]
    return list(dialog.sessions(mode, topics))


def run_session(job, mode, path, gate):
    key, prompts = job
    rows = []
    continuation = ""
    for i, prompt in enumerate(prompts):
        label = key if mode == "holdout" else f"{key}.{i + 1}"
        with gate.slot(f"{mode}/{label}"):
            item = {"key": label, "at": now(), "prompt": prompt}
            try:
                if i and not continuation:
                    raise ValueError("上轮没有凭据")
                response, continuation = dialog.turn(
                    prompts[0], prompt if i else "", continuation
                )
                item.update(response)
            except (OSError, RuntimeError, ValueError) as error:
                item.update(
                    event="failure",
                    code=type(error).__name__,
                    mode="",
                    text="",
                    checks=[],
                    sources=[],
                    timings={},
                    ids=[],
                )
                continuation = ""
            gate.watch(item)
        if mode in ("aligned", "holdout"):
            # 附加题只保留回答和原文复核数量。绝不写入续答凭据。
            item["checked"] = sum(item.pop("checks"))
            item["sources"] = len(item["sources"])
            item.pop("paragraphs", None)
        require("continuation" not in item, "不应持久化凭据")
        save(path / mode / (label + ".json"), item)
        print(
            mode,
            label,
            item["code"],
            len(item["text"]),
            item["timings"].get("fallback", ""),
            flush=True,
        )
        rows.append(item)
    return rows


def record_batch(mode, path, topics, runtime, executor, gate):
    info = inventory()
    if mode in GROUPS:
        main = mode in ("titles", "facts", "chinese")
        info.update(
            mode=mode, questions=sha(dialog.TOPICS if main else BENCH / f"{mode}.json")
        )
    else:
        info.update(binary=runtime["api"], model=runtime["model"])
        if mode == "aligned":
            info.update(
                original=sha(rag_pairs.SOURCE), translations=sha(rag_pairs.SHEET)
            )
        else:
            info.update(questions=holdout.FROZEN)
    tasks = sets_for(mode, topics)
    rows = []
    for result in executor.map(lambda job: run_session(job, mode, path, gate), tasks):
        rows.extend(result)
    save(path / f"{mode}.json", {**info, "rows": rows, "end": now()})
    require(not gate.halted.is_set(), "出现连续生成故障，保留原始尝试")


def capture(path, arm, build, index, host, additions=False):
    binary = ROOT / "tmp/xnsscale01/api.exe"
    runtime = {
        "api": sha(binary),
        "model": MODEL,
        "workers": WORKERS,
        "index": load(index / "ready.json")["index_sha"],
        "origin_sha": sha(host),
        "transport": "https",
        "mode": "chat",
        "timeout": 25,
        "range": "extensions" if additions else "all",
        "daily": 6_000_000 if additions else 5_000_000,
        "start": now(),
    }
    check_config(runtime, arm, build)
    save(path / "runtime.json", runtime)
    topics = load(BENCH / "topics.json")
    gate = Gate(WORKERS, INTERVAL)
    modes = ("aligned", "holdout") if additions else (*GROUPS, "aligned", "holdout")
    if not additions:
        dialog.collect(topics, path / "pool.json")
        require(
            load(path / "pool.json")["cases"]
            == load(OUT / "pool-hybrid.json")["cases"],
            "首屏变化，需要复查检索路径",
        )
        print(arm, "首屏检查通过", flush=True)
    try:
        with ThreadPoolExecutor(max_workers=WORKERS) as executor:
            for group in modes:
                require(sha(binary) == runtime["api"], "应用发生变化")
                record_batch(group, path, topics, runtime, executor, gate)
        require(sha(binary) == runtime["api"], "应用发生变化")
        if not additions:
            save(path / "credits.json", credits.collect(path))
    finally:
        save(path / "activity.json", gate.data())
    print(arm, "采集完成", len(gate.log), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base", required=True)
    parser.add_argument("--build", type=Path, required=True)
    parser.add_argument("--work", type=Path, required=True)
    parser.add_argument("--index", type=Path, required=True)
    parser.add_argument("--arm", choices=ARMS, required=True)
    parser.add_argument(
        "--extensions", action="store_true", help="单独完整重测两组追加题"
    )
    args = parser.parse_args()
    host = origin(args.base)
    folder = args.work.resolve()
    build = args.build.resolve()
    meta = load(build / "build.json")
    require(not folder.exists(), "请提供新目录")
    require(
        sha(build / (args.arm + ".exe")) == rag_build.check(meta)[args.arm],
        "程序文件不符",
    )
    env = os.environ.copy()
    env.update(
        XNS_AUTHORIZED_ORIGIN=host,
        XNS_ANSWER_URL=args.base + "/chat/completions",
        XNS_API_KEY=token(),
        XNS_MODEL=MODEL,
    )
    cmd = [
        "pwsh",
        "-NoProfile",
        "-File",
        str(SCRIPTS / "rag/measure.ps1"),
        "-Mode",
        "remote",
        "-Arm",
        args.arm,
        "-Build",
        str(build),
        "-Work",
        str(folder),
    ]
    try:
        if args.extensions:
            cmd.append("-Extensions")
        subprocess.run(cmd, cwd=ROOT, env=env, check=True)
        env.pop("XNS_API_KEY")
        capture(folder, args.arm, meta, args.index.resolve(), host, args.extensions)
    finally:
        # 绝不让绑定评测密钥的实验 API 留在后台。
        env.pop("XNS_API_KEY", None)
        if (folder / "version.txt").is_file():
            subprocess.run(
                [
                    "pwsh",
                    "-NoProfile",
                    "-File",
                    str(SCRIPTS / "community.ps1"),
                    "pause-api",
                    "-Project",
                    "xnsscale01",
                    "-Offset",
                    "20000",
                    "-WebPort",
                    "5186",
                    "-Offline",
                    "-SkipWeb",
                ],
                cwd=ROOT,
                check=True,
            )


if __name__ == "__main__":
    main()
