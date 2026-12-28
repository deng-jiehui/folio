"""检索打分与查询构造。"""

import math
import re
from statistics import mean

STOP = {
    "how",
    "what",
    "with",
    "from",
    "are",
    "using",
    "two",
    "the",
    "for",
    "and",
    "can",
    "this",
    "that",
    "into",
    "not",
    "does",
    "without",
    "why",
    "when",
    "which",
    "get",
    "where",
    "there",
    "after",
    "you",
    "have",
    "only",
    "any",
    "should",
    "first",
}


def metrics(ids, qrels, k):
    """0 不相关、1 部分有用、2 直接解决。前 k 缺位补 0，未标注时报错。"""
    if k < 1 or len(ids) != len(set(ids)) or set(ids[:k]) - qrels.keys():
        raise ValueError("候选重复、未标注或截断位置无效")
    if set(qrels.values()) - {0, 1, 2}:
        raise ValueError("无效的相关度")
    grades = [qrels[x] for x in ids[:k]]
    relevant = sum(x > 0 for x in qrels.values())
    ranks = [i for i, g in enumerate(grades, 1) if g]

    def dcg(values):
        return sum((2**v - 1) / math.log2(i + 2) for i, v in enumerate(values))

    best = dcg(sorted(qrels.values(), reverse=True)[:k])
    return {
        "precision": len(ranks) / k,
        "recall": len(ranks) / relevant if relevant else 0,
        "rr": 1 / ranks[0] if ranks else 0,
        "ndcg": dcg(grades) / best if best else 0,
        "direct": int(2 in grades),
        "hit": int(bool(ranks)),
    }


def anchor_metrics(ranks):
    """只有一个已知目标。未找到记 0，不能删掉这些题。"""
    if not ranks or any(type(i) is not int or not 0 <= i <= 20 for i in ranks):
        raise ValueError("原帖名次超出单页范围")
    result = {"n": len(ranks)}
    for k in (1, 5, 10, 20):
        result[f"hit{k}"] = sum(0 < r <= k for r in ranks)
        result[f"mrr{k}"] = mean(1 / r if 0 < r <= k else 0 for r in ranks)
        result[f"ndcg{k}"] = mean(
            1 / math.log2(1 + r) if 0 < r <= k else 0 for r in ranks
        )
    return result


def variants(title):
    """同一标题的三个预先定义版本，排除网址和不足三个实词的极短标题。"""
    if re.search(r"@|://|www\.", title):
        return None
    words = re.findall(r"\b[A-Za-z]{2,24}\b", title)
    terms = list(
        dict.fromkeys(w.lower() for w in words if len(w) >= 3 and w.lower() not in STOP)
    )
    if len(words) < 6 or len(terms) < 3:
        return None
    return {
        "title": title,
        "partial": " ".join(words[::2]),
        "keywords": " ".join(terms[:3]),
    }
