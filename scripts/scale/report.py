"""从本机实验的原始报告复算并生成可离线查看的搜索报告。"""

import argparse
import json
import math
from pathlib import Path

HERE = Path(__file__).resolve().parent
DOCS = HERE.parents[1] / "docs" / "tech-community"
PHASES = ("10k", "100k", "300k", "1m", "15m", "full")
MODES = ("keyword", "unique", "filter", "suggest")


def read(folder, name):
    return json.loads((folder / (name + ".json")).read_text("utf-8-sig"))


def percentile(values, fraction):
    if not values or not 0 < fraction <= 100:
        raise ValueError("分位数参数无效")
    return sorted(values)[math.ceil(fraction * len(values) / 100) - 1]


def checked(run):
    """用每条 HTTP 记录复算，失败和空结果都保留在分母内。"""
    rows = run["samples"]
    times = [row["ms"] for row in rows]
    s = run["summary"]
    ok = [r for r in rows if r["status"] == 200 and not r.get("error")]
    hits = sum(r["hits"] > 0 for r in ok)
    expected = {
        "n": len(rows),
        "nonempty": hits,
        "empty": len(ok) - hits,
        "failures": len(rows) - len(ok),
        "max_ms": percentile(times, 100),
    }
    for p in (50, 95, 99):
        expected[f"p{p}_ms"] = percentile(times, p)
    for name, value in expected.items():
        if s[name] != value:
            raise ValueError(f"指标与原始记录不符 {name}")
    qps = s["qps"]
    # 两个指标均记录至千分位，容许各自最后一位的舍入误差。
    if qps <= 0 or abs(len(rows) / qps - s["duration_s"]) > (
        0.00051 + 0.00051 * s["duration_s"] / qps
    ):
        raise ValueError("吞吐与时长不符")
    return s


def runs(folder, name, hashes=None):
    data = read(folder, name)
    mode = data["mode"]
    digest = data["workload_sha256"]
    if hashes is not None and hashes.setdefault(mode, digest) != digest:
        raise ValueError(f"同组查询发生变化 {name}")
    if "first_pass" in data:
        checked(data["first_pass"])
    result = {r["concurrency"]: checked(r) for r in data["runs"]}
    if len(result) != len(data["runs"]) or not result:
        raise ValueError(f"并发档不完整 {name}")
    return result


def windows(rows, count):
    """按分发序号等分四段，在每段保留包括超时在内的全部样本。"""
    if (
        count < 4
        or count % 4
        or sorted(r["id"] for r in rows) != list(range(count))
    ):
        raise ValueError("持续压测样本缺失或查询重复")
    per = count // 4
    times = [r["ms"] for r in rows]
    return {
        "p95_ms": [
            percentile(times[i : i + per], 95) for i in range(0, count, per)
        ],
        "over_500_ms": sum(t > 500 for t in times),
    }


def visible(browser, width, expected):
    group = [c for c in browser["cases"] if c["width"] == width]
    if (
        browser["issues"]
        or [c["q"] for c in group] != expected
        or any(c["count"] < 1 for c in group)
    ):
        raise ValueError("浏览器测量未通过或缺少查询")
    ms = [c["render_ms"] for c in group]
    result = {f"p{p}_ms": percentile(ms, p) for p in (50, 95, 99)}
    result.update(
        n=len(ms),
        max_ms=max(ms),
        generated=sum(c["answer"]["generated"] for c in group),
        width=width,
    )
    return result


def answer_time(logs, width, expected):
    """统计服务端解答流的完整请求，独立于浏览器首帖可见时间。"""
    rows = [r for r in logs if r["width"] == width]
    if [r["q"] for r in rows] != expected or any(
        r["status"] != 200 for r in rows
    ):
        raise ValueError("解答请求与页面提交不对应")
    times = [r["answer_ms"] for r in rows]
    return {
        "p50_ms": percentile(times, 50),
        "p95_ms": percentile(times, 95),
        "max_ms": max(times),
    }


def snapshot(folder, stage, hashes):
    load = read(folder, stage + "-load")
    snap = read(folder, stage + "-snapshot")
    data = load["verified"]
    if (
        data != snap["data"]
        or data["mysql_posts"] != load["input"]["posts"]
        or data["mysql_posts"] != snap["es"]["docs"]["count"]
        or any(
            data[k] != data["mysql_posts"]
            for k in ("indexed_posts", "search_posts", "origins")
        )
        or any(
            data[k] != load["input"][k]
            for k in ("answers", "text_bytes", "stored_bytes")
        )
    ):
        raise ValueError(f"阶段规模不一致 {stage}")
    # 30 万篇在限制容器内存后复测，图内优先采用同配置复测。
    prefix = "300k-bounded" if stage == "300k" else stage
    tests = {m: runs(folder, prefix + "-" + m, hashes) for m in MODES}
    for test in tests.values():
        if set(test) != {1, 5, 20}:
            raise ValueError(f"缺少并发档 {stage}")
    return {
        "stage": stage,
        "data": data,
        "index_bytes": snap["es"]["store"]["size_in_bytes"],
        "tests": tests,
        "check": read(folder, stage + "-check"),
    }


def collect(folder):
    hashes = {}
    steps = [snapshot(folder, stage, hashes) for stage in PHASES]
    load = read(folder, "full-load")
    last = steps[-1]["data"]
    audit = read(folder, "full-audit")
    if (
        not load["target_reached"]
        or last["text_bytes"] < 5 * 2**30
        or last != audit["verified"]
        or last["mysql_posts"] != audit["compared_bodies"]
        or last["stored_bytes"] != audit["compared_bytes"]
        or last["packs"] != audit["pack_sha256_checked"]
    ):
        raise ValueError("全量校验尚未通过")
    spread = read(folder, "full-spread")
    if (
        spread["packs"] != last["packs"]
        or spread["first_seq"] != 1
        or spread["last_seq"] != last["packs"]
        or spread["total"]["queries"] != len(spread["ranks"])
        or spread["total"]["top1"] != spread["ranks"].count(1)
        or spread["total"]["top20"] != sum(map(bool, spread["ranks"]))
    ):
        raise ValueError("分批采样记录不完整")
    labels = [r["q"] for r in read(folder, "full-keyword")["queries"]]
    labels.append("go语言有什么特点")
    browser = {}
    for mode in ("off", "chat"):
        b = read(folder, f"full-{mode}-browser")
        browser[mode] = [visible(b, w, labels) for w in (1440, 390)]
    logs = read(folder, "full-chat-http")
    browser["answer"] = [answer_time(logs, w, labels) for w in (1440, 390)]
    writing = []
    for key in "abc":
        tag = "writing-" + key
        window = read(folder, tag + "-window")
        start, end = [
            window[k]["index_stats"]["indexing"]["index_total"]
            for k in ("start", "end")
        ]
        if end <= start:
            raise ValueError("没有观测到并行写入")
        writing.append(
            dict(
                start=start,
                end=end,
                tests=runs(folder, tag + "-keyword", hashes),
            )
        )
    corpus = read(folder, "corpus")
    replay = read(folder, "full-reload")
    if (
        replay["replay"]["verified"] != last
        or replay["replay"]["input"] != load["input"]
        or replay["index_operations"] != last["mysql_posts"]
    ):
        raise ValueError("完整重放后产生重复或不一致的数据")
    if (
        corpus["files"] != len(corpus["shards"])
        or corpus["clean_text_bytes"] < last["text_bytes"]
        or corpus["questions"] < last["mysql_posts"]
        or sum(load["input"]["by_site"].values()) != last["mysql_posts"]
    ):
        raise ValueError("原始输入与入库口径不匹配")
    before = read(folder, "suggest-before-inspect")
    after = read(folder, "suggest-after-inspect")
    if (
        [r["prefix"] for r in before] != [r["prefix"] for r in after]
        or not after
        or any(
            len(r["options"]) != r["complete_answers"]
            or r["returned"] != r["complete_answers"]
            for r in after
        )
        or last != read(folder, "fixed-checkpoint")
    ):
        raise ValueError("联想候选与复测记录不匹配")
    extended = read(folder, "endurance-unique")
    trial = extended["runs"][0]
    if (
        extended["mode"] != "unique"
        or len(extended["runs"]) != 1
        or trial["concurrency"] != 20
        or "first_pass" in extended
        or extended["workload_sha256"]
        in (hashes["unique"], read(folder, "steady-unique")["workload_sha256"])
    ):
        raise ValueError("持续压测配置不匹配")
    return {
        "endurance": {
            "summary": checked(trial),
            "windows": windows(trial["samples"], 20000),
        },
        "steps": steps,
        "fixed": {
            m: runs(folder, "fixed-" + m, hashes)
            for m in (*MODES, "zh", "mixed")
        },
        "suggestion": {
            "before": sum(r["returned"] for r in before),
            "after": sum(r["returned"] for r in after),
            "truncated": sum(r["truncated"] for r in before),
            "prefixes": len(before),
        },
        "load": load["input"],
        "audit_s": audit["seconds"],
        "date": read(folder, "full-keyword")["started"][:10],
        "env": read(folder, "environment"),
        "browser": browser,
        "spread": spread["total"],
        "writing": writing,
        "steady": runs(folder, "steady-keyword", hashes),
        "tail": runs(folder, "steady-unique"),
        "probe": read(folder, "full-probe"),
        "zh": runs(folder, "full-zh", hashes),
        "mixed": runs(folder, "full-mixed", hashes),
        "shards": corpus["files"],
        "download_bytes": corpus["download_bytes"],
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--input", type=Path, default=DOCS / "evidence" / "scale"
    )
    parser.add_argument("--out", type=Path, default=DOCS / "SCALE-REPORT.html")
    args = parser.parse_args()
    template = (HERE / "report.html").read_text("utf-8")
    data = json.dumps(
        collect(args.input), ensure_ascii=False, separators=(",", ":")
    ).replace("<", r"\u003c")
    if template.count("__MEASURED__") != 1:
        raise ValueError("报告模板缺少数据位置")
    args.out.write_text(template.replace("__MEASURED__", data), "utf-8")
    print("完整性与指标复算通过", args.out)


if __name__ == "__main__":
    main()
