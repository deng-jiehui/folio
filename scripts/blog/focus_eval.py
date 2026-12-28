"""复核最后一组对照。只改变简答指导，不混用时间批次。"""

import argparse

from blog_cases import ARMS, OUT, cases
from focus_build import study
from report import verify_station
from runtime import load, require, sha
from summary_metrics import answers, check_data, fingerprints

# isort: split
from local import save

RANKED = OUT.parent / "blog-final"
FOCUS = OUT.parent / "blog-focus"


def decision(rag):
    tech = rag["technical"]
    ratios = {
        stat: tech["after"]["end_ms"][stat] / tech["before"]["end_ms"][stat]
        for stat in ("p50", "p95")
    }
    quality = {
        f"{group}_{metric}": rag[group]["after"][metric] >= rag[group]["before"][metric]
        for group, metric in (
            ("technical", "strict"),
            ("technical", "fast"),
            ("unknown", "strict"),
            ("specific", "strict"),
        )
    }
    valid = all(quality.values())
    quick = min(ratios.values()) <= 0.90 and max(ratios.values()) <= 1.05
    return {
        "quality": quality,
        "ratios": ratios,
        "quick": quick,
        "adopt": quick and valid,
    }


def shared_inputs():
    rows = load(FOCUS / "rag/answers.json")["rows"]
    index = {(r["key"], r["arm"]): r for r in rows}
    total = 0
    different = []
    none = []
    different_lists = []
    for q in cases():
        if q.family not in {"topic", "blog"}:
            continue
        total += 1
        a, b = [index[(q.key, arm)] for arm in ARMS]
        if a["ids"] != b["ids"]:
            different_lists.append(q.key)
        left, right = [r["timings"].get("archive_digest") for r in (a, b)]
        if left != right:
            different.append(q.key)
        elif not left:
            none.append(q.key)
    return {
        "n": total,
        "different_lists": different_lists,
        "different_material": different,
        "no_digest": none,
        "matched_digests": total - len(different) - len(none),
    }


def reuse():
    values = {}
    for stage in ("answers", "snippets"):
        marks = load(FOCUS / "rag/ratings.json")[stage]
        old = {}
        for root in (OUT, RANKED):
            other = load(root / "rag/ratings.json")[stage]
            require(
                all(other[k] == marks[k] for k in marks.keys() & other.keys()),
                "同内容判读发生变化",
            )
            old.update(other)
        values[stage] = {"n": len(marks), "same": len(marks.keys() & old.keys())}
    return values


def compute():
    run = load(FOCUS / "rag/run.json")
    build = run["build"]
    old = load(RANKED / "rag/run.json")
    require(
        all(v == build[k] for k, v in study().items())
        and build["binaries"]["before"] == old["build"]["binaries"]["after"]
        and build["binaries"]["before"] != build["binaries"]["after"]
        and run["limit"] == 20
        and run["start_interval"] == 0.50,
        "简答对照未使用规定的程序或配速",
    )
    verify_station(FOCUS, "rag", check_data(OUT), build, OUT)
    metrics = answers(FOCUS / "rag")
    require(
        metrics["load"]["limit"] == run["limit"]
        and metrics["load"]["interval"] == run["start_interval"],
        "并发轨迹与计划不同",
    )
    return {
        "evidence": fingerprints(FOCUS),
        "study": study(),
        "reused": reuse(),
        "materials": shared_inputs(),
        "rag": metrics,
        "decision": decision(metrics),
    }


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("mode", choices=["compute", "verify"])
    args = cli.parse_args()
    result = compute()
    path = FOCUS / "metrics.json"
    if args.mode == "compute":
        save(path, result)
    require(load(path) == result, "简答对照统计不一致")
    print("简答实验", sha(path), result["decision"])
