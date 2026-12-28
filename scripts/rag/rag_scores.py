"""复核同题、首屏、正文与证据，按意图成组计算前后变化。"""

import argparse
import math
import random
from collections import Counter
from statistics import mean, median

import rag_build
import rag_collect
import rag_pairs
import rag_ratings
import rag_remote
from rag_trace import (
    ARMS,
    BENCH,
    BOOK,
    OUT,
    RUNS,
    load,
    require,
    rows_for,
    save,
    sha,
    validate_all,
)

# rag_trace 使用相对目录定位冻结的两套基准。
# isort: split
import evaluate
import function_review
import holdout
import language_search
import scores
from compare import TRANSFER, transfer_metrics
from pool_compare import paired

ORIGINAL = ("zh", "mix", "en")
EXTRA = ("domain", "aligned")
GROUPS = {"facts": ("mix", "en"), "all90": ORIGINAL, **{k: (k,) for k in ORIGINAL}}


def changes(before, after, forms, intents):
    """按意图配对，每种问法在意图内等权。另计问题级进退。"""
    groups = [[f"{q}-{form}.1" for form in forms] for q in intents]
    keys = [k for group in groups for k in group]
    moved = evaluate.switches(before, after, keys)
    pairs = [
        tuple(mean(run[k] for k in group) for run in (before, after))
        for group in groups
    ]
    return {**paired(pairs), "questions": moved}


def evidence_slice(data):
    result = {
        "n": len(data),
        "direct": sum(x["direct"] for x in data),
        "strict": sum(x["strict"] for x in data),
    }
    for col in ("input", "shown"):
        counts = [sum(x[col] == n for x in data) for n in range(3)]
        result[col] = {
            "any": sum(counts[1:]),
            "both": counts[2],
            "n": counts,
            "passed": [sum(x["strict"] for x in data if x[col] == n) for n in range(3)],
        }
    return result


def matching_pages(old, new):
    require(old.keys() == new.keys(), "首屏题号变化")
    count = 0
    for key, item in old.items():
        first = item["pages"]
        last = new[key]["pages"]
        require(first.keys() == last.keys(), "首屏问法变化")
        count += sum(first[form] == last[form] for form in first)
    return count


def distribution(values):
    ordered = sorted(values)
    if not ordered:
        return {"n": 0}
    return {
        "n": len(ordered),
        "p50": median(ordered),
        "p95": ordered[math.ceil(len(ordered) * 0.95) - 1],
        "max": ordered[-1],
    }


def audit_pilot(attempt, grades):
    """复核每份开发回放，跨轮命中的同一意图和原句只能使用同一判读。"""
    totals = {}
    rows = attempt["passages"]
    for key, doc in rows.items():
        bits = 0
        for uid, label in doc:
            require(
                label in {"00", "01", "10", "11"}
                and grades.setdefault(uid, label) == label,
                f"{key} 同一原文出现不同标注",
            )
            bits |= int(label, 2)
        totals[key] = bits.bit_count()
    require(
        attempt["questions"] == len(totals)
        and attempt["coverage"] == totals
        and attempt["n"] == sum(map(len, rows.values())),
        "回放题数、片段数量或判读不一致",
    )
    return {
        "nonempty": sum(bool(v) for v in rows.values()),
        "n": len(totals),
        "any": sum(v > 0 for v in totals.values()),
        "both": sum(v == 2 for v in totals.values()),
    }


def development():
    logs = load(RUNS / "pilots.json")
    followup = load(RUNS / "repeat-summary.json")
    for arm, row in logs["lists"].items():
        stage = "phase1" if arm == "after" else arm
        folder = RUNS / f"list-{stage}"
        require(
            row["known_sha"] == sha(folder / "known.json")
            and followup[arm]["sha"] == sha(folder / "repeat.json")
            and sum(row["status"].values()) == row["recorded"],
            "指定帖检索记录与日志不匹配",
        )
    grades = {uid: x["facts"] for uid, x in load(BOOK / "segments.json").items()}
    return {row["id"]: audit_pilot(row, grades) for row in logs["selection"]}


def check_pages(path, folder, runtime):
    """没有重新标注的页面必须与原始判读池完全相同，不能只比正例命中数。"""
    require(
        (folder / "version.txt").read_text(encoding="utf-8-sig").strip()
        == runtime["api"],
        "列表与问答应用版本不同",
    )
    first = scores.dataset("pool", proof=path)
    reference = load(OUT / "pool-hybrid.json")
    require(
        first["topics"] == reference["topics"] and first["cases"] == reference["cases"],
        "主问题列表与原判读池有变，须复核新排序",
    )
    extra = scores.dataset("paired", proof=folder)
    frozen = load(language_search.PAGES)
    require(
        extra["inputs"] == frozen["inputs"] and extra["cases"] == frozen["cases"],
        "等义检索与原判读池有变，须复核新排序",
    )
    known = scores.anchors("known", proof=folder)
    transfer = scores.dataset("transfer", proof=folder)
    rows = transfer["rows"]
    require(
        transfer["sha"] == sha(TRANSFER)
        and [r["id"] for r in rows] == [q["id"] for q in load(TRANSFER)]
        and transfer_metrics(rows) == transfer["results"],
        "迁移检索题目或名次有误",
    )
    repeat = scores.anchors("repeat", proof=folder)
    keepalive = scores.anchors("keepalive", proof=folder)
    keepalive["connections"] = load(folder / "keepalive.json")["connections"]
    return {
        "known": known,
        "repeat": repeat,
        "keepalive": keepalive,
        "transfer": transfer["results"],
    }, extra["cases"]


def order_agreement():
    a, b = [RUNS / f"list-{name}" for name in ARMS]
    known, other, repeat, fresh = [
        [load(p / f"{file}.json")["rows"] for p in (a, b)]
        for file in ("known", "transfer", "repeat", "keepalive")
    ]
    return {
        "pool": matching_pages(
            *(load(RUNS / name / "pool.json")["cases"] for name in ARMS)
        ),
        "paired": matching_pages(*(load(p / "paired.json")["cases"] for p in (a, b))),
        "transfer": sum(x == y for x, y in zip(*other, strict=True)),
        "keepalive": {
            form: sum(
                "order" in x[form] and x[form] == y[form]
                for x, y in zip(*fresh, strict=True)
            )
            for form in scores.FORMS
        },
        "repeat": {
            form: sum(
                "order" in x[form] and x[form] == y[form]
                for x, y in zip(*repeat, strict=True)
            )
            for form in scores.FORMS
        },
        "known": {
            form: sum(
                "order" in x[form] and x[form] == y[form]
                for x, y in zip(*known, strict=True)
            )
            for form in scores.FORMS
        },
    }


def evidence(arm, path, judgments, grades, result):
    rows = rows_for(path)
    packets = rag_ratings.all_inputs(arm, path)
    if arm == "after":
        validate_all(rows, packets)
    items = {}
    for key, row in rows.items():
        mode = "chinese" if key.endswith("-zh.1") else "facts"
        label = judgments[mode][key]
        inputs = packets.get(key, [])
        meta = row["timings"]
        supplied = bool(meta.get("model_calls"))
        require(
            not row["sources"] or inputs,
            f"{arm} {key} 存在不能归属的引文",
        )
        supporting = sum(
            ok and grade == 2
            for ok, grade in zip(row["checks"], label["cites"], strict=True)
        )
        items[key] = {
            "input": rag_ratings.coverage(key, inputs, grades) if supplied else 0,
            "shown": rag_ratings.coverage(key, row["sources"], grades),
            "strict": result["cases"][key],
            "direct": bool(supporting),
            "supporting": supporting,
            "segments": len(inputs) if supplied else 0,
            "published": len(row["sources"]),
        }
    return {
        "cases": items,
        "by_form": {
            name: evidence_slice(
                [
                    x
                    for k, x in items.items()
                    if k.endswith(tuple(f"-{f}.1" for f in forms))
                ]
            )
            for name, forms in GROUPS.items()
        },
        "sources": scores.references(
            list(rows.values()), {**judgments["chinese"], **judgments["facts"]}
        ),
        "received": sum(bool(x["segments"]) for x in items.values()),
        "segments": sum(x["segments"] for x in items.values()),
    }


def cost(rows):
    meta = [r["timings"] for r in rows]
    return {
        "all": evaluate.timing(rows),
        "metrics": {
            field: distribution([x[field] for x in meta if field in x])
            for field in (
                "retrieval_ms",
                "rerank_ms",
                "verification_ms",
                "model_ms",
                "body_ms",
                "prompt_tokens",
                "completion_tokens",
            )
        },
        "body_fallback": sum(bool(x.get("body_fallback")) for x in meta),
        "body_added": sum(x.get("body_added", 0) for x in meta),
        "calls": sum(x.get("model_calls", 0) for x in meta),
        "searches": sum(x.get("searches", 0) for x in meta),
        "windows": dict(Counter(str(x.get("archive_windows", 0)) for x in meta)),
        "choices": dict(Counter(str(x.get("archive_choice", 0)) for x in meta)),
    }


def additions(path, marks, runtime, pages):
    more = load(path / "aligned.json")
    pairs = rag_pairs.verify(more, runtime, pages)
    batch = scores.dataset("holdout", proof=path)
    holdout.same_profile(more, batch)
    require(
        batch["questions"] == holdout.FROZEN
        and [(r["key"], r["prompt"]) for r in batch["rows"]]
        == [(r["key"], r["prompt"]) for r in holdout.prompts()]
        and all(r["checked"] == r["sources"] for r in batch["rows"]),
        "补充题或原文核验不符",
    )
    result = {}
    for name in (*EXTRA, "holdout"):
        rows = (
            batch["rows"]
            if name == "holdout"
            else [r for r in pairs if r["key"].endswith(f"-{name}.1")]
        )
        label = marks["holdout" if name == "holdout" else "aligned"]
        result[name] = {
            **holdout.summary(rows, label),
            "latency": evaluate.timing(rows),
            "valid_sources": sum(r["checked"] for r in rows),
            "events": dict(Counter(r["code"] for r in rows)),
        }
    return result


def activity(path):
    labels = [
        mode + "/" + x["key"]
        for mode in (*rag_collect.GROUPS, "aligned", "holdout")
        for x in rag_ratings.entries(path, mode)
    ]
    return rag_remote.check_activity(load(path / "activity.json"), labels)


def check_extra_run(path, book, extra, runtime, pages):
    folder = rag_ratings.grading_folder(path, "aligned")
    info = load(folder / "runtime.json")
    rag_remote.check_config(info, path.name, load(RUNS / "build.json"))
    require(info["origin_sha"] == runtime["origin_sha"], "追加题的推理服务不同")
    repeated = additions(folder, extra, info, pages)
    if folder == path:
        return {"extra": repeated}
    # 将原始追加题全数计分，保留额度拒绝和超时，再独立报告完整重跑的两组。
    labels = load(book / "first-extra.json")
    first = {}
    attempts = []
    names = []
    for group in ("aligned", "holdout"):
        rows = rag_ratings.entries(path, group)
        first[group] = {holdout.uid(r): labels[holdout.uid(r)] for r in rows}
        attempts.extend(rows)
        names.extend(group + "/" + r["key"] for r in rag_ratings.entries(folder, group))
    require(
        len(names) == len(attempts) == len(labels) == 78
        and info.get("range") == "extensions"
        and info.get("daily") == 6000000
        and info["start"] > load(path / "holdout.json")["end"],
        "两批追加题的时序或题数不符",
    )
    original = additions(path, first, runtime, pages)
    return {
        "extra": repeated,
        "extra_source": folder.name,
        "extra_activity": rag_remote.check_activity(
            load(folder / "activity.json"), names
        ),
        "extra_first": original,
        "extra_status": dict(
            Counter(r["timings"].get("fallback", r["code"]) for r in attempts)
        ),
    }


def score_arm(arm, pool, labels):
    path = RUNS / arm
    folder = RUNS / f"list-{arm}"
    book = BOOK / arm
    runtime = load(path / "runtime.json")
    build = load(RUNS / "build.json")
    rag_remote.check_config(runtime, arm, build)
    require(
        build["original_match"]
        and build["executables"]["control"]
        == load(RUNS / "control/runtime.json")["api"],
        "旧程序与上轮不符",
    )
    ranking, pages = check_pages(path, folder, runtime)
    main, extra, reused = labels
    require(
        load(book / "judgments.json") == main and load(book / "extra.json") == extra,
        "原始判读不同",
    )
    result = evaluate.results(arm, pool, proof_root=RUNS, book_root=BOOK)
    require(result["retrieval"] == "after", "列表检索方案不一致")
    function_review.inspect_batch(arm, execute=False, proof_root=RUNS, book_root=BOOK)
    answers = list(rows_for(path).values())
    all_rows = [
        row
        for group in (*rag_collect.GROUPS, "aligned", "holdout")
        for row in rag_ratings.entries(path, group)
    ]
    require(
        len(all_rows) == 263
        and all(
            r["timings"].get("searches", 0) <= 2
            and r["timings"].get("model_calls", 0) <= 1
            and "continuation" not in r
            for r in all_rows
        ),
        "位置数量、搜索次数、模型次数或凭据错误",
    )
    return {
        "runtime": runtime,
        "list": ranking,
        "reuse": reused,
        "activity": activity(path),
        "events": dict(Counter(r["event"] + "/" + r["code"] for r in all_rows)),
        "core": result,
        "supplement": load(path / "function-tests.json"),
        **check_extra_run(path, book, extra, runtime, pages),
        "cost": cost(answers),
        "evidence": evidence(arm, path, main, load(BOOK / "segments.json"), result),
    }


def per_question(x, name):
    return x["core"]["cases"] if name in ORIGINAL else x["extra"][name]["cases"]


def ratio_change(groups):
    """比率的分母也随意图一同重抽。只在两组均有引文时计算支持率差。"""

    def rate_delta(sample):
        x, n, y, m = map(sum, zip(*sample, strict=True))
        if not n or not m:
            return None
        return y / m - x / n

    rng = random.Random(20261227)
    values = sorted(
        val
        for _ in range(10000)
        if (val := rate_delta(rng.choices(groups, k=len(groups)))) is not None
    )
    require(bool(values), "分母同时非零的重抽样为空")
    return {
        "n": len(groups),
        "samples": len(values),
        "delta": rate_delta(groups),
        "interval": [values[math.ceil(q * len(values)) - 1] for q in (0.025, 0.975)],
    }


def comparison(first, last, intents):
    output = evaluate.compare_arms(first["core"], last["core"])
    output["all90"] = changes(
        first["core"]["cases"], last["core"]["cases"], ORIGINAL, intents
    )
    for form in EXTRA:
        output[form] = changes(
            per_question(first, form), per_question(last, form), (form,), intents
        )
    a, b = [run["extra"]["holdout"]["cases"] for run in (first, last)]
    output["holdout"] = {
        **paired([(a[k], b[k]) for k in a]),
        "questions": evaluate.switches(a, b, list(a)),
    }
    for field in ("input", "shown"):
        for count in (1, 2):
            cases = [
                {k: int(x[field] >= count) for k, x in run["evidence"]["cases"].items()}
                for run in (first, last)
            ]
            output[field + str(count)] = changes(*cases, ORIGINAL, intents)
    cases_a, cases_b = [r["evidence"]["cases"] for r in (first, last)]
    for field in ("direct", "correct_and_direct"):
        compared = [
            {
                k: int(v["direct"] and (field == "direct" or v["strict"]))
                for k, v in group.items()
            }
            for group in (cases_a, cases_b)
        ]
        output[field] = changes(*compared, ORIGINAL, intents)
    output["source_ratio"] = ratio_change(
        [
            tuple(
                sum(group[f"{k}-{f}.1"][field] for f in ORIGINAL)
                for group in (cases_a, cases_b)
                for field in ("supporting", "published")
            )
            for k in intents
        ]
    )
    output["when_input_changes"] = {}
    for direction in (-1, 0, 1):
        keys = [
            k
            for k, x in first["evidence"]["cases"].items()
            if sign(last["evidence"]["cases"][k]["input"] - x["input"]) == direction
        ]
        output["when_input_changes"][str(direction)] = {
            "n": len(keys),
            **evaluate.switches(first["core"]["cases"], last["core"]["cases"], keys),
        }
    return output


def sign(x):
    return int(x > 0) - int(x < 0)


def language(run, intents):
    pairs = {}
    for a, b in [("zh", "domain"), ("mix", "aligned"), ("mix", "en")]:
        values = [
            (per_question(run, a)[f"{key}-{a}.1"], per_question(run, b)[f"{key}-{b}.1"])
            for key in intents
        ]
        pairs[f"{a}->{b}"] = {
            **paired(values),
            "both": sum(x * y for x, y in values),
            "neither": sum(not x and not y for x, y in values),
        }
    return pairs


def intermediate():
    """保留分组初版，复核当时用于发现引文问题的 90 个核心位置。"""
    from prior import api_files, recover

    stage = load(RUNS.parent / "rag-stage-version.json")
    build = load(RUNS / "phase1-build.json")
    files = stage["files"]
    require(
        sha("".join(f"{value}  {k}\n" for k, value in files.items())) == stage["sha256"]
        and build["releases"]["after"] == stage["sha256"]
        and build["releases"]["control"] == rag_build.releases()["control"],
        "分组初版清单不符",
    )
    recover(
        files,
        api_files(),
        load(BOOK / "phase1/reverse.json"),
    )
    path = RUNS / "phase1"
    meta = load(path / "runtime.json")
    other = load(RUNS / "control/runtime.json")
    require(
        meta["api"] == build["executables"]["after"]
        and all(
            meta[f] == other[f]
            for f in ["origin_sha", "model", "mode", "index", "timeout", "workers"]
        ),
        "分组初版生成参数不同",
    )
    ranking, pages = check_pages(path, RUNS / "list-phase1", meta)
    rag_pairs.verify(load(path / "aligned.json"), meta, pages)
    sets = {g: rag_ratings.entries(path, g) for g in rag_collect.GROUPS}
    verify = evaluate.verify_sources(path, sets)
    marks = load(BOOK / "phase1/core.json")
    result = {"cases": {}}
    reference = load(OUT / "pool-hybrid.json")["cases"]
    for mode in ("facts", "chinese"):
        for row in sets[mode]:
            key = row["key"]
            form = key[:-2].split("-")[1]
            require(
                row["ids"] == reference[key.split("-")[0]]["pages"][form],
                "分组初版首屏变化",
            )
        result["cases"].update(evaluate.choices(sets[mode], marks[mode]))
        result[mode] = sum(evaluate.choices(sets[mode], marks[mode]).values())
    result["list"] = ranking
    result["validations"] = verify
    result["activity"] = activity(path)
    require(result["activity"]["n"] == 263, "分组初版位置不全")
    result["cost"] = cost(list(rows_for(path).values()))
    result["evidence"] = evidence(
        "after", path, marks, load(BOOK / "segments.json"), result
    )
    return result


def verify_side_checks():
    """核实额外实测与原始代码绑定。核分过程不运行用户或模型代码。"""
    import proofs
    import sandbox

    timeout = load(RUNS / "checks/timeout.json")
    require(
        timeout["image"] == proofs.IMAGE and timeout["delay_seconds"] == 2,
        "超时诊断条件不同",
    )
    for arm in ARMS:
        record = timeout["records"][arm]
        source = proofs.reviewed(
            rag_ratings.entries(RUNS / arm, "example")[2],
            review=BOOK / arm / "reviewed.json",
        )
        send = [line for line in source.splitlines() if " <- " in line]
        require(len(send) == 1, "示例应只向结果通道发送一次")
        insertion = "\t\ttime.Sleep(2 * time.Second)\n" + send[0]
        delayed = source.replace(send[0], insertion)
        require(
            record["original"] == sha(source)
            and record["sha"] == sha(delayed)
            and record["stdout"] == "等待超时",
            "示例超时分支来源不同",
        )
        manual = load(RUNS / "checks" / f"{arm}-c1.json")
        first = rag_ratings.entries(RUNS / arm, "code")[0]
        require(
            manual["key"] == first["key"] == "C1.1"
            and manual["code"] == sha(sandbox.extract(first["text"]))
            and manual["image"] == sandbox.IMAGE
            and manual["cases"] == sha(BENCH / "code.json")
            and manual["tests"] == [True] * 5,
            "独立函数旁证与源码或用例不符",
        )
    require(
        load(RUNS / "phase1/packets.json") == load(RUNS / "after/packets.json"),
        "生成后筛选实验不得改变模型输入材料",
    )


def report():
    verify_side_checks()
    import pool_compare

    pool = pool_compare.evaluate()
    intents = [x["key"] for x in load(BENCH / "topics.json")]
    labels = rag_ratings.compile_all(RUNS, BOOK)
    arms = {name: score_arm(name, pool, labels[name]) for name in ARMS}
    a, b = arms.values()
    require(
        a["runtime"]["origin_sha"] == b["runtime"]["origin_sha"],
        "两版未使用同一推理服务",
    )
    original = language_search.compare(language_search.PAGES, language_search.MARKS)
    require(original == load(language_search.SCORES), "检索判读变化")
    return {
        "runs": arms,
        "changes": comparison(a, b, intents),
        "language": {name: language(run, intents) for name, run in arms.items()},
        "order_agreement": order_agreement(),
        "development": development(),
        "intermediate": intermediate(),
        "retrieval": pool["macro"]["after"],
        "paired_retrieval": original["totals"],
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["record", "verify"])
    args = parser.parse_args()
    data = report()
    path = RUNS / "scores.json"
    if args.action == "record":
        save(path, data)
    else:
        require(load(path) == data, "计算结果有变化")
    for arm, item in data["runs"].items():
        print(
            arm,
            "主测通过",
            item["core"]["facts"]["strict"],
            "简问通过",
            item["core"]["zh"]["strict"],
        )
    print("同题、列表、输入摘要与程序结果通过复核")


if __name__ == "__main__":
    main()
