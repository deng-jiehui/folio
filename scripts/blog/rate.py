"""生成隐去版本和计时的题面。判读以题号和内容摘要绑定，展示的引用另行复核。"""

import argparse
import json
import re
from pathlib import Path

from blog_cases import ARMS, FROZEN, cases
from blog_metrics import measure
from runtime import MAX_WORKERS, MODEL, load, require, sha

# isort: split
from local import save
from rag_remote import check_activity


def fingerprint(data):
    return sha(
        json.dumps(data, ensure_ascii=False, sort_keys=True, separators=(",", ":"))
    )


def answer_uid(row):
    return fingerprint([row[k] for k in ("key", "event", "code", "mode", "text")])


def passage_uid(case, ref):
    return fingerprint([case.cluster, ref["sha"]])


def is_answer(row):
    return (
        row["event"] == "done"
        and row["code"] == "ok"
        and row["mode"] == "chat"
        and bool(row["text"].strip())
    )


def auto(row):
    if not is_answer(row):
        return (
            "abstain"
            if row["code"] == "insufficient" and row["event"] == "done"
            else "fail"
        )
    return None


def inputs(raw):
    table = {q.key: q for q in cases()}
    expected = {(arm, k) for arm in ARMS for k in table}
    rows = raw["rows"]
    require(
        len(rows) == len(expected) == 292
        and {(r["arm"], r["key"]) for r in rows} == expected,
        "配对回答不完整或有重复",
    )
    for row in rows:
        q = table[row["key"]]
        require(
            "continuation" not in row
            and row["timings"].get("model_calls", 0) <= 1
            and row["timings"].get("searches", 0) <= 2,
            "请求超额或记录含凭据",
        )
        require(
            not is_answer(row) or row["timings"].get("model_calls") == 1,
            "正常回答缺少 API 调用",
        )
        for ref in row["refs"]:
            require(
                re.fullmatch("[a-f0-9]{64}", ref["sha"])
                and ("quote" not in ref or sha(ref["quote"]) == ref["sha"]),
                "原文摘要不符",
            )
        yield q, row


def anonymous(raw):
    answers = {}
    snippets = {}
    for q, r in inputs(raw):
        if not auto(r):
            answers[answer_uid(r)] = {
                "key": q.key,
                "question": q.question,
                "facts": q.facts,
                "answer": r["text"],
            }
        for ref in r["refs"]:
            snippets[passage_uid(q, ref)] = {
                "cluster": q.cluster,
                "facts": q.facts,
                "quote": ref["quote"],
            }
    return {
        "answers": dict(sorted(answers.items())),
        "snippets": dict(sorted(snippets.items())),
    }


def grades(raw, ratings):
    marked = {a: {} for a in ARMS}
    answers, snippets = set(), set()
    for q, r in inputs(raw):
        label = auto(r)
        if not label:
            uid = answer_uid(r)
            require(uid in ratings["answers"], "尚未判读回答 " + uid)
            decision = ratings["answers"][uid]
            answers.add(uid)
            label = decision["mark"]
            if label.endswith("!") or "0" in label or label == "abstain":
                require(
                    bool(decision.get("note", "").strip()),
                    "缺失不通过或弃答理由 " + uid,
                )
        labels = []
        for ref in r["refs"]:
            uid = passage_uid(q, ref)
            require(uid in ratings["snippets"], "尚未判读引文 " + uid)
            snippets.add(uid)
            labels.append(ratings["snippets"][uid])
        marked[r["arm"]][q.key] = measure(q, r, label, labels)
    require(
        answers == ratings["answers"].keys() and snippets == ratings["snippets"].keys(),
        "存在无对应内容的评分",
    )
    return marked


def check_run(root):
    settings = load(root / "run.json")
    activity = load(root / "activity.json")
    raw = load(root / "answers.json")
    require(
        settings["protocol"] == FROZEN
        and settings["model"] == MODEL
        and settings["limit"] <= MAX_WORKERS
        and activity["limit"] == settings["limit"],
        "实验设置不符",
    )
    keys = []
    for _, r in inputs(raw):
        name = f"{r['arm']}/{r['key']}"
        require(r == load(root / (name + ".json")), "逐题原始记录与采集清单不一致")
        keys.append(name)
    require(raw["activity"] == check_activity(activity, keys), "并发记录不符")
    return raw


def publish(root, ratings, out):
    raw = check_run(root)
    marks = load(ratings)
    grades(raw, marks)
    for _, r in inputs(raw):
        for ref in r["refs"]:
            ref.pop("quote")
    for obj in (raw, marks):
        require(
            not re.search(
                r"(?i)\b(?:sk-[a-z0-9_-]{16,}|bearer [a-z0-9_.-]{16,})",
                json.dumps(obj, ensure_ascii=False),
            ),
            "疑似凭据，停止发布",
        )
    require(not out.exists(), "请使用新目录")
    for f in ("run.json", "activity.json"):
        save(out / f, load(root / f))
    save(out / "answers.json", raw)
    save(out / "ratings.json", marks)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("stage", choices=("blind", "publish"))
    parser.add_argument("root", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--ratings", type=Path)
    args = parser.parse_args()
    if args.stage == "blind":
        save(args.out, anonymous(check_run(args.root)))
    else:
        require(args.ratings is not None, "需要判读文件")
        publish(args.root, args.ratings, args.out)
