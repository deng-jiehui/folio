"""在多个版本共同的判断池上计算排名，保留旧等级并拒绝遗漏、串题和名次漂移。"""

import argparse
import math
import random
from collections import Counter
from pathlib import Path
from statistics import mean

from compare import BENCH, OUT, PROOF, QUESTIONS, load, save, sha
from dialog import TOPICS, pool
from known import rank
from ranking import metrics
from scores import LANGS, require

FILES = {
    "before": "pool-fresh.json",
    "lexical": "pool-terms.json",
    "after": "pool-hybrid.json",
}
LABELS = QUESTIONS / "extensions.json"


def joint(key, target, arms):
    pages = {
        f"{arm}-{lang}": items
        for arm, rows in arms.items()
        for lang, items in rows.items()
    }
    return pool(key, target, pages)


def score(arms, grades, target):
    output = {}
    for name, forms in arms.items():
        require(set(forms) == set(LANGS), "问法缺失")
        output[name] = {}
        for style, items in forms.items():
            require(len(items) <= 20, "候选超过首屏")
            output[name][style] = {
                **metrics(items, grades, 5),
                "origin_rank": rank(target, items),
                "origin20": int(target in items),
                "origin5": int(target in items[:5]),
                "nonempty": int(bool(items)),
            }
    return output


def paired(pairs):
    """对同一意图的前后差做配对重抽样。仅二值指标给出精确双侧配对检验。"""
    diffs = [b - a for a, b in pairs]
    more, less = sum(v > 0 for v in diffs), sum(v < 0 for v in diffs)
    n = len(pairs)
    rng = random.Random(20261227)
    samples = sorted(sum(rng.choices(diffs, k=n)) / n for _ in range(10000))
    stats = {
        "n": n,
        "win": more,
        "loss": less,
        "same": n - more - less,
        "delta": mean(diffs),
        "interval": [samples[249], samples[9749]],
    }
    if all(x in (0, 1) for pair in pairs for x in pair):
        m = more + less
        tail = sum(math.comb(m, j) for j in range(min(more, less) + 1))
        stats["p_exact"] = min(1.0, 2 * tail / (2**m))
    return stats


def candidates(files=FILES):
    entries = load(TOPICS)
    frozen = load(PROOF / "pool.json")
    labels = load(BENCH / "qrels.json")
    require(labels["pool_sha256"] == sha(PROOF / "pool.json"), "原池发生变化")
    keys = {entry["key"] for entry in entries}
    pools = {arm: load(OUT / file) for arm, file in files.items()}
    require(pools["before"]["cases"] == frozen["cases"], "优化前实际排名有变化")
    for data in pools.values():
        require(
            data["documents"] == 2_086_416
            and data["vectors"] == 0
            and data["topics"] == sha(TOPICS)
            and set(data["cases"]) == keys,
            "检索范围或问法改变",
        )
    result = {}
    for entry in entries:
        key, target = entry["key"], entry["post"]
        base = frozen["cases"][key]["pool"]
        known = dict(zip(base, labels["topics"][key]["grades"], strict=True))
        forms, links = {}, {}
        for arm, data in pools.items():
            case = data["cases"][key]
            forms[arm] = case["pages"]
            require(
                pool(key, target, case["pages"]) == case["pool"], "候选池与名次不符"
            )
            for uid, url in zip(case["pool"], case["links"], strict=True):
                require(links.setdefault(uid, url) == url, "同一帖子存在不同归档链接")
            require(links[target] == entry["source"], "原题归属不符")
        unseen = [uid for uid in joint(key, target, forms) if uid not in known]
        result[key] = {
            "target": target,
            "known": known,
            "forms": forms,
            "unseen": unseen,
            "links": links,
        }
    return result


def binding():
    return {
        "topics": sha(TOPICS),
        "old_labels": sha(BENCH / "qrels.json"),
        **{name: sha(OUT / file) for name, file in FILES.items()},
    }


def template():
    extension = {}
    for key, info in candidates().items():
        unseen = info["unseen"]
        extension[key] = {"ids": unseen, "grades": [None] * len(unseen), "note": ""}
    return {"inputs": binding(), "topics": extension}


def evaluate():
    labels = load(LABELS)
    cases = candidates()
    require(
        set(labels["topics"]) == set(cases) and labels["inputs"] == binding(),
        "池或标签发生变化",
    )
    grades_total, additions = Counter(), Counter()
    details = {stage: {} for stage in FILES}
    positive = {}
    for key, info in cases.items():
        ext = labels["topics"][key]
        require(
            ext["ids"] == info["unseen"] and (ext["note"] or not ext["ids"]),
            "需要补判或说明",
        )
        grades = dict(zip(ext["ids"], ext["grades"], strict=True))
        require(
            all(type(g) is int and g in (0, 1, 2) for g in grades.values()),
            "等级不合法",
        )
        additions.update(grades.values())
        grades.update(info["known"])
        grades_total.update(grades.values())
        positive[key] = sum(g > 0 for g in grades.values())
        for stage, result in score(info["forms"], grades, info["target"]).items():
            details[stage][key] = result
    summary = {}
    for stage, records in details.items():
        summary[stage] = {}
        for style in LANGS:
            rows = [record[style] for record in records.values()]
            summary[stage][style] = {
                "n": len(rows),
                **{
                    k: sum(r[k] for r in rows)
                    for k in ("nonempty", "hit", "direct", "origin5", "origin20")
                },
                **{
                    k: mean(r[k] for r in rows)
                    for k in ("precision", "recall", "rr", "ndcg")
                },
            }
    changes = {}
    for arm in ("before", "lexical"):
        changes[arm] = {}
        for style in LANGS:
            changes[arm][style] = {
                metric: paired(
                    [
                        (
                            details[arm][key][style][metric],
                            details["after"][key][style][metric],
                        )
                        for key in cases
                    ]
                )
                for metric in ("hit", "direct", "ndcg")
            }
    return {
        "macro": summary,
        "pair_to_after": changes,
        "positive": positive,
        "per_topic": details,
        "grades": [grades_total[i] for i in range(3)],
        "added": [additions[i] for i in range(3)],
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["template", "score"])
    parser.add_argument("out", type=Path)
    args = parser.parse_args()
    data = template() if args.action == "template" else evaluate()
    save(args.out, data)
    if args.action == "score":
        print(data["macro"])


if __name__ == "__main__":
    main()
