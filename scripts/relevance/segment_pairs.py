"""固定候选、顺序与权重，只切换进入本机片段重排器的问句。"""

import argparse
import json
import os
import subprocess
from pathlib import Path

from compare import OUT, QUESTIONS, ROOT, inventory, load, save, sha
from evidence_trace import PATH, assess, explain
from language_search import queries
from load_quality import references
from local import now
from pool_compare import paired
from scores import require

RUN = OUT / "language/segments.json"
MARKS = QUESTIONS / "segment-marks.json"
SCORES = OUT / "language/segment-scores.json"
GO = ROOT / "internal/answer/segment_pairs_lab_test.go"
STYLES = {"zh": ("short", "domain"), "mix": ("zh_none", "en_none")}
COLS = ("selected", "from_direct", "supports")


def tasks():
    return {
        f"{k}-{lang}.1": [prompts[x] for x in styles]
        for k, prompts in queries().items()
        for lang, styles in STYLES.items()
    }


def decide(first, second):
    require(len(first) == len(second) and first, "候选缺少或数目不一致")
    for a, b in zip(first, second, strict=True):
        require(
            all(a[k] == b[k] for k in ("rank", "anchor", "digest", "weight")),
            "两次重排的材料、顺序或先验权重不符",
        )
    return explain("", first)[1], explain("", second)[1]


def review(choice, labels, direct):
    if choice is None:
        return (0, 0, 0)
    record = labels.get(choice["digest"], {})
    support = record.get("supports")
    require(
        type(support) is int and support in (0, 1) and record.get("why", "").strip(),
        "入选片段没有逐项核对",
    )
    return (1, int(choice["rank"] in direct), support)


def decisions(data):
    base = load(PATH)
    require(
        base["checks"] == assess(base) and not base["checks"]["discrepancies"],
        "首轮重放与真实引文不符",
    )
    rows = {r["key"]: r for r in base["rows"]}
    inputs = tasks()
    require(
        data["documents"] == 2_086_416
        and data["vectors"] == 0
        and data["control"] == sha(PATH)
        and data["runner"] == sha(GO)
        and sorted(r["key"] for r in data["rows"]) == sorted(inputs),
        "片段测量范围有误",
    )
    for row in data["rows"]:
        key = row["key"]
        require(row["requests"] == list(map(sha, inputs[key])), "改写的问题不符")
        entry = rows[key]
        require(
            not entry["gate"] and entry["items"] == row["variants"][0],
            f"原始内容和打分复查不符 {key}",
        )
        yield key, decide(*row["variants"])


def capture(path, blind):
    require(not path.exists() and not blind.exists(), "不能覆盖片段测量")
    prompts = tasks()
    data = {**inventory(), "control": sha(PATH), "runner": sha(GO), "rows": []}
    result = subprocess.run(
        [
            "go",
            "test",
            "-tags",
            "lab",
            "-buildvcs=false",
            "-count=1",
            "-timeout=6m",
            "-run",
            "^TestFixedArchiveExcerpts$",
            "-v",
            "./internal/answer",
        ],
        cwd=ROOT,
        env={
            **os.environ,
            "XNS_SEGMENT_PAIRS": "1",
            "XNS_PAIR_INPUTS": json.dumps(prompts, ensure_ascii=False),
        },
        timeout=390,
        encoding="utf-8",
        stdout=subprocess.PIPE,
        errors="strict",
        check=False,
    )
    require(result.returncode == 0, "对照组重排失败")
    fragments = {}
    for line in result.stdout.splitlines():
        if not line.startswith("XNS_PAIR "):
            continue
        row = json.loads(line.removeprefix("XNS_PAIR "))
        key = row["key"]
        row["requests"] = list(map(sha, prompts[key]))
        local = {}
        for candidate, quote in zip(row["variants"][0], row.pop("quotes"), strict=True):
            require(sha(quote) == candidate["digest"], "原句摘要不符")
            local[candidate["digest"]] = quote
        fragments[key] = local
        data["rows"].append(row)
    data["end"] = now()
    choices = {}
    for key, pair in decisions(data):
        k = key.split("-")[0]
        group = choices.setdefault(k, {})
        for winner in pair:
            if winner:
                digest = winner["digest"]
                group[digest] = fragments[key][digest]
    save(blind, {k: dict(sorted(v.items())) for k, v in choices.items()})
    save(path, data)
    print("去重后需要核对的原句", sum(map(len, choices.values())))


def evaluate(path, labels):
    groups = load(labels)
    refs = references()
    rows = {s: {} for variants in STYLES.values() for s in variants}
    wanted = {}
    for key, choices in decisions(load(path)):
        k, lang = key.split(".")[0].split("-")
        ref = refs[k]
        direct = {
            i
            for i, pid in enumerate(ref["forms"]["after"][lang][:5], 1)
            if ref["grades"][pid] == 2
        }
        digests = wanted.setdefault(k, set())
        for name, choice in zip(STYLES[lang], choices, strict=True):
            if choice:
                digests.add(choice["digest"])
            measures = review(choice, groups[k], direct)
            rows[name][k] = dict(zip(COLS, measures, strict=True))
    require({k: set(v) for k, v in groups.items()} == wanted, "评分与片段集合不一致")
    total = {
        name: {c: sum(item[c] for item in group.values()) for c in COLS}
        for name, group in rows.items()
    }
    changes = {
        f"{a}->{b}": {
            c: paired([(row[c], rows[b][k][c]) for k, row in rows[a].items()])
            for c in COLS
        }
        for a, b in STYLES.values()
    }
    return {
        "run": sha(path),
        "grades": sha(labels),
        "distinct": sum(map(len, wanted.values())),
        "totals": total,
        "changes": changes,
        "cases": rows,
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["capture", "score", "verify"])
    parser.add_argument("--run", type=Path, default=RUN)
    parser.add_argument("--labels", type=Path, default=MARKS)
    parser.add_argument("--blind", type=Path)
    parser.add_argument("--scores", type=Path, default=SCORES)
    args = parser.parse_args()
    if args.action == "capture":
        if not args.blind:
            parser.error("需指定本地匿名判读路径")
        capture(args.run, args.blind)
        return
    result = evaluate(args.run, args.labels)
    if args.action == "score":
        save(args.scores, result)
    else:
        require(load(args.scores) == result, "片段统计与逐题不符")
    print(result["totals"])


if __name__ == "__main__":
    main()
