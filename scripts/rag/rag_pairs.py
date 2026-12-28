"""把上轮的等义长问和注明技术范围的问法交给真实搜索问答接口。"""

import argparse
from pathlib import Path

from rag_trace import require, save, sha

# 先由 rag_trace 定位项目中的两套原始评测脚本。
# isort: split
from dialog import paced_start, turn
from language_pairs import SHEET, SOURCE, schedule
from local import inventory, now

NAMES = {"domain": "domain", "en_none": "aligned"}


def plan():
    jobs = []
    for task in schedule():
        if task["arm"] not in NAMES:
            continue
        require(not task["note"], "提问中包含人工说明")
        code = NAMES[task["arm"]]
        jobs.append((f"{task['key']}-{code}.1", task["question"]))
    return jobs


def verify(data, runtime, pages):
    require(data.get("documents") == 2_086_416, "站点内容不同")
    rows = data["rows"]
    require(
        data["vectors"] == 0
        and data["model"] == runtime["model"]
        and data["binary"] == runtime["api"]
        and data["original"] == sha(SOURCE)
        and data["translations"] == sha(SHEET)
        and [(r["key"], r["prompt"]) for r in rows] == plan(),
        "缺题、题序、版本或提问不符",
    )
    for row in rows:
        key, code = row["key"].split(".")[0].split("-")
        form = "en_none" if code == "aligned" else "domain"
        require(
            row["ids"] == pages[key]["pages"][form]
            and row["checked"] == row["sources"]
            and "continuation" not in row,
            "等义提问首屏、来源或凭据异常",
        )
    return rows


def capture(path, binary, model, *, observed=None):
    require(not path.exists(), "不能覆盖原始记录")
    data = {
        **inventory(),
        "original": sha(SOURCE),
        "translations": sha(SHEET),
        "model": model,
        "binary": sha(binary),
        "rows": [],
    }
    last = None
    for key, question in plan():
        last = paced_start(last, 0.65)
        at = now()
        try:
            response, _ = turn(question)
        except (OSError, RuntimeError, ValueError) as exc:
            response = {"event": "failure", "code": type(exc).__name__, "text": ""}
        row = {
            "at": at,
            "key": key,
            "prompt": question,
            "mode": response.get("mode", ""),
            "event": response["event"],
            "code": response["code"],
            "text": response["text"],
            "timings": response.get("timings", {}),
            "ids": response.get("ids", []),
            "sources": len(response.get("sources", [])),
            "checked": sum(response.get("checks", [])),
        }
        data["rows"].append(row)
        save(path.parent / "aligned" / f"{key}.json", row)
        if observed is not None:
            observed(row)
        print(key, row["event"], row["code"], flush=True)
    data["end"] = now()
    require(data["binary"] == sha(binary), "应用发生变化")
    save(path, data)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--model", required=True)
    args = parser.parse_args()
    capture(args.output, args.binary, args.model)
