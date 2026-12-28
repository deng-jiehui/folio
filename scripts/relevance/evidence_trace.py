"""用已保存的首屏顺序和实验库实文重放归档选段，区分候选、摘要、阈值与回答。"""

import argparse
import json
import math
import os
import re
import subprocess
from collections import Counter
from pathlib import Path

from compare import OUT, QUESTIONS, ROOT, inventory, load, save, sha
from load_quality import references
from local import now
from prior import RAG_DELTA, relevance_files, restore
from scores import require, strict

PATH = OUT / "excerpt-trace.json"
PROFILE = OUT / "reason"
MARKS = QUESTIONS / "reason/judgments.json"


def explain(gate, items):
    require(gate in {"format", "unsupported", ""}, "未知的入口状态")
    require(not gate or not items, "未进入选段却有候选")
    if gate or not items:
        return gate or "no_excerpt", None
    ranks = Counter()
    for rec in items:
        require(
            1 <= rec["rank"] <= 6
            and rec["anchor"]
            and re.fullmatch(r"[0-9a-f]{64}", rec["digest"])
            and all(math.isfinite(rec[k]) for k in ("title", "weight", "body")),
            "候选排名、摘要或打分无效",
        )
        ranks[rec["rank"]] += 1
    require(max(ranks.values()) <= 4, "选段超过每篇上限")
    shortlist = [r for r in items if r["title"] >= -3.25]
    if not shortlist:
        return "title", None
    shortlist = [r for r in shortlist if r["body"] >= 0]
    if not shortlist:
        return "body", None

    def combined(r):
        return 0.52 * r["title"] + 0.48 * r["body"] + r["weight"]

    best = max(shortlist, key=combined)
    if combined(best) < 0.15:
        return "combined", None
    return "selected", best


def replay():
    info = inventory()
    result = subprocess.run(
        [
            "go",
            "test",
            "-buildvcs=false",
            "-tags",
            "lab",
            "-v",
            "-count=1",
            "-timeout=9m",
            "-run",
            "^TestArchiveExcerptAudit$",
            "./internal/answer",
        ],
        check=False,
        env={**os.environ, "XNS_EXCERPT_AUDIT": "1"},
        cwd=ROOT,
        timeout=570,
        stdout=subprocess.PIPE,
        encoding="utf-8",
        errors="replace",
    )
    if result.returncode:
        raise RuntimeError(result.stdout[-1000:])
    rows = [
        json.loads(line.removeprefix("XNS_TRACE "))
        for line in result.stdout.splitlines()
        if line.startswith("XNS_TRACE ")
    ]
    return {**info, "end": now(), "rows": rows}


def ablation(left, right):
    """两批请求按同一问题配对。只按融合组最终有无引文分层。"""
    require(left.keys() == right.keys(), "配对集合不同")
    output = {}
    for name, present in (("cited", True), ("uncited", False)):
        gained, lost = [], []
        n = before = after = same = 0
        for key, (base, mark) in left.items():
            new, label = right[key]
            require(
                base["prompt"] == new["prompt"]
                and not base["sources"]
                and base["key"] == new["key"] == key,
                "未能对齐无归档与有归档组",
            )
            if bool(new["sources"]) != present:
                continue
            x, y = strict(base, mark), strict(new, label)
            n += 1
            same += base["text"] == new["text"]
            before += x
            after += y
            if x != y:
                (gained if y else lost).append(key)
        output[name] = {
            "n": n,
            "before": before,
            "after": after,
            "identical": same,
            "gained": gained,
            "lost": lost,
        }
    return output


def source_digest(path):
    """上一轮的选段记录绑定原版应用和只读重放程序。新版工具额外读取了标签。"""
    key = path.relative_to(ROOT).as_posix()
    if key == "internal/answer/archive.go":
        return sha(relevance_files()[key])
    if key == "internal/answer/excerpt_lab_test.go":
        change = load(RAG_DELTA.parent / "trace-reader.json")
        return sha(restore(path.read_bytes(), change, change["original"]))
    return sha(path)


def assess(trace):
    require(
        trace["documents"] == 2_086_416 and trace["vectors"] == 0,
        "语料与评测不符",
    )
    pool = references()
    marks = load(MARKS)
    cases = {}
    paired_groups = {}
    control = load(QUESTIONS / "basic/judgments.json")
    results = {key: Counter() for key in ["zh", "mix", "en"]}
    for group in ["chinese", "facts"]:
        batches = []
        for arm, labels in (("basic", control), ("reason", marks)):
            rows = load(OUT / arm / f"{group}.json")["rows"]
            batch = {r["key"]: (r, labels[group][r["key"]]) for r in rows}
            require(len(rows) == len(batch), "题号重复")
            batches.append(batch)
        paired_groups[group] = ablation(*batches)
        for r in load(PROFILE / f"{group}.json")["rows"]:
            key = r["key"]
            require(
                not r["timings"]["vector"] and key not in cases, "重复或叠加了其他排序"
            )
            cases[key] = r, marks[group][key]
    require([r["key"] for r in trace["rows"]] == list(cases), "首屏题序错位")
    differences = []
    for entry in trace["rows"]:
        key = entry["key"]
        row, mark = cases[key]
        q, lang = key.split(".")[0].split("-")
        page = row["ids"]
        ref = pool[q]
        require(page == ref["forms"]["after"][lang], "排序与原版采集不符")
        outcome, best = explain(entry["gate"], entry["items"] or [])
        count = results[lang]
        count["n"] += 1
        count[outcome] += 1
        count["shared"] += int(row["timings"]["shared_candidates"])
        count["candidate_snippets"] += len(entry["items"] or [])
        direct = {i + 1 for i, pid in enumerate(page[:5]) if ref["grades"][pid] == 2}
        if direct:
            count["answer_in_top5"] += 1
            if any(it["rank"] in direct for it in entry["items"] or []):
                count["excerpt_from_direct_available"] += 1
            if best and best["rank"] in direct:
                count["selected_from_direct"] += 1
            if 2 in mark["cites"]:
                count["support_with_direct"] += 1
            if strict(row, mark):
                count["passed_with_direct"] += 1
        observed = [
            (s["post_id"], s["anchor"], sha(s["quote"])) for s in row["sources"]
        ]
        predicted = (
            []
            if best is None
            else [(page[best["rank"] - 1], best["anchor"], best["digest"])]
        )
        if observed != predicted:
            differences.append(key)
        count["visible"] += bool(observed)
        count["support"] += 2 in mark["cites"]
        if strict(row, mark):
            count["passed"] += 1
            count["passed_with_support"] += 2 in mark["cites"]
            count["passed_with_source"] += bool(observed)
    return {
        "source": {
            f.relative_to(ROOT).as_posix(): source_digest(f)
            for f in (
                PROFILE / "chinese.json",
                PROFILE / "facts.json",
                MARKS,
                OUT / "basic/chinese.json",
                OUT / "basic/facts.json",
                QUESTIONS / "basic/judgments.json",
                ROOT / "internal/answer/archive.go",
                ROOT / "internal/answer/excerpt_lab_test.go",
            )
        },
        "summary": {lang: dict(c) for lang, c in results.items()},
        "discrepancies": differences,
        "paired": paired_groups,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["capture", "verify"])
    parser.add_argument("--output", type=Path, default=PATH)
    args = parser.parse_args()
    if args.action == "capture":
        require(not args.output.exists(), "不会覆盖已有重放")
        trace = replay()
        trace["checks"] = assess(trace)
        save(args.output, trace)
    else:
        trace = load(args.output)
        require(assess(trace) == trace["checks"], "重放证据有变化")
    print(trace["checks"]["summary"])
    print("与实际显示不符", trace["checks"]["discrepancies"])


if __name__ == "__main__":
    main()
