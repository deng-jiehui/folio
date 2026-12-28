"""仅用授权生成 API 测试并发。固定任务、流式计时，按实测有效吞吐确定上限。"""

import argparse
import json
import random
import re
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from threading import Event

from answers import reachable, wait_for_origin
from blog_cases import BOOK, SEED
from blog_metrics import distribution
from runtime import BASE, MODEL, load, now, require, sha

# isort: split
from local import save
from rag_remote import Gate, check_activity, token

ADVICE = (
    "你是中文技术答疑助手。第一行只写题目所求的两个非负十进制整数，按提问先后用一个空格隔开，"
    "不加千位分隔符、标点、单位和格式符。第二行用两三句话解释依据和一个容易出错的边界。不要写思考过程。"
)
LEVELS = (6, 12, 20, 40)


def exercises():
    rows = []
    for i in range(8):
        n, k, t = 35 + 8 * i, 4 + i, 110 + 15 * i
        waves = (n + k - 1) // k
        rows.append(
            {
                "q": f"{n} 个独立等长请求同时入队，最多并行 {k} 个，每个恰好 {t} 毫秒，空闲立即领下一个，无额外开销。需要几轮，全部结束需要多少毫秒？",
                "expected": [waves, waves * t],
            }
        )
        n, k = 514 + i * 271, 36 + 3 * i
        pages = (n + k - 1) // k
        rows.append(
            {
                "q": f"查询表的全部 {n} 行，每页上限 {k} 行，按唯一键有序翻页且期间无写入。最少多少页，末页多少行？",
                "expected": [pages, n - (pages - 1) * k],
            }
        )
        n, p = 1300 + 100 * i, 76 + 2 * i
        miss = n * (100 - p) // 100
        rows.append(
            {
                "q": f"缓存共收到 {n} 次查询，命中率恰为 {p}%，命中耗时 2 毫秒，未命中的总耗时是 11 毫秒。未命中多少次，所有请求的耗时加总为多少毫秒？",
                "expected": [miss, 2 * (n - miss) + 11 * miss],
            }
        )
        n, start, end = 43 + 3 * i, 3 + i, 27 + 2 * i
        rows.append(
            {
                "q": f"Go 代码 a := make([]int, {n}) 然后 b := a[{start}:{end}]，b 的长度和容量分别是多少？",
                "expected": [end - start, n - start],
            }
        )
        initial, rate, n, seconds = 141 + i * 73, 18 + i, 31 + i * 2, 8 + i
        total = initial + rate * seconds
        done = min(total, n * seconds)
        rows.append(
            {
                "q": f"消息队列初始积压 {initial} 条，每秒先入队 {rate} 条再消费最多 {n} 条，空队列不预支消费额度。经过 {seconds} 秒还剩多少条，实际消费了多少条？",
                "expected": [total - done, done],
            }
        )
    random.Random(SEED).shuffle(rows)
    return rows


def fits(task, text):
    numbers, sep, rest = text.strip().partition(
        "\\n" if "\\n" in text and "\n" not in text else "\n"
    )
    return bool(
        sep
        and re.fullmatch(r"\d{1,10}\s+\d{1,10}", numbers.strip())
        and list(map(int, numbers.split())) == task["expected"]
        and len(rest.strip()) >= 6
    )


def summary(run):
    bank = exercises()
    rows = run["rows"]
    require(
        0 < run["limit"] <= 40 and [r["task"] for r in rows] == list(range(len(bank))),
        "试题数、题序或并发不符",
    )
    sent = [r for r in rows if "skipped" not in r]
    activity = check_activity(run["activity"], [str(x["task"]) for x in sent])
    require(
        activity["limit"] == run["limit"] and 0 < activity["peak"] <= run["limit"],
        "并发计数不符",
    )
    valid = [
        r
        for r in sent
        if r.get("ok")
        and r.get("model_match")
        and r.get("status") == 200
        and "token_ms" in r
    ]
    right = [r for r in valid if fits(bank[r["task"]], r["text"])]
    fast = [r for r in right if r["sentence_ms"] <= 5000 and r["total_ms"] <= 10000]
    seconds = run["seconds"]
    require(seconds > 0, "用时不合法")
    return {
        "n": len(rows),
        "limit": run["limit"],
        "peak": activity["peak"],
        "sent": len(sent),
        "valid": len(valid),
        "correct": len(right),
        "fast": len(fast),
        "seconds": seconds,
        "errors": len(sent) - len(valid),
        "skipped": len(rows) - len(sent),
        "first_token": distribution([x["token_ms"] for x in valid]),
        "boundary": distribution([x["sentence_ms"] for x in valid]),
        "complete": distribution([x["total_ms"] for x in valid]),
        "correct_pm": round(len(right) * 60 / seconds, 2),
        "fast_pm": round(len(fast) * 60 / seconds, 2),
        "prompt_tokens": sum(r.get("prompt_tokens", 0) for r in sent),
        "completion_tokens": sum(r.get("completion_tokens", 0) for r in sent),
        "limited": sum(r.get("status") == 429 for r in sent),
    }


def more(before, after):
    return (
        after["errors"] == 0
        and not after.get("skipped")
        and after["complete"]["p95"] <= 10000
        and after["fast_pm"] > 0
        and after["fast_pm"] >= 1.10 * before["fast_pm"]
    )


def prefer(rows):
    valid = [
        r
        for r in rows
        if not r["errors"]
        and not r.get("skipped")
        and r["correct"] >= 0.95 * r["n"]
        and r["complete"]["p95"] <= 10000
        and r["fast_pm"] > 0
    ]
    if not valid:
        return None
    return max(valid, key=lambda x: (x["fast_pm"], -x["limit"]))["limit"]


def batch(dest, host, endpoint, credential, limit):
    import httpx
    from pilot import request_one

    require(limit in LEVELS, "不允许的档位")
    wait_for_origin(lambda: reachable(host))
    gate = Gate(limit, 0)
    halt = Event()
    plan = exercises()
    with (
        httpx.Client(
            headers={"Authorization": "Bearer " + credential},
            trust_env=False,
            timeout=httpx.Timeout(25, connect=12),
            follow_redirects=False,
            limits=httpx.Limits(max_connections=limit, max_keepalive_connections=limit),
        ) as client,
        ThreadPoolExecutor(max_workers=limit) as pool,
    ):

        def invoke(j):
            if halt.is_set():
                return {"task": j, "skipped": True}
            with gate.slot(str(j)):
                r = request_one(
                    endpoint,
                    client,
                    (j, "default"),
                    prompt=plan[j]["q"],
                    advice=ADVICE,
                    limit=256,
                )
                if r.get("status") in (401, 403, 429):
                    halt.set()
                require(credential not in r["text"], "检测到异常响应")
                return r

        at = now()
        start = time.perf_counter_ns()
        answers = list(pool.map(invoke, range(len(plan))))
        wall = round((time.perf_counter_ns() - start) / 1e9, 6)
    data = {
        "at": at,
        "seconds": wall,
        "limit": limit,
        "rows": answers,
        "activity": gate.data(),
    }
    save(dest / f"c{limit}.json", data)
    stats = summary(data)
    print(
        json.dumps(
            {
                k: v
                for k, v in stats.items()
                if k not in ("prompt_tokens", "completion_tokens")
            }
        ),
        flush=True,
    )
    return stats


def sensitivity(path):
    # 发现缓存题“未命中的总耗时”存在两种合理解释，原评分不修改，另算排除整个题型的结果。
    data = verify(path)
    subset = {}
    questions = exercises()
    for stage in data["levels"]:
        k = stage["limit"]
        rows = load(path / f"c{k}.json")["rows"]
        clean = [r for r in rows if "未命中的总耗时" not in questions[r["task"]]["q"]]
        require(len(clean) == 32, "敏感性分析题量变化")
        valid = [
            r
            for r in clean
            if r.get("ok") and r.get("model_match") and r.get("status") == 200
        ]
        passed = [r for r in valid if fits(questions[r["task"]], r["text"])]
        subset[str(k)] = {
            "n": len(clean),
            "valid": len(valid),
            "correct": len(passed),
            "fast": sum(
                r["sentence_ms"] <= 5000 and r["total_ms"] <= 10000 for r in passed
            ),
            "complete": distribution([x["total_ms"] for x in valid]),
        }
    return {**data, "unambiguous": subset}


def verify_probes(path):
    from pace import summarize

    marks = load(path / "probe-marks.json")
    response = {}
    for name in ("online20", "online20-paced"):
        record = load(path / f"{name}.json")
        rows = record["rows"]
        activity = check_activity(record["load"], [r["key"] for r in rows])
        require(
            len(rows) == 20
            and activity == record["activity"]
            and record["origin_sha"] == load(BASE / "runtime.json")["origin_sha"]
            and record["model"] == MODEL,
            "开发测量参数不符",
        )
        passed = fast = 0
        for r in rows:
            mark = marks["records"][name][r["key"]]
            require(
                len(marks["facts"][r["key"]]) == 2
                and mark["qa_sha"] == sha(r["question"] + "\n" + r["text"])
                and re.fullmatch("[01]{2}", mark["facts"]),
                "开发题评分错位",
            )
            good = (
                r["mode"] == "chat"
                and r["event"] == "done"
                and r["code"] == "ok"
                and mark["facts"] == "11"
            )
            passed += good
            fast += good and r["prose_ms"] <= 5000 and r["total_ms"] <= 10000
        valid = [
            r
            for r in rows
            if r["event"] == "done" and r["code"] == "ok" and r["mode"] == "chat"
        ]
        response[name] = {
            **summarize([r["timings"] for r in rows]),
            "load": activity,
            "seconds": record["seconds"],
            "first": distribution([r["prose_ms"] for r in valid]),
            "complete": distribution([r["total_ms"] for r in valid]),
            "correct": passed,
            "fast": fast,
            "fast_pm": round(fast * 60 / record["seconds"], 2),
            "refs": sum(len(r["refs"]) for r in rows),
            "verified": sum(s["ok"] for r in rows for s in r["refs"]),
        }
    for name in ("pace1", "pace2"):
        for group in load(path / f"{name}.json")["results"]:
            require(
                group["summary"] == summarize(group["rows"])
                and group["summary"]["generations"] == 0,
                "检索诊断夹杂生成请求",
            )
    return response


def verify(path):
    config = load(path / "setup.json")
    require(
        config["protocol"] == sha(BOOK / "CONCURRENCY.md")
        and config["tasks"] == exercises()
        and config["model"] == MODEL
        and config["advice"] == ADVICE
        and config["origin_sha"] == load(BASE / "runtime.json")["origin_sha"],
        "任务、站点或模型不一致",
    )
    rows = [
        summary(load(path / f"c{k}.json"))
        for k in LEVELS
        if (path / f"c{k}.json").is_file()
    ]
    require(
        rows and tuple(r["limit"] for r in rows) == LEVELS[: len(rows)], "缺少前序档位"
    )
    if len(rows) == 4:
        require(more(rows[1], rows[2]), "高档位前置条件不符")
    result = {"levels": rows, "best": prefer(rows)}
    require(load(path / "summary.json") == result, "并发汇总与请求记录不符")
    return result


def run(base, dest):
    from pilot import check_host

    host = check_host(base)
    require(not dest.exists(), "路径已存在")
    credential = token()
    save(
        dest / "setup.json",
        {
            "protocol": sha(BOOK / "CONCURRENCY.md"),
            "model": MODEL,
            "tasks": exercises(),
            "advice": ADVICE,
            "origin_sha": sha(host),
            "max_tokens": 256,
        },
    )
    stats = []
    for k in LEVELS:
        if k == 40 and not more(stats[1], stats[2]):
            break
        result = batch(dest, host, base + "/chat/completions", credential, k)
        stats.append(result)
        if result["limited"] or result["skipped"] or result["errors"] > 2:
            break
    save(dest / "summary.json", {"levels": stats, "best": prefer(stats)})
    print("建议上限", verify(dest)["best"])


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--base", required=True)
    cli.add_argument("--out", required=True, type=Path)
    args = cli.parse_args()
    run(args.base, args.out)
