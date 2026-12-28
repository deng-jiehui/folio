"""核对中文简问资料对照，把直接生成与正式 API 结果分开保存。"""

import argparse
import json
from collections import Counter
from pathlib import Path

import rag_ablate as ablate
from rag_trace import (
    BASE,
    BOOK,
    RUNS,
    digest,
    load,
    part_id,
    require,
    rows_for,
    save,
    sha,
    verify_archive,
)

# 旧版的原题、判准和重抽样方法由 rag_trace 定位。
# isort: split
from evaluate import switches
from holdout import anonymous, uid
from language_pairs import with_details
from pool_compare import paired

SOURCE = RUNS / "context-selected.json"
RESPONSES = RUNS / "context-answers.json"
MARKS = BOOK / "context-marks.json"
SCORES = RUNS / "context-scores.json"


def check_sequence(rows, packets):
    tasks = ablate.design(packets)
    require(len(rows) == len(tasks) == 60, "对照问题不完整")
    for row, job in zip(rows, tasks, strict=True):
        ablate.check(row, job)
        require(
            row.keys()
            <= {
                "arm",
                "key",
                "request",
                "event",
                "code",
                "mode",
                "text",
                "ms",
                "at",
                "completion_tokens",
            }
            and row["ms"] >= 0
            and row["mode"] == "chat",
            "不应记录隐藏推理或其他字段",
        )
        require(
            row["code"] != "ok" or (row["event"] == "done" and row["text"].strip()),
            "生成状态与正文不一致",
        )


def dataset(packets, batch):
    ablate.check_profile(batch["profile"])
    check_sequence(batch["rows"], packets)
    ablate.check_activity(
        batch["activity"], [x["key"] + "/" + x["arm"] for x in batch["rows"]]
    )
    require(
        batch["selected"] == {key: digest(v) for key, v in packets.items()},
        "材料的组次、原句或帖子版次不同",
    )
    raw = {
        k: [{n: v for n, v in item.items() if n != "credit"} for item in docs]
        for k, docs in packets.items()
    }
    encoded = json.dumps(raw, ensure_ascii=False, separators=(",", ":")) + "\n"
    require(sha(encoded) == batch["input"], "材料与运行时的输入摘要不同")
    return {
        arm: [row for row in batch["rows"] if row["arm"] == arm]
        for arm in ("old", "new")
    }


def publish(source, destination):
    entries = load(source)
    require(
        {k for k in entries}
        == set(load(RUNS / "pilots.json")["selection"][-1]["passages"])
        & {x["key"] + "-zh.1" for x in ablate.base_jobs()},
        "对照材料的题号有变",
    )
    verify_archive(entries)
    save(destination, entries)


def score():
    packets = load(SOURCE)
    batch = load(RESPONSES)
    data = dataset(packets, batch)
    require(
        all(
            batch["profile"]["origin_sha"]
            == load(RUNS / f"{arm}/runtime.json")["origin_sha"]
            for arm in ("control", "after")
        ),
        "两版应用与固定资料实验没有使用同一服务",
    )
    marks = load(MARKS)
    require(marks.keys() == {uid(r) for r in batch["rows"]}, "正文与判读集合有变")
    results = {key: with_details(rows, marks) for key, rows in data.items()}
    first, last = [item["cases"] for item in results.values()]
    actual = load(RUNS / "after/packets.json")
    baseline = rows_for(BASE)
    measured = rows_for(RUNS / "control")
    pilot = load(RUNS / "pilots.json")["selection"][-1]["passages"]
    different = {"old": [], "new": []}
    for key, items in packets.items():
        require(
            all(p.get("credit", "").startswith("[原回答]") for p in items),
            "材料缺少归档署名",
        )
        require(
            [part_id(key, p) for p in items] == [k for k, _ in pilot[key]],
            "回放来源有变",
        )
        if [part_id(key, p) for p in baseline[key]["sources"]] != [
            part_id(key, p) for p in measured[key]["sources"]
        ]:
            different["old"].append(key)
        if digest(actual.get(key, [])) != digest(items):
            different["new"].append(key)
    return {
        "source": sha(SOURCE),
        "output": sha(RESPONSES),
        "marks": sha(MARKS),
        "scores": results,
        "cases": switches(first, last, list(first)),
        "changes": paired([(first[k], last[k]) for k in first]),
        "differs_from_api": different,
        "status": dict(Counter(r["code"] for r in batch["rows"])),
        "identical_inputs": [
            a["key"]
            for a, b in zip(*data.values(), strict=True)
            if a["request"] == b["request"]
        ],
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("publish", "blind", "record", "verify"))
    parser.add_argument("--input", type=Path, default=SOURCE)
    parser.add_argument("--answers", type=Path, default=RESPONSES)
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    if args.action == "publish":
        publish(args.input, SOURCE)
        return
    if args.action == "blind":
        if not args.out:
            parser.error("需要指定匿名判读文件位置")
        data = dataset(load(args.input), load(args.answers))
        save(args.out, anonymous(data))
        return
    report = score()
    if args.action == "record":
        save(SCORES, report)
    else:
        require(report == load(SCORES), "直接生成指标无法复算")
    for name, item in report["scores"].items():
        print(name, item["passed"], item["n"])


if __name__ == "__main__":
    main()
