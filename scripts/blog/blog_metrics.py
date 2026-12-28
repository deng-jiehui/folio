"""检索、分项覆盖、拒答代价与成组配对统计。只使用标准库。"""

import math
import random
import re
from collections import Counter, defaultdict
from statistics import fmean

from blog_cases import SEED
from runtime import require

# isort: split
from ranking import anchor_metrics


def retrieval(ranks):
    return {
        k: v
        for k, v in anchor_metrics(ranks).items()
        if k in ("n", "hit1", "hit5", "hit20", "ndcg10", "mrr20")
    }


def percentile(data, p):
    require(0 < p <= 1 and len(data) > 0, "空样本或分位数错误")
    return sorted(data)[math.ceil(len(data) * p) - 1]


def distribution(data):
    values = [v for v in data if v is not None]
    require(all(math.isfinite(x) and x >= 0 for x in values), "计时值无效")
    return {
        "n": len(values),
        **{
            key: round(percentile(values, p), 3) if values else None
            for key, p in (("p50", 0.5), ("p95", 0.95), ("max", 1.0))
        },
    }


def resample(strata, ntimes=10000, quantile=None):
    # 同一意图的不同语言一起采样，保持原题与新题两个层的规模。
    grouped = []
    raw = []
    for layer in strata:
        clusters = defaultdict(list)
        for key, before, after in layer:
            require(math.isfinite(before) and math.isfinite(after), "无法对非数值配对")
            clusters[key].append((before, after))
            raw.append((before, after))
        if clusters:
            grouped.append(list(clusters.values()))
    require(grouped and ntimes > 0, "缺少配对数据")
    rng = random.Random(SEED)

    def diff(rows):
        a, b = zip(*rows, strict=True)
        return (
            percentile(b, quantile) - percentile(a, quantile)
            if quantile
            else fmean(b) - fmean(a)
        )

    effects = []
    for _ in range(ntimes):
        observations = []
        for groups in grouped:
            for sample in rng.choices(groups, k=len(groups)):
                observations.extend(sample)
        effects.append(diff(observations))
    effects.sort()
    return {
        "n": len(raw),
        "clusters": sum(map(len, grouped)),
        "replicates": ntimes,
        "difference": round(diff(raw), 7),
        "lo": round(effects[math.ceil(0.025 * ntimes) - 1], 7),
        "hi": round(effects[math.ceil(0.975 * ntimes) - 1], 7),
        "higher": sum(b > a for a, b in raw),
        "lower": sum(b < a for a, b in raw),
    }


def measure(question, row, grade, citations):
    require(question.key == row["key"], "判读题号错位")
    n = len(question.facts)
    tech = question.family in ("blog", "topic")
    unknown = question.family == "unknown"
    require(len(row["refs"]) == len(citations), "引用数量不符")
    complete = (
        row["event"] == "done"
        and row["code"] == "ok"
        and row["mode"] == "chat"
        and bool(row["text"].strip())
    )
    refused = row["event"] == "done" and row["code"] == "insufficient"
    require(
        grade in ("abstain", "fail") or re.fullmatch("[01]" * n + r"!?", grade),
        "分项标记不合规",
    )
    if not complete:
        require(
            grade == ("abstain" if refused else "fail"), "不允许把非生成结果算作答对"
        )
    else:
        require(grade != "fail", "已生成回答不可算失败")
    partial = int(grade.rstrip("!"), 2) if grade not in ("abstain", "fail") else 0
    if grade in ("abstain", "fail"):
        outcome = grade
    elif unknown or grade.endswith("!") or partial.bit_count() != n:
        outcome = "wrong"
    else:
        outcome = "correct"
    success = outcome == ("abstain" if unknown else "correct")
    source_bits = 0
    supported = 0
    for ref, mark in zip(row["refs"], citations, strict=True):
        require(re.fullmatch("[01]" * n, mark), "引用判读不合规")
        bits = int(mark, 2) if ref["ok"] else 0
        source_bits |= bits
        supported += bool(bits & partial)
    first, end = row["prose_ms"], row["total_ms"]
    if complete:
        require(
            first is not None and end is not None and 0 <= first <= end,
            "回答计时不完整",
        )
    return {
        "pass": success,
        "outcome": outcome,
        "facts": partial.bit_count(),
        "grounded": (source_bits & partial).bit_count(),
        "source_facts": source_bits.bit_count(),
        "shown": len(row["refs"]),
        "linked": sum(r["ok"] for r in row["refs"]),
        "supported": supported,
        "target_source": any(
            r["post"] == question.post and r["ok"] for r in row["refs"]
        ),
        "fast": tech and complete and success and first <= 5000 and end <= 10000,
    }


def quality(marks, k):
    require(len(marks) > 0 and k >= 0, "错误代价或分母无效")
    counts = Counter(x["outcome"] for x in marks)
    return (counts["correct"] - k * counts["wrong"]) / len(marks)
