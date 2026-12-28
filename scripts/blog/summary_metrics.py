"""同题对照，按冻结题集和标签计算速度、召回、内容及来源覆盖。"""

from collections import Counter, defaultdict

from blog_cases import ARMS, BENCH, cases, pairs, search_cases
from blog_metrics import distribution, quality, resample, retrieval
from runtime import load, require, sha

# isort: split
from known import order_digest, rank
from rag_remote import check_activity
from rank_experiment import LEVELS, TRIALS, difference
from rate import grades

TEXT_PARTS = ("title", "partial", "keywords")


def subsets(questions):
    return {
        name: chosen
        for name, chosen in {
            "technical": [q for q in questions if q.family in ("topic", "blog")],
            "topics": [q for q in questions if q.family == "topic"],
            "zh": [q for q in questions if q.family == "topic" and q.lang == "zh"],
            "mix": [q for q in questions if q.lang == "mix"],
            "en": [q for q in questions if q.lang == "en"],
            "blogs": [q for q in questions if q.family == "blog"],
            "cn": [q for q in questions if q.family == "blog" and q.lang == "cn"],
            "dev": [q for q in questions if q.family == "blog" and q.lang == "dev"],
            "specific": [q for q in questions if q.specific],
            "unknown": [q for q in questions if q.family == "unknown"],
            "given": [q for q in questions if q.family == "given"],
            "transfer": [q for q in questions if q.family == "transfer"],
        }.items()
        if chosen
    }


def paired_delta(subset, values, quantile=None):
    layers = defaultdict(list)
    for q in subset:
        left, right = (values[a].get(q.key) for a in ARMS)
        if left is not None and right is not None:
            layers[q.family].append((q.cluster, float(left), float(right)))
    if not layers:
        return None
    return resample(list(layers.values()), quantile=quantile)


def known_metrics(d):
    picks = load(BENCH / "manifest.json")["picks"]
    table = {}
    for arm in ARMS:
        require([i["id"] for i in d[arm]] == [r["id"] for r in picks], "旧帖样本错位")
        table[arm] = {}
        for name in TEXT_PARTS:
            rows = [r[name] for r in d[arm]]
            table[arm][name] = {
                **retrieval([r["rank"] for r in rows]),
                "errors": sum("error" in r for r in rows),
            }
    table["same_order"] = sum(
        x[k]["order"] == y[k]["order"]
        for x, y in zip(d["before"], d["after"], strict=True)
        for k in TEXT_PARTS
    )
    return table


def search_metrics(raw, intervals=True):
    questions = search_cases()
    groups = subsets(questions)
    tables = {}
    for arm in ARMS:
        expected = [(n, c) for n, (a, c) in enumerate(pairs(questions)) if a == arm]
        entries = {}
        for r, (i, q) in zip(raw[arm], expected, strict=True):
            page, first, again = r["items"], r["first"], r["repeat"]
            require(
                r["key"] == q.key
                and r["sequence"] == i
                and len(page) == len(set(page)) <= 20
                and first["rank"] == rank(q.post, page)
                and first["order"] == order_digest(page)
                and first["hits"] == len(page)
                and r["equal"] == (first["order"] == again["order"]),
                "搜索顺序、目标名次或顺序摘要不符",
            )
            if r["equal"]:
                require(first["rank"] == again["rank"], "重复名次不符")
            entries[q.key] = r
        tables[arm] = entries
    out = {}
    for name, subset in groups.items():
        report = {}
        for arm in ARMS:
            rows = [tables[arm][q.key] for q in subset]
            report[arm] = {
                **retrieval([r["first"]["rank"] for r in rows]),
                "changes": sum(not r["equal"] for r in rows),
                "errors": sum(
                    "error" in r[stage] for r in rows for stage in ("first", "repeat")
                ),
                "first": distribution([r["first"]["ms"] for r in rows]),
                "repeat": distribution([r["repeat"]["ms"] for r in rows]),
                "title_ranked": sum(r["first"]["ranked"] for r in rows),
            }
        report["same_order"] = sum(
            tables["before"][q.key]["items"] == tables["after"][q.key]["items"]
            for q in subset
        )
        if intervals and name in ("technical", "topics", "blogs", "transfer"):
            for label, field, p in [
                ("d_hit5", lambda r: 0 < r["first"]["rank"] <= 5, None),
                (
                    "d_mrr20",
                    lambda r: 1 / r["first"]["rank"] if r["first"]["rank"] else 0,
                    None,
                ),
                ("d_first95", lambda r: r["first"]["ms"], 0.95),
                ("d_repeat95", lambda r: r["repeat"]["ms"], 0.95),
            ]:
                values = {
                    a: {k: field(r) for k, r in data.items()}
                    for a, data in tables.items()
                }
                report[label] = paired_delta(subset, values, p)
        out[name] = report
    out["pagination"] = {}
    for arm, entries in tables.items():
        pages = [v for v in entries.values() if "continuation" in v]
        out["pagination"][arm] = {
            "pages": len(pages),
            "errors": sum("error" in r["continuation"] for r in pages),
            "duplicates": sum(r["duplicates"] for r in pages),
        }
    return out


def pressure(folder):
    warm = load(folder / "warm.json")
    result = {}
    seen = set()
    for kind in ("hot", "unique"):
        result[kind] = {}
        for level in LEVELS:
            group = {}
            ordered = []
            for arm in ARMS:
                block = load(folder / f"{kind}-{level}-{arm}.json")
                rows = block["rows"]
                require(
                    block["concurrency"] == level
                    and len(rows) == TRIALS
                    and block["seconds"] > 0,
                    "负载规模不符",
                )
                ids = [r["key"] for r in rows]
                ordered.append(ids)
                hits = sum("error" not in r for r in rows)
                lang = [r for r in rows if r["cn"]]
                counters = difference(block["start_counters"], block["end_counters"])
                require(counters == block["es"], "ES 分片计数增量不符")
                check = block.get("transport")
                require(0 < block["peak"] <= level, "实际搜索并发越界")
                if check:
                    require(
                        0 <= check["active"] <= block["peak"]
                        and type(check["ok"]) is bool
                        and 0 <= check["begin_ms"] <= check["end_ms"],
                        "TLS 记录或重叠情况错误",
                    )
                group[arm] = {
                    "peak": block["peak"],
                    "tls": check,
                    "es": counters,
                    "n": len(rows),
                    "seconds": block["seconds"],
                    "errors": len(rows) - hits,
                    "rps": round(hits / block["seconds"], 3),
                    "ms": distribution([r["ms"] for r in rows]),
                    "hit5": sum(0 < r["rank"] <= 5 for r in rows),
                    "chinese": len(lang),
                    "ranked": sum(r["ranked"] for r in lang),
                    "fast_hit5": sum(
                        0 < r["rank"] <= 5 and r["ms"] <= 500 for r in rows
                    ),
                }
                if kind == "hot":
                    orders = {r["key"]: r["order"] for r in warm[arm]}
                    group[arm]["changed"] = sum(
                        orders[r["key"]] != r["order"] for r in rows
                    )
            require(ordered[0] == ordered[1], "负载题序不一致")
            if kind == "unique":
                require(len(set(ordered[0]) - seen) == TRIALS, "长尾查询重复")
                seen.update(ordered[0])
            result[kind][str(level)] = group
    return result


def group_answer(subset, rows, marks, wall):
    selected = [rows[q.key] for q in subset]
    rated = [marks[q.key] for q in subset]
    served = [
        r
        for r in selected
        if r["mode"] == "chat"
        and r["event"] == "done"
        and r["code"] == "ok"
        and r["text"].strip()
    ]
    valid = sum(r["pass"] for r in rated)
    fast = sum(r["fast"] for r in rated)
    return {
        "n": len(selected),
        "answered": len(served),
        "strict": valid,
        **{
            name: sum(r[name] for r in rated)
            for name in (
                "facts",
                "shown",
                "linked",
                "supported",
                "grounded",
                "source_facts",
                "target_source",
            )
        },
        "any_ref": sum(r["shown"] > 0 for r in rated),
        "any_supported": sum(r["grounded"] > 0 for r in rated),
        "both_supported": sum(r["grounded"] == 2 for r in rated),
        "fast": fast,
        "good_per_min": round(fast * 60 / wall, 4),
        "status": dict(Counter(r["outcome"] for r in rated)),
        "f_ms": distribution([r["prose_ms"] for r in served]),
        "end_ms": distribution([r["total_ms"] for r in served]),
        "source_ms": distribution([r["source_ms"] for r in selected]),
        "client_list_ms": distribution([r.get("list_ms") for r in selected]),
        "list_errors": sum("list_error" in r for r in selected),
        **{
            k: distribution([r["timings"].get(k) for r in selected])
            for k in (
                "retrieval_ms",
                "body_ms",
                "rerank_ms",
                "model_ms",
                "verification_ms",
            )
        },
        **{
            k: sum(r["timings"].get(k, 0) for r in selected)
            for k in (
                "model_calls",
                "prompt_tokens",
                "completion_tokens",
                "shared_candidates",
                "title_ranked",
                "body_fallback",
                "archive_windows",
            )
        },
        "usage_reported": sum(
            r["timings"].get("completion_tokens", 0) > 0 for r in selected
        ),
        "fallbacks": dict(
            Counter(
                r["timings"]["fallback"] for r in selected if "fallback" in r["timings"]
            )
        ),
        "non_ok": [r["key"] for r in selected if r["code"] != "ok"],
        "missed": [q.key for q in subset if not marks[q.key]["pass"]],
    }


def answers(root, intervals=True):
    questions = cases()
    raw = load(root / "answers.json")
    timing = load(root / "activity.json")
    activity = check_activity(timing, [f"{a}/{q.key}" for a, q in pairs(questions)])
    require(
        activity == raw["activity"] and raw["elapsed_s"] > 0, "问答采集并发记录不符"
    )
    require(
        [(r["arm"], r["key"]) for r in raw["rows"]]
        == [(a, q.key) for a, q in pairs(questions)],
        "问答顺序不符",
    )
    rows = {a: {r["key"]: r for r in raw["rows"] if r["arm"] == a} for a in ARMS}
    marks = grades(raw, load(root / "ratings.json"))
    out = {"seconds": raw["elapsed_s"], "load": activity}
    groups = {**subsets(questions), "all": questions}
    score_inputs = {
        "d_acc": {a: {k: d["pass"] for k, d in r.items()} for a, r in marks.items()},
        "d_fast": {a: {k: d["fast"] for k, d in r.items()} for a, r in marks.items()},
        "d_both": {
            a: {k: d["grounded"] == 2 for k, d in r.items()} for a, r in marks.items()
        },
        "d_first95": {
            a: {
                k: d["prose_ms"] if d["code"] == "ok" and d["mode"] == "chat" else None
                for k, d in r.items()
            }
            for a, r in rows.items()
        },
        "d_total95": {
            a: {
                k: d["total_ms"] if d["code"] == "ok" and d["mode"] == "chat" else None
                for k, d in r.items()
            }
            for a, r in rows.items()
        },
    }
    for name, subset in groups.items():
        out[name] = {
            a: group_answer(subset, rows[a], marks[a], raw["elapsed_s"]) for a in ARMS
        }
        if intervals and name in ("technical", "topics", "blogs"):
            for metric, values in score_inputs.items():
                out[name][metric] = paired_delta(
                    subset, values, 0.95 if metric.endswith("95") else None
                )
    for a in ARMS:
        out["all"][a]["quality"] = {
            str(k): quality(list(marks[a].values()), k) for k in (1, 2, 4, 9)
        }
    return out


def fingerprints(path):
    return {
        f.relative_to(path).as_posix(): sha(f)
        for f in sorted(path.rglob("*.json"))
        if f.name != "metrics.json"
    }


def check_data(root):
    baseline = load(root / "base-load.json")["verified"]
    blogs = load(root / "blogs.json")
    full = load(root / "load.json")["verified"]
    verify = load(root / "audit.json")
    require(
        full == verify["verified"]
        and verify["compared_bodies"] == full["mysql_posts"] == full["indexed_posts"]
        and verify["compared_bytes"] == full["stored_bytes"]
        and verify["pack_sha256_checked"] == full["packs"]
        and full["mysql_posts"]
        == full["search_posts"]
        == full["origins"]
        == baseline["mysql_posts"] + blogs["posts"]
        and full["text_bytes"] == baseline["text_bytes"] + blogs["text_bytes"]
        and blogs["without_placeholders"] >= 1024**3
        and full["answers"] == baseline["answers"]
        and sum(blogs["by_site"].values())
        == blogs["posts"]
        == sum(blogs["by_month"].values())
        and sum(blogs["bytes_by_site"].values()) == blogs["text_bytes"],
        "入库数、字节或归档回读不符",
    )
    proof = load(root / "post-check.json")
    require(
        len(proof) == 36
        and all(1 <= r["row"] <= blogs["posts"] for r in proof.values()),
        "新题题源缺失",
    )
    return full
