"""复核两版 API 的并发轨迹，保留时间窗口与重复请求的比较工具。"""

import itertools
import math
from datetime import datetime
from statistics import median

from compare import OUT, load, sha
from scores import require


def window(rows, start, end):
    first = datetime.fromisoformat(start)
    last = datetime.fromisoformat(end)
    observations = []
    for stamp, api, other in rows:
        moment = datetime.fromisoformat(stamp)
        require(min(api, other) >= 0, "连接数不能为负")
        if first <= moment <= last:
            observations.append((moment, api, other))
    moments = [first, *(x[0] for x in observations), last]
    require(
        observations and moments == sorted(moments),
        "缺少期间内采样或时间倒序",
    )
    return {
        "observations": len(observations),
        "with_other": sum(x[2] > 0 for x in observations),
        "with_api": sum(x[1] > 0 for x in observations),
        "largest_gap_s": max(
            (b - a).total_seconds() for a, b in itertools.pairwise(moments)
        ),
    }


def fragment(row):
    return {
        "key": row["key"],
        "question": sha(row["prompt"]),
        "body": sha(row["text"]),
        "code": row["code"],
        "event": row["event"],
        "mode": row["mode"],
        "ms": row["timings"]["total_ms"],
    }


def compare(initial, repeat):
    require(0 < len(initial) <= len(repeat), "对照组行数不符")
    later = [fragment(q) for q in repeat[: len(initial)]]
    for left, right in zip(initial, later, strict=True):
        require(
            all(left[k] == right[k] for k in ("key", "question"))
            and all(math.isfinite(q["ms"]) and q["ms"] > 0 for q in (left, right)),
            "题号、顺序或耗时无效",
        )
    return {
        "n": len(initial),
        "same_body": sum(
            a["body"] == b["body"] for a, b in zip(initial, later, strict=True)
        ),
        "original_p50_ms": median(row["ms"] for row in initial),
        "repeat_p50_ms": median(row["ms"] for row in later),
    }


def verify():
    import sys
    from pathlib import Path

    sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "rag"))
    from rag_remote import check_activity

    result = {}
    for name in ("control", "after"):
        report = load(OUT.parent / "rag" / name / "activity.json")
        keys = [r["key"] for r in report["observations"]]
        require(len(keys) == len(set(keys)), "同一运行中收到重复请求")
        result[name] = check_activity(report, keys)
    return result
