"""统一两版搜索的前五评价池，复用已判过的文档，隐藏新增候选的来源版次与名次。"""

import argparse
import re
from collections import defaultdict
from itertools import batched
from pathlib import Path
from statistics import mean

from blog_cases import ARMS, BOOK, cases
from runtime import load, require, sha
from summary_metrics import paired_delta, subsets

# isort: split
from local import documents, save
from pool_compare import LABELS, binding, candidates
from ranking import metrics


def token(key, post):
    return sha(f"{key}|{post}")


def history():
    catalog = candidates()
    extra = load(LABELS)
    require(extra["inputs"] == binding(), "旧相关度标注与题集不匹配")
    out = {}
    for key, item in catalog.items():
        additional = extra["topics"][key]
        require(additional["ids"] == item["unseen"], "旧标注顺序有变")
        out[key] = {
            **item["known"],
            **dict(zip(additional["ids"], additional["grades"], strict=True)),
        }
    return out


def questions():
    return [q for q in cases() if q.post]


def pages(raw):
    bank = {q.key: q for q in questions()}
    ranks = {}
    entire = defaultdict(set)
    for arm in ARMS:
        ranks[arm] = {}
        for row in raw[arm]:
            key = row["key"]
            if key not in bank:
                continue
            q = bank[key]
            selected = row["items"][:5]
            require(
                key not in ranks[arm] and len(set(selected)) == len(selected),
                "重复的题目或候选",
            )
            ranks[arm][key] = selected
            entire[q.cluster].update([*selected, q.post])
        require(set(ranks[arm]) == bank.keys(), "自然题的搜索记录不完整")
    return ranks, entire


def combine(expected, old, additional):
    require(additional.keys() <= expected.keys(), "判读串题")
    output = {}
    for key, ids in expected.items():
        fresh = additional.get(key, {})
        existing = old.get(key, {})
        require(
            set(fresh) == ids - existing.keys(),
            "需要覆盖全部未判候选，且不能修改原等级",
        )
        merged = {i: existing[i] if i in existing else fresh[i] for i in sorted(ids)}
        require(
            all(type(g) is int and g in (0, 1, 2) for g in merged.values()),
            "相关度不是 0/1/2",
        )
        output[key] = merged
    return output


def plan(input_file):
    _, union = pages(load(input_file))
    prior = history()
    todo = {}
    for key, ids in union.items():
        for did in ids - prior.get(key, {}).keys():
            todo[token(key, did)] = (key, did)
    return dict(sorted(todo.items()))


def captures(path):
    todo = plan(path)
    digest = {}
    anonymous = {}
    ref = re.compile(r"\[(?:原问题|博客原文)\]\((https://[^)]+)\)")
    for group in batched(sorted({p for _, p in todo.values()}), 32):
        results = documents(list(group), ["body", "title", "revision", "visible"])
        for post in group:
            d = results[post]
            matches = ref.findall(d["body"])
            require(
                d["visible"] and d["revision"] == 1 and len(matches) == 1,
                "文章来源或可见性错误",
            )
            digest[post] = {
                "sha": sha(d["body"]),
                "title_sha": sha(d["title"]),
                "source": matches[0],
            }
            for uid, (key, did) in todo.items():
                if did != post:
                    continue
                anonymous[uid] = {
                    "cluster": key,
                    "title": d["title"],
                    "body": d["body"],
                }
    return {"pages": sha(path), "source": digest}, {
        "items": dict(sorted(anonymous.items()))
    }


def make_report(path, manifest, decisions):
    todo = plan(path)
    require(
        todo.keys() == decisions.keys() and manifest["pages"] == sha(path),
        "缺失判读或页面摘要改变",
    )
    grades = defaultdict(dict)
    for uid, (key, post) in todo.items():
        grades[key][post] = decisions[uid]
    result = {
        "pages": sha(path),
        "protocol": sha(BOOK / "POOL.md"),
        "legacy": sha(LABELS),
        "source": manifest["source"],
        "grades": dict(grades),
    }
    score(path, result, False)
    return result


def score(path, data, intervals=True):
    require(
        data["pages"] == sha(path)
        and data["protocol"] == sha(BOOK / "POOL.md")
        and data["legacy"] == sha(LABELS),
        "候选池或判准的摘要改变",
    )
    rankings, expected = pages(load(path))
    previous = history()
    marks = combine(expected, previous, data["grades"])
    needed = {v for g in data["grades"].values() for v in g}
    require(needed == data["source"].keys(), "缺少文章摘要")
    for ref in data["source"].values():
        require(
            ref["source"].startswith("https://")
            and all(re.fullmatch("[a-f0-9]{64}", ref[k]) for k in ("sha", "title_sha")),
            "无效的文章摘要",
        )
    entries = questions()
    per = {
        a: {q.key: metrics(rankings[a][q.key], marks[q.cluster], 5) for q in entries}
        for a in ARMS
    }
    result = {
        "intents": len(marks),
        "pairs": sum(map(len, marks.values())),
        "new": sum(map(len, data["grades"].values())),
        "unique_new": len(needed),
        "no_positive": [k for k, g in marks.items() if not any(g.values())],
    }
    for name, subset in subsets(entries).items():
        result[name] = {}
        for a in ARMS:
            selected = [per[a][q.key] for q in subset]
            result[name][a] = {
                "n": len(selected),
                **{k: sum(item[k] for item in selected) for k in ("hit", "direct")},
                **{
                    k: mean(item[k] for item in selected)
                    for k in ("ndcg", "rr", "precision", "recall")
                },
            }
        if intervals and name in ("technical", "topics", "blogs"):
            for target in ("direct", "ndcg"):
                pairs = {a: {k: v[target] for k, v in per[a].items()} for a in ARMS}
                result[name]["d_" + target] = paired_delta(subset, pairs)
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("capture", "publish"))
    parser.add_argument("--pages", type=Path, required=True)
    parser.add_argument("--folder", type=Path, required=True)
    parser.add_argument("--out", type=Path)
    args = parser.parse_args()
    if args.mode == "capture":
        m, b = captures(args.pages)
        save(args.folder / "manifest.json", m)
        save(args.folder / "blind.json", b)
        print("待判读", len(b["items"]))
    else:
        require(args.out is not None, "请指定输出文件")
        save(
            args.out,
            make_report(
                args.pages,
                load(args.folder / "manifest.json"),
                load(args.folder / "decisions.json"),
            ),
        )
