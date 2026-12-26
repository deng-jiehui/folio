"""手册中的样本、分位数、首篇排名均来自保留的离线复算报告。"""

import hashlib

from layout import PROOF, ROOT, proof

BASE = ("evaluation3", "b03", "固定回归", "v1")
WORDING = ("wording3", "h03", "不同问法", "v2")
FIRST = ("wording", "h01", "修订前", "v2")
INITIAL = ("acceptance", "a01", "首次新帖", "v3")
MIDDLE = ("acceptance2", "a02", "新帖中间版", "v3")
RETEST = ("acceptance3", "a03", "新帖回归", "v3")
BLIND = ("holdout", "u01", "独立初测", "v4")
FOURTH = ("holdout3", "u03", "第四套回归", "v4")
ACCEPT = ("fresh", "x01", "独立新题首测", "v5")
LATEST = ("fresh2", "x02", "第五套回归", "v5")
PAIRS = (BASE, WORDING, RETEST, FOURTH, LATEST)
METHOD = {
    "off": "关闭",
    "keyword": "关键词",
    "hybrid": "混合",
    "rerank": "重排",
}


def evidence(batch, path):
    return PROOF + batch[0] + "/" + batch[1] + "-" + path


def load_results(batch):
    folder, code, _, version = batch
    results = proof(folder + "/" + code + "-report.json")
    source = ROOT / ("bench/community/corpus-" + version + ".json")
    assert results["digest"] == hashlib.sha256(source.read_bytes()).hexdigest()
    assert results["label"] == code and results["totals"]["n"] == 1600
    groups = results["batches"]
    assert len(groups) == 16 and len(results["scores"]) == 3
    assert len({r["id"] for r in groups}) == len(groups)
    assert all(r["stats"]["n"] == 100 for r in groups)
    return results


def label(row):
    temp = "冷" if row["phase"] == "cold" else "热"
    return METHOD[row["method"]] + f"  {row['concurrency']}{temp}"


def interval(values):
    if not values["n"]:
        return "—"
    return f"{values['p50']:.1f} / {values['p95']:.1f}"


def percent(n, total):
    if not total:
        return "—"
    return f"{n / total:.1%}"


def subset(report, method=None):
    return [
        row
        for row in report["batches"]
        if method is None and row["method"] != "off" or row["method"] == method
    ]


def peak(report, key):
    return max(
        r["stats"][key]["p95"]
        for r in report["batches"]
        if r["stats"][key]["n"]
    )


def ranking(report, method):
    return next(r for r in report["scores"] if r["method"] == method)


def performance(b, batch, report):
    b.page(
        batch[2] + "的浏览器实测",
        (
            "每行 100 次，时间单位为毫秒，按 P50 / P95 列示。"
            "方案后的数字是并发数。首段与完整只统计正常回答，拒答另列。"
        ),
    )
    rows = []
    for item in report["batches"]:
        stats = item["stats"]
        rows.append(
            (
                label(item),
                interval(stats["list"]),
                interval(stats["first"]),
                interval(stats["complete"]),
                interval(stats["rejected"]),
                str(stats["errors"]),
            )
        )
    b.table(
        ["方案", "帖子可见", "带引首段", "完整回答", "拒答结束", "失败"],
        rows,
        [16, 18, 20, 20, 18, 8],
        center=range(1, 6),
        size=10,
        pad=57,
    )
    t = report["totals"]
    groups = report["batches"]
    counts = {
        key: sum(row["stats"][key]["n"] for row in groups)
        for key in ("list", "first", "complete", "rejected", "emptyList")
    }
    b.h("样本和异常")
    b.text(
        f"有帖 {counts['list']} 次，空列表 {counts['emptyList']} 次，"
        f"带引首段 {counts['first']} 次，正常完成 {counts['complete']} 次，"
        f"明确拒答 {counts['rejected']} 次。关闭组仅比较列表。"
        f"列表故障 {t['listErrors']} 次，解答故障 {t['errors']} 次，"
        f"请求或模型超时 {t['timeouts']} 次，模型回退 {t['fallbacks']} 次，"
        f"检索回退 {t['rankingFallbacks']} 次。"
    )
    b.note(
        f"批次 {batch[1]}。拒答列包含实际给出的全部拒答，"
        "正确拒答另按标注核算。"
        "表内横线表示该项没有计时样本。"
    )
    b.links(
        ("分组明细", evidence(batch, "groups.csv")),
        ("逐题记录", evidence(batch, "items.csv")),
        ("完整报告", evidence(batch, "report.json")),
        ("排名原始行", evidence(batch, "rank.jsonl")),
    )
