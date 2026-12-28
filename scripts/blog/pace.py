"""只向本机 Go 发起检索，隔离启动间隔对正文和标题重排的影响。"""

import argparse
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

from blog_build import validate
from blog_http import ask
from blog_metrics import distribution
from online_probe import EXTRA, QUESTIONS
from runtime import load, local_api, now, require, volume

# isort: split
from local import save
from rag_remote import Gate, check_activity


def summarize(items):
    return {
        "n": len(items),
        "generations": sum(x["model_calls"] for x in items),
        "ranked": sum(x.get("title_ranked", False) for x in items),
        "supplement": sum("body_ms" in x for x in items),
        "timeouts": sum(x.get("body_fallback", False) for x in items),
        "windows": sum("archive_windows" in x for x in items),
        "passage_timeout": sum(x["rerank_ms"] >= 1499 for x in items),
        "ms": distribution([x["retrieval_ms"] for x in items]),
    }


def run(folder, control, arm, gap, queries):
    binary = control["binaries"][arm]
    gate = Gate(20, gap)

    def capture(job):
        n, text = job
        with gate.slot(str(n)):
            r = ask(28080, text)
            require(r["timings"].get("model_calls") == 0, "不应调用模型")
            return r["timings"]

    with (
        local_api(folder / f"api-{arm}.exe", binary, workers=20, probe=True),
        ThreadPoolExecutor(max_workers=20) as executor,
    ):
        rows = list(executor.map(capture, enumerate(queries)))
    summary = summarize(rows)
    activity = check_activity(gate.data(), list(map(str, range(len(queries)))))
    print(arm, gap, summary, flush=True)
    return {
        "binary": binary,
        "arm": arm,
        "gap": gap,
        "activity": activity,
        "rows": rows,
        "summary": summary,
    }


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    for key in ("index", "build", "out"):
        cli.add_argument("--" + key, required=True, type=Path)
    cli.add_argument(
        "--arms", nargs="+", choices=("before", "after"), default=["after"]
    )
    cli.add_argument("--gaps", nargs="+", type=float, default=[0.14, 0.22, 0.32, 0.40])
    cli.add_argument(
        "--questions", choices=("independent", "topics"), default="independent"
    )
    args = cli.parse_args()
    require(not args.out.exists(), "目标已存在")
    station = volume(args.index)
    versions = validate(args.build)
    if args.questions == "independent":
        tasks = [v["prompt"] for v in load(QUESTIONS)] + EXTRA
    else:
        from blog_cases import cases

        tasks = [q.question for q in cases() if q.family == "topic" and q.lang == "zh"]
    start = now()
    results = [
        run(args.build, versions, arm, gap, tasks)
        for gap in args.gaps
        for arm in args.arms
    ]
    save(
        args.out,
        {"at": start, "data": station, "questions": args.questions, "results": results},
    )
