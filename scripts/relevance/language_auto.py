"""在同一指令下比较不给资料、使用应用实选摘录、手选原文三种情况。"""

from collections import Counter

import language_pairs as study
from evidence_trace import explain
from holdout import uid
from language_pairs import OUT, RATINGS, fingerprint, load, sha, with_details
from language_repeat import additional
from pool_compare import paired
from scores import require

EXTRA = RATINGS.with_name("language-auto.json")
PAGES = OUT.parent / "rag/control/chinese.json"
INPUTS = {PAGES: "39757f97e1c079abf983e551e7c67357f102c7e021ccbf0e1ca21f429c3baa9a"}


def stage(rank, part, items, best):
    for candidate in items:
        if (candidate["rank"], candidate["anchor"], candidate["digest"]) != (
            rank,
            part["anchor"],
            part["sha"],
        ):
            continue
        status, passed = explain("", [candidate])
        if passed is None:
            return status
        return "picked" if best == candidate else "outranked"
    return "missing"


def selected(page, reference):
    sources = page["sources"]
    require(
        page["key"] == reference["key"]
        and page["ids"] == reference["ids"]
        and sources == reference["sources"]
        and len(sources) <= 1
        and page["checks"] == [True] * len(sources),
        "应用端选段、锚点或题面有变化",
    )
    if not sources:
        return ""
    require(sources[0]["post_id"] in page["ids"][:10], "来源不在首屏")
    return sources[0]["quote"]


def plan():
    require(all(sha(p) == h for p, h in INPUTS.items()), "应用数据有变化")
    pages = {r["key"]: r for r in load(PAGES)["rows"]}
    archive = study.real_excerpts()
    jobs, stages = [], {}
    for original in study.schedule():
        if original["arm"] != "short":
            continue
        key = original["key"]
        page = pages[key + "-zh.1"]
        require(page["prompt"] == original["question"], "原题不符")
        note = selected(page, page)
        jobs.append(original | {"arm": "auto", "note": note})
        if key in archive:
            post = archive[key]
            require(page["ids"][post["rank"] - 1] == post["post"], "手选原帖排名不符")
            # 真实 API 只提供展示结果，不能从中推断其他段落被丢弃的具体阶段。
            stages[key] = [
                "picked"
                if any(
                    s["post_id"] == post["post"]
                    and s["anchor"] == part["anchor"]
                    and sha(s["quote"]) == part["sha"]
                    for s in page["sources"]
                )
                else "other"
                for part in post["pieces"]
            ]
    require(
        len(jobs) == len(pages) == 30 and stages.keys() == archive.keys(),
        "问题数量不一致",
    )
    return jobs, stages


def schedule():
    known = {fingerprint(job) for job in study.experiment()}
    return [job for job in plan()[0] if fingerprint(job) not in known]


def score(first, second, existing, extra):
    require(
        first["profile"] == second["profile"]
        and first["profile"]["model"] == study.MODEL
        and first["profile"].get("server"),
        "模型或 API 服务不符",
    )
    previous, rows = first["rows"], second["rows"]
    study.validate(previous)
    study.validate(rows, design=schedule())
    require(
        first["end"] <= rows[0]["at"] and rows[-1]["at"] <= second["end"],
        "时间顺序不符",
    )
    require(
        existing.keys() == {uid(r) for r in previous}
        and extra.keys() == {uid(r) for r in rows} - existing.keys(),
        "判读与答复不符",
    )
    by_id = {row["request"]: row for row in previous + rows}
    jobs, stages = plan()
    exact = [by_id[fingerprint(job)] for job in jobs]
    require(
        all(r["key"] == j["key"] for r, j in zip(exact, jobs, strict=True)), "请求错位"
    )
    batches = study.groups(previous)
    marks = existing | extra
    totals = {
        "short": with_details(batches["short"], marks),
        "auto": with_details(exact, marks),
        "archive": with_details(batches["archive"], marks),
    }
    for arm in ("short", "auto"):
        group = exact if arm == "auto" else batches["short"]
        totals[arm + "_subset"] = with_details(
            [row for row in group if row["key"] in stages], marks
        )
    changes = {}
    for a, b in [
        ("short", "auto"),
        ("short_subset", "auto_subset"),
        ("auto_subset", "archive"),
    ]:
        left, right = totals[a]["cases"], totals[b]["cases"]
        require(left.keys() == right.keys(), "配对意图不同")
        changes[f"{a}->{b}"] = paired([(left[k], right[k]) for k in left])
    return {
        "sources": {r["key"]: r["arm"] for r in exact},
        "requests": len(rows),
        "errors": sum(r["code"] != "ok" for r in rows),
        "stages": stages,
        "counts": dict(Counter(v for values in stages.values() for v in values)),
        "answers": totals,
        "changes": changes,
    }


if __name__ == "__main__":
    result = additional(__doc__, "auto", EXTRA, schedule, score)
    if result:
        print("手选片段去向", result["counts"])
        for name, item in result["answers"].items():
            print(name, item["passed"], "/", item["n"])
