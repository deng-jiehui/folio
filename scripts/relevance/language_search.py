"""用和模型语言对照相同的四种问法检索，只评价首屏，保持原始排名与判读。"""

import argparse
import re
from collections import Counter
from pathlib import Path
from statistics import mean

from compare import OUT, QUESTIONS, inventory, load, save, search, sha
from dialog import documents, now, origin, pool
from language_pairs import SHEET, SOURCE, schedule
from load_quality import references
from pool_compare import LABELS, binding, paired
from ranking import metrics
from scores import require

PAGES = OUT / "language/search.json"
MARKS = QUESTIONS / "language-search.json"
SCORES = OUT / "language/search-scores.json"
FORMS = ("short", "domain", "zh_none", "en_none")
ANCHORS = {"short": "zh", "zh_none": "mix"}


def queries():
    result = {}
    for task in schedule():
        key, name = task["key"], task["arm"]
        if name in FORMS:
            result.setdefault(key, {})[name] = task["question"]
    require(
        len(result) == 30 and all(set(v) == set(FORMS) for v in result.values()),
        "缺少问法",
    )
    return result


def inputs():
    return {**binding(), "groups": sha(LABELS), "translations": sha(SHEET)}


def extra(key, ref, pages):
    return [pid for pid in pool(key, ref["target"], pages) if pid not in ref["grades"]]


def capture(path):
    require(not path.exists(), "不得覆盖已有检索测量")
    refs = references()
    report = {**inventory(), "inputs": inputs(), "cases": {}}
    for key, prompts in queries().items():
        pages = {}
        for name, query in prompts.items():
            pages[name] = [post["id"] for post in search(query)["items"]]
        ids = extra(key, refs[key], pages)
        docs = documents(ids, ["body", "visible"]) if ids else {}
        require(all(docs[i]["visible"] for i in ids), "有不可见候选")
        report["cases"][key] = {
            "requests": {name: sha(q) for name, q in prompts.items()},
            "pages": pages,
            "links": {i: origin(docs[i]) for i in ids},
        }
    save(path, {**report, "end": now()})


def template(path):
    run = load(path)
    refs = references()
    plan = queries()
    require(
        run["documents"] == 2_086_416
        and run["vectors"] == 0
        and run["inputs"] == inputs()
        and list(run["cases"]) == list(plan),
        "语料、对照题或判读基础改变",
    )
    labels = {}
    for question in load(SOURCE):
        key = question["key"]
        row = run["cases"][key]
        pages = row["pages"]
        require(
            list(plan[key]) == list(pages)
            and all(len(v) == len(set(v)) <= 20 for v in pages.values())
            and row["requests"] == {f: sha(q) for f, q in plan[key].items()},
            "请求或排名不完整",
        )
        ids = extra(key, refs[key], pages)
        require(
            ids == list(row["links"])
            and all(
                re.fullmatch(r"https://[a-z.]+/q/\d+", link)
                for link in row["links"].values()
            ),
            "补判帖或来源变动",
        )
        labels[key] = {"ids": ids, "grades": [None] * len(ids), "note": ""}
    return {"pages": sha(path), "topics": labels}


def grade_pool(ref, ids, labels):
    require(
        labels["ids"] == ids
        and len(labels["grades"]) == len(ids)
        and all(type(level) is int and level in (0, 1, 2) for level in labels["grades"])
        and (not ids or labels["note"].strip()),
        "判读缺失或错位",
    )
    return ref["grades"] | dict(zip(ids, labels["grades"], strict=True))


def item(ids, grades, target):
    group = metrics(ids, grades, 5)
    return {
        "hit": group["hit"],
        "direct": group["direct"],
        "precision": group["precision"],
        "origin5": int(target in ids[:5]),
        "origin20": int(target in ids[:20]),
    }


def compare(path, labels):
    blank = template(path)
    pages = load(path)["cases"]
    sheet = load(labels)
    refs = references()
    require(
        sheet["pages"] == blank["pages"]
        and sheet["topics"].keys() == blank["topics"].keys(),
        "判读和检索批次不对应",
    )
    previous = Counter()
    fresh = Counter()
    same = Counter()
    rows = {}
    for key, values in blank["topics"].items():
        mark = sheet["topics"][key]
        ref = refs[key]
        grades = grade_pool(ref, values["ids"], mark)
        previous.update(ref["grades"].values())
        fresh.update(mark["grades"])
        group = pages[key]["pages"]
        for form, style in ANCHORS.items():
            same[form] += group[form] == ref["forms"]["after"][style]
        rows[key] = {f: item(group[f], grades, ref["target"]) for f in FORMS}
    totals = {}
    for form in FORMS:
        totals[form] = {
            col: (mean if col == "precision" else sum)(
                r[form][col] for r in rows.values()
            )
            for col in ("hit", "direct", "precision", "origin5", "origin20")
        }
    changes = {
        f"{a}->{b}": {
            col: paired([(r[a][col], r[b][col]) for r in rows.values()])
            for col in ("hit", "direct", "precision", "origin5")
        }
        for a, b in [("short", "domain"), ("zh_none", "en_none")]
    }
    return {
        "pages": sha(path),
        "marks": sha(labels),
        "previous": {str(k): n for k, n in previous.items()},
        "fresh": {str(k): n for k, n in fresh.items()},
        "identical": dict(same),
        "totals": totals,
        "changes": changes,
        "cases": rows,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["capture", "blind", "score", "verify"])
    parser.add_argument("--pages", type=Path, default=PAGES)
    parser.add_argument("--labels", type=Path, default=MARKS)
    parser.add_argument("--scores", type=Path, default=SCORES)
    args = parser.parse_args()
    if args.action == "capture":
        capture(args.pages)
    if args.action in ("capture", "blind"):
        blank = template(args.pages)
        if args.action == "blind":
            save(args.labels, blank)
        print("待补判", sum(len(row["ids"]) for row in blank["topics"].values()))
        return
    result = compare(args.pages, args.labels)
    if args.action == "score":
        save(args.scores, result)
    else:
        require(load(args.scores) == result, "等义检索得分变化")
    print(result["totals"])


if __name__ == "__main__":
    main()
