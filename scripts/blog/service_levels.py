"""补充比较。分别保留所有终结事件、成功生成和未交付排在最后的分位时间。"""

import argparse
import math

from blog_cases import ARMS, OUT, cases
from blog_metrics import distribution
from rate import grades, is_answer
from runtime import load, require, sha

# isort: split
from local import save

TIMES = (1, 2, 3, 4, 5, 8, 10, 15, 25)
PATH = OUT.parent / "blog-latency.json"


def failure_last(rows):
    values = sorted(r["total_ms"] for r in rows if is_answer(r))

    def rank(p):
        i = math.ceil(p * len(rows)) - 1
        return values[i] if 0 <= i < len(values) else None

    return {"n": len(rows), "p50": rank(0.5), "p95": rank(0.95)}


def service(rows, verdicts):
    full = [r for r in rows if is_answer(r)]
    correct = [
        r["total_ms"]
        for r, v in zip(rows, verdicts, strict=True)
        if is_answer(r) and v["pass"]
    ]
    return {
        "terminals": distribution([r["total_ms"] for r in rows]),
        "complete": distribution([r["total_ms"] for r in full]),
        "failed_last": failure_last(rows),
        "correct_at": {str(t): sum(x <= t * 1000 for x in correct) for t in TIMES},
    }


def audit(root):
    path = root / "rag"
    raw = load(path / "answers.json")
    decisions = grades(raw, load(path / "ratings.json"))
    keys = [q.key for q in cases() if q.family in {"topic", "blog"}]
    rows = {(r["key"], r["arm"]): r for r in raw["rows"]}
    pairs = [k for k in keys if all(is_answer(rows[k, a]) for a in ARMS)]
    result = {
        "records": sha(path / "answers.json"),
        "ratings": sha(path / "ratings.json"),
        "both_answered": len(pairs),
    }
    metric = load(root / "metrics.json")["rag"]["technical"]
    for arm in ARMS:
        batch = [rows[k, arm] for k in keys]
        scores = [decisions[arm][k] for k in keys]
        side = service(batch, scores)
        require(
            side["complete"] == metric[arm]["end_ms"]
            and len(keys) == metric[arm]["n"] == 126,
            "技术题分位数不符",
        )
        matched = [rows[k, arm] for k in pairs]
        tokens = [r["timings"].get("completion_tokens", 0) for r in matched]
        side["paired"] = {
            "n": len(pairs),
            "usage_n": sum(t > 0 for t in tokens),
            "generated_tokens": sum(tokens),
            "end_ms": distribution([r["total_ms"] for r in matched]),
            "correct": sum(decisions[arm][k]["pass"] for k in pairs),
            "fast": sum(decisions[arm][k]["fast"] for k in pairs),
        }
        result[arm] = side
    return result


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("action", choices=("compute", "verify"))
    args = cli.parse_args()
    report = {
        folder: audit(OUT.parent / folder)
        for folder in ("blog", "blog-final", "blog-focus")
    }
    if args.action == "compute":
        save(PATH, report)
    require(load(PATH) == report, "补充等待时间复核不符")
    print("核对三轮有效时间", sha(PATH))
