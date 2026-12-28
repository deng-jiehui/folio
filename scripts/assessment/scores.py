"""从逐题证据离线复算检索、生成、引用、代码和多轮指标，遇到版本错配立即停止。"""

import argparse
import json
from collections import Counter, defaultdict
from statistics import mean

import dialog
from known import rank
from local import BENCH, PROOF, load, save, sha
from ranking import anchor_metrics, metrics
from sandbox import extract

FORMS = ("title", "partial", "keywords")
LANGS = ("zh", "mix", "en")


def require(yes, note):
    if not yes:
        raise ValueError(note)


def check_keys(rows, keys):
    values = [r["key"] for r in rows]
    require(
        len(set(values)) == len(values) and set(values) == set(keys),
        "遗漏、重复或多出题目",
    )


def dataset(name, *, proof=PROOF):
    record = load(proof / (name + ".json"))
    require(
        record["documents"] == 2_086_416 and record["vectors"] == 0,
        "不是同一个只读实验库",
    )
    return record


def anchors(name, *, proof=PROOF):
    info = dataset(name, proof=proof)
    manifest = BENCH / "manifest.json"
    picks = load(manifest)["picks"]
    ids = [p["id"] for p in picks]
    require(
        info["manifest"] == sha(manifest)
        and len(set(ids)) == 1000
        and [r["id"] for r in info["rows"]] == ids,
        "目标帖发生变化",
    )
    result = {}
    for form in FORMS:
        responses = [r[form] for r in info["rows"]]
        require(all(r["rank"] <= r["hits"] <= 20 for r in responses), "名次超出结果页")
        result[form] = {
            **anchor_metrics([r["rank"] for r in responses]),
            "errors": sum("error" in r for r in responses),
        }
    result["sites"] = dict(Counter(r["site"] for r in picks))
    return result


def natural(entries):
    candidates = dataset("pool")
    qrels = load(BENCH / "qrels.json")
    require(
        candidates["topics"] == sha(dialog.TOPICS)
        and qrels["pool_sha256"] == sha(PROOF / "pool.json"),
        "评分与候选页的版本不一致",
    )
    check_keys(entries, candidates["cases"])
    check_keys(entries, qrels["topics"])
    counter = Counter()
    results = {}
    for entry in entries:
        key, target = entry["key"], entry["post"]
        case = candidates["cases"][key]
        ids, pages = case["pool"], case["pages"]
        require(
            dialog.pool(key, target, pages) == ids
            and case["links"][ids.index(target)] == entry["source"],
            "候选集或原帖与问法不符",
        )
        judgments = qrels["topics"][key]["grades"]
        grades = dict(zip(ids, judgments, strict=True))
        counter.update(judgments)
        results[key] = {"positive": sum(x > 0 for x in judgments)}
        for style in LANGS:
            page = pages[style]
            results[key][style] = {
                **metrics(page, grades, 5),
                "origin20": int(target in page[:20]),
                "origin_rank": rank(target, page),
                "nonempty": int(bool(page)),
            }
    macro = {}
    for style in LANGS:
        rows = [v[style] for v in results.values()]
        macro[style] = {
            "n": len(rows),
            **{
                f: mean(row[f] for row in rows)
                for f in ("precision", "recall", "rr", "ndcg")
            },
            **{
                f: sum(row[f] for row in rows)
                for f in ("hit", "direct", "origin20", "nonempty")
            },
        }
    return {
        "grades": {str(k): v for k, v in sorted(counter.items())},
        "no_positive": sum(not r["positive"] for r in results.values()),
        "macro": macro,
        "per_topic": results,
    }


def normal(row):
    return row["event"] == "done" and row["code"] == "ok"


def strict(row, mark):
    return (
        normal(row)
        and row["mode"] == "chat"
        and mark["facts"] == "++"
        and mark["issue"] in ("ok", "minor")
    )


def references(rows, marks):
    pairs = []
    for row in rows:
        labels = marks[row["key"]]["cites"]
        require(
            len(labels) == len(row["checks"]) == len(row["sources"])
            and all(x in (0, 1, 2) for x in labels),
            "引用标注数、原文核查数与模型记录不一致",
        )
        pairs.extend(zip(row["checks"], labels, strict=True))
    return {
        "answered_with_refs": sum(bool(r["sources"]) for r in rows),
        "count": len(pairs),
        "valid": sum(ok for ok, _ in pairs),
        "grades": [sum(g == level for _, g in pairs) for level in range(3)],
        "supported_valid": sum(ok and g == 2 for ok, g in pairs),
    }


def facts(rows, marks, ranking):
    stats = Counter(n=len(rows))
    stats.update(
        {
            "points": 0,
            "both": 0,
            "strict": 0,
            "false": 0,
            "ok": 0,
            "incomplete": 0,
            "insufficient": 0,
            "calls": 0,
            "pass_with_ref": 0,
            "pass_supported": 0,
            "with_hit": 0,
            "pass_with_hit": 0,
        }
    )
    for row in rows:
        key = row["key"]
        label = marks[key]
        require(
            len(label["facts"]) == 2 and set(label["facts"]) <= set("+x-"),
            "无效的要点标注",
        )
        passed = strict(row, label)
        slug, style = key[:-2].split("-")
        found = ranking["per_topic"][slug][style]["hit"]
        stats["with_hit"] += found
        stats["pass_with_hit"] += found * passed
        stats["calls"] += row["timings"].get("model_calls", 0)
        stats["ok"] += normal(row) and row["mode"] == "chat"
        stats["incomplete"] += row["code"] == "incomplete"
        stats["insufficient"] += row["code"] == "insufficient"
        stats["points"] += label["facts"].count("+")
        stats["both"] += label["facts"] == "++"
        stats["strict"] += passed
        stats["false"] += label["issue"] == "false"
        stats["pass_with_ref"] += passed and bool(row["sources"])
        stats["pass_supported"] += passed and any(
            ok and x == 2 for ok, x in zip(row["checks"], label["cites"])
        )
    return {**stats, "refs": references(rows, marks)}


def multiturn(rows, marks):
    sessions = defaultdict(list)
    for row in rows:
        session, i = row["key"].split(".")
        require(int(i) == len(sessions[session]) + 1, "会话乱序")
        mark = marks[row["key"]]
        target = normal(row) and mark["target"]
        sessions[session].append((target, target and not mark["conflict"]))
    require(all(len(s) == 3 for s in sessions.values()), "必须保留三轮记录")
    values = list(sessions.values())
    return {
        "n": len(values),
        "targets": [sum(s[i][0] for s in values) for i in range(3)],
        "clean": [sum(s[i][1] for s in values) for i in range(3)],
        "complete": sum(all(r[0] for r in s) for s in values),
        "without_conflict": sum(all(r[1] for r in s) for s in values),
        "follow_both": sum(s[1][0] and s[2][0] for s in values),
    }


def verify_capture(name, entries, judgments, *, proof=PROOF):
    answer = dataset(name, proof=proof)
    rows = answer["rows"]
    src = proof / (name + ".json")
    require(answer["mode"] == name, "会话分类错误")
    if name in judgments["inputs"]:
        require(sha(src) == judgments["inputs"][name], "记录变化后必须重新独立判读")
        check_keys(rows, judgments[name])
    if name == "titles":
        require(answer["questions"] == sha(dialog.TOPICS), "原题组有变")
        require(len(rows) == len(entries), "原题数量错误")
        for row, entry in zip(rows, entries, strict=True):
            require(row["key"] == entry["key"] + ".1", "标题题号不符")
    else:
        spec = (
            dialog.TOPICS if name in ("facts", "chinese") else BENCH / (name + ".json")
        )
        require(answer["questions"] == sha(spec), "测试题版本不符")
        pairs = [
            (f"{key}.{i}", p)
            for key, prompts in dialog.sessions(name, entries)
            for i, p in enumerate(prompts, 1)
        ]
        require(
            pairs == [(r["key"], r["prompt"]) for r in rows], "问法、顺序或数量不一致"
        )
    require(all("continuation" not in r for r in rows), "不应发布续答凭据")
    return rows


def programs(rows, *, proof=PROOF, review=BENCH / "reviewed.json"):
    executed = load(proof / "execution.json")
    require(
        executed["capture"] == sha(proof / "code.json")
        and executed["review"] == sha(review),
        "代码或复核摘要变更",
    )
    solved = executed["rows"]
    check_keys(rows, solved)
    parsed = ran = passed = cases = good = 0
    for spec, row in zip(load(BENCH / "code.json"), rows, strict=True):
        item = solved[row["key"]]
        source = extract(row["text"])
        require(item["sha"] == sha(source or ""), "执行的代码与回答不一致")
        require(len(item["tests"]) == len(spec["cases"]) > 0, "代码用例数量错误")
        parsed += bool(source)
        ran += item["status"] == "ran"
        passed += item["status"] == "ran" and all(item["tests"])
        cases += len(item["tests"])
        good += sum(item["tests"])
    return {
        "n": len(rows),
        "extracted": parsed,
        "ran": ran,
        "passed": passed,
        "examples": cases,
        "successful": good,
    }


def evaluate():
    entries = load(dialog.TOPICS)
    require(len(entries) == 30, "不是预先固定的 30 个意图")
    ranking = natural(entries)
    judgments = load(BENCH / "judgments.json")
    result = {"known": anchors("known-before"), "natural": ranking}
    names = ("facts", "chinese", "titles", "context", "unknown", "code", "example")
    sets = {name: verify_capture(name, entries, judgments) for name in names}
    all_rows = [r for rows in sets.values() for r in rows]
    result["events"] = {
        "planned": len(all_rows),
        "status": dict(Counter(r["event"] + "/" + r["code"] for r in all_rows)),
        "model_calls": sum(r["timings"].get("model_calls", 0) for r in all_rows),
        "vector": sum(r["timings"].get("vector", False) for r in all_rows),
        "refs": sum(len(r["sources"]) for r in all_rows),
        "checked": sum(sum(r["checks"]) for r in all_rows),
    }
    result["facts"] = facts(sets["facts"], judgments["facts"], ranking)
    pool = dataset("pool")["cases"]
    for style in LANGS:
        name = "chinese" if style == "zh" else "facts"
        rows = [r for r in sets[name] if r["key"].endswith("-" + style + ".1")]
        for r in rows:
            pages = pool[r["key"].split("-")[0]]["pages"]
            require(r.get("ids") == pages[style], "问答并发列表与标注页不符")
        result[style] = facts(rows, judgments[name], ranking)
    result["subjects"] = {}
    for topic in ("P", "G", "V", "L", "S", "D"):
        rows = [r for r in sets["facts"] if r["key"].startswith(topic)]
        result["subjects"][topic] = facts(rows, judgments["facts"], ranking)
    for mode in ("unknown", "context", "titles"):
        result[mode] = {"refs": references(sets[mode], judgments[mode])}
    result["unknown"]["verdicts"] = dict(
        Counter(x["verdict"] for x in judgments["unknown"].values())
    )
    result["context"].update(multiturn(sets["context"], judgments["context"]))
    result["code"] = programs(sets["code"])
    result["example"] = [
        {
            "code": r["code"],
            "chars": len(r["text"]),
            "total_ms": r["timings"].get("total_ms"),
            "refs": len(r["sources"]),
        }
        for r in sets["example"]
    ]
    return result


def compare():
    left, right = [dataset("known-" + x)["rows"] for x in ("before", "after")]
    require(anchors("known-after") == anchors("known-before"), "前后排序指标变化")
    records = [
        a[key] == b[key] and "order" in b[key]
        for a, b in zip(left, right, strict=True)
        for key in FORMS
    ]
    require(all(records), "关键词顺序变化或请求失败")
    a, b = [dataset("pages-" + x)["rows"] for x in ("before", "after")]
    require(a == b and bool(a), "完整响应变化")
    require(dataset("pages-after").get("repeated"), "未检查重复请求")
    require(
        dataset("pool")["cases"] == dataset("pool-after")["cases"],
        "自然题完整候选、来源或顺序变化",
    )
    return {
        "same_ranked_pages": sum(records),
        "same_responses": len(a),
        "same_questions": len(dataset("pool")["cases"]) * len(LANGS),
        "second_pages": sum(p["page"] == 2 for p in a),
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--compare", action="store_true")
    parser.add_argument("--record", action="store_true")
    options = parser.parse_args()
    report = evaluate()
    if options.compare:
        report["regression"] = compare()
    target = PROOF / "scores.json"
    if options.record:
        save(target, report)
    elif target.exists():
        previous = load(target)
        if not options.compare:
            previous.pop("regression", None)
        require(previous == report, "得分与留存记录不符")
    report["natural"].pop("per_topic")
    report.pop("subjects")
    print(json.dumps(report, indent=2, ensure_ascii=False))
