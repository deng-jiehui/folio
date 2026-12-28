"""在离线环境中交叉核验题集、逐题结果、基线和性能对照。"""

import argparse
from collections import Counter
from pathlib import Path

import blend
import chart
import performance
import proofs
import replay
import scores
import soak
from local import BENCH, PROOF, load, sha
from scores import require

API_PROOF = PROOF.parent / "rag"
API_BOOK = BENCH.parent / "rag"


def read(name):
    if name in ("credits", "execution"):
        return load(API_PROOF / "control" / (name + ".json"))
    if name == "execution-after":
        return load(API_PROOF / "after" / "execution.json")
    return load(PROOF / (name + ".json"))


def locations(info, cases_by_id):
    expected = [
        (key, rank, ident)
        for key, case in cases_by_id.items()
        for rank, ident in enumerate(case["pages"]["zh"][:5], 1)
    ]
    actual = [(r["topic"], r["rank"], r["id"]) for r in info["rows"]]
    require(expected == actual and len(expected) == 150, "高亮来源位置有误")
    require(len({row[2] for row in actual}) == info["unique"], "去重数量变化")
    require(
        Counter(r["origin"] for r in info["rows"]) == info["counts"], "高亮统计不符"
    )


def credits(record, proof=API_PROOF / "control"):
    expected = {}
    for group in replay.NAMES:
        for row in scores.dataset(group, proof=proof)["rows"]:
            for k, source in enumerate(row["sources"], 1):
                expected[f"{group}/{row['key']}/{k}"] = sha(source["quote"])
    require(
        {k: s["quote_sha"] for k, s in record["citations"].items()} == expected,
        "引文署名表与原文摘要不符",
    )
    topics = load(BENCH / "topics.json")
    require(
        len(topics) == len(record["titles"])
        and all(r["source"] in record["titles"][r["key"]] for r in topics),
        "标题署名与题集不符",
    )


def code_rerun(execution):
    reference = read("execution")
    require(execution["image"] == reference["image"], "隔离环境发生变化")
    for arm, actual in (("control", reference), ("after", execution)):
        source = API_PROOF / arm / "code.json"
        review = API_BOOK / arm / "reviewed.json"
        require(
            actual["capture"] == sha(source) and actual["review"] == sha(review),
            "生成的源程序和审查记录不符",
        )
        data = load(source)
        for r in data["rows"]:
            item = actual["rows"][r["key"]]
            require(
                item["sha"] == sha(scores.extract(r["text"]) or "")
                and len(item["tests"]) == 5,
                "样例和代码摘要不一致",
            )
    require(
        {k: (v["status"], v["tests"]) for k, v in reference["rows"].items()}
        == {k: (v["status"], v["tests"]) for k, v in execution["rows"].items()},
        "两批实际隔离用例结果不一致",
    )


def empty_results(case):
    names = {key for key, item in read("blend")["runs"].items() if item["empty"]}
    require(
        len(names) == len(case["runs"]) == 2 and set(case["runs"]) == names,
        "空结果实验组不符",
    )
    require(
        sha(case["phrase"]) == case["sha256"]
        and not case["tokens"]
        and case["positive_tokens"] == ["docker"]
        and case["positive_query"] == case["phrase"] + " docker",
        "分词对照不符",
    )
    require(
        set(case["fields"]) == {"title", "description", "body"}
        and all(
            d["search_analyzer"] == case["search_analyzer"]
            for d in case["fields"].values()
        ),
        "搜索分词配置不同",
    )
    for name in names:
        samples = read(f"performance/{name}/mix")["samples"]
        found = [(n, row[0]) for n, row in enumerate(samples) if row[2:4] == [0, 200]]
        require(found == [(case["sample_index"], case["input_id"])], "空结果定位不符")
    return len(names)


def quality():
    require(
        read("inventory")
        == read("inventory-after")
        == load(PROOF.parent / "scale/full-load.json")["verified"],
        "导入对账记录不一致",
    )
    locations(scores.dataset("language"), scores.dataset("pool")["cases"])
    code_rerun(read("execution-after"))
    for arm in ["control", "after"]:
        root = API_PROOF / arm
        credits(load(root / "credits.json"), root)
        labels = load(API_BOOK / arm / "judgments.json")
        topics = load(BENCH / "topics.json")
        groups = [
            scores.verify_capture(name, topics, labels, proof=root)
            for name in replay.NAMES
        ]
        require(sum(map(len, groups)) == 185, "回归题数量不符")
        for run, src in zip(
            load(root / "examples.json")["rows"],
            load(root / "example.json")["rows"][1:],
            strict=True,
        ):
            require(
                run["key"] == src["key"]
                and sha(proofs.reviewed(src, review=API_BOOK / arm / "reviewed.json"))
                == run["sha"],
                "Go 案例未绑定到原回答",
            )
    print(
        "已复核两次 API 会话记录、引文和程序摘要。数值复算使用 scripts/rag/rag_scores.py verify。"
    )


def timings():
    require(performance.analyze() == read("throughput"), "性能统计不符")
    require(blend.analyze() == read("blend"), "混合统计不符")
    test = read("soak")
    soak.verify(test)
    chart.verify()
    empty_results(read("empty"))
    ref = read("performance/ab-1b/hot-60")
    require(
        test["version"] == ref["version"]
        and test["workload"] == ref["workload"]
        and test["version"]["binaries"]["api"] == read("environment")["api_sha"],
        "持久运行版本或负载变化",
    )
    experiments = [
        *read("throughput")["runs"].values(),
        *read("blend")["runs"].values(),
        test["total"],
    ]
    print(
        "性能复算通过",
        {k: sum(x[k] for x in experiments) for k in ("n", "failures", "empty")},
    )


def recheck(known, pages, pool):
    old = scores.dataset("known-before")
    anchor = scores.dataset("pool")
    require(
        all(
            item["documents"] == old["documents"] and item["vectors"] == old["vectors"]
            for item in (known, pages, pool)
        ),
        "复测索引规模不同",
    )
    require(
        known["manifest"] == old["manifest"]
        and pool["topics"] == anchor["topics"]
        and pages["repeated"],
        "题集变化或没有重复请求",
    )
    unchanged = sum(
        a["id"] == b["id"] and a[k] == b[k] and "order" in b[k]
        for a, b in zip(old["rows"], known["rows"], strict=True)
        for k in scores.FORMS
    )
    same_pages = sum(
        x == y
        for x, y in zip(
            scores.dataset("pages-before")["rows"], pages["rows"], strict=True
        )
    )
    expected = anchor["cases"]
    require(set(pool["cases"]) == set(expected), "缺失或新增主题")
    natural = sum(
        expected[key]["pages"][style] == item["pages"][style]
        for key, item in pool["cases"].items()
        for style in scores.LANGS
    )
    return {
        "same_ranked_pages": unchanged,
        "same_responses": same_pages,
        "same_questions": natural,
        "same_pool": pool["cases"] == expected,
    }


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--search", type=Path)
    folder = parser.parse_args().search
    if folder:
        result = recheck(
            load(folder / "known-after.json"),
            load(folder / "pages-after.json"),
            load(folder / "pool-after.json"),
        )
        print("对照相同项", result)
        require(
            result
            == {
                "same_ranked_pages": 3000,
                "same_responses": 263,
                "same_questions": 90,
                "same_pool": True,
            },
            "新旧检索结果有差异",
        )
    else:
        quality()
        timings()
