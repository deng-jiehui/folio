"""在热词中散布不重复的新问题，统计两类请求各自的延迟。"""

import argparse
import json
import re
import shutil
import subprocess
from pathlib import Path
from statistics import median

import instrument
import observe
import performance
from local import PROOF, ROOT, load, save, sha
from scores import require
from snapshot import hot_queries

MAIN = "scripts/scale/bench/main.go"
SOURCE = observe.DATASET.parent
PLAN = ((50, 80), (80, 50), (80, 50), (50, 80))


def questions():
    """每份文件另取 360 个短语，按分片交错，再切成独立组。"""
    skip = set(hot_queries())
    for filename in ("unique.json", "stress.json", "endurance.json"):
        skip.update(load(SOURCE / filename))
    buckets = []
    for i in range(1, 26):
        bucket = []
        with (SOURCE / "ready" / f"{i:03}.jsonl").open(encoding="utf-8") as stream:
            for row in stream:
                title = json.loads(row)["title"]
                words = re.findall(r"\b[a-zA-Z]{3,24}\b", title.lower())
                phrase = " ".join(words[-4:])
                if len(words) >= 4 and phrase not in skip:
                    skip.add(phrase)
                    bucket.append(phrase)
                if len(bucket) == 360:
                    break
        require(len(bucket) == 360, "每个分片需要 360 个新短语")
        buckets.append(bucket)
    return [x for group in zip(*buckets, strict=True) for x in group][:8960]


def select(words, section, pct):
    require(
        len(set(words)) == len(words) == 8960 and pct in (50, 80) and 1 <= section <= 4,
        "混合流量分组无效",
    )
    start = (section - 1) * 2240 + (1600 if pct == 80 else 0)
    return words[start : start + 32 * (100 - pct)]


def source():
    original = instrument.read(MAIN)
    code = instrument.change(
        original,
        'unique := *mode == "unique"',
        'unique := *mode == "unique" || *mode == "blend"',
    )
    marker = "if *cycles != 1"
    return instrument.change(
        code,
        marker,
        """
    if *mode == "blend" {
        if len(list) != 640 && len(list) != 1600 {
            log.Fatal("混合组缺少长尾词")
        }
        terms := queries("keyword")
        if len(terms) != 32 { log.Fatal("热词数量错误") }
        for _, hot := range terms {
            if seen[hot.Q] { log.Fatal("词集相交") }
        }
        for len(list) < 3200 { list = append(list, terms...) }
    }
    """
        + marker,
    )


def prepare(original, dest, words):
    source_info = load(original / "version.json")
    require(
        not source_info["trace"] and source_info["variant"] in ("baseline", "current"),
        "只允许普通构建",
    )
    require(sha(original / "api.exe") == source_info["binaries"]["api"], "源构建不匹配")
    dest.mkdir(parents=True, exist_ok=False)
    overlay = dest / "overlay.json"
    target = dest / "main.go"
    target.write_text(source(), encoding="utf-8", newline="\n")
    save(overlay, {"Replace": {str(ROOT / MAIN): str(target)}})
    client = dest / "bench.exe"
    subprocess.run(
        [
            "go",
            "build",
            "-buildvcs=false",
            "-overlay=" + str(overlay),
            "-o",
            str(client),
            "./scripts/scale/bench",
        ],
        cwd=ROOT,
        check=True,
    )
    shutil.copyfile(original / "api.exe", dest / "api.exe")
    save(dest / "words.json", words)
    save(
        dest / "version.json",
        {
            **source_info,
            "binaries": {**source_info["binaries"], "bench": sha(client)},
            "blend": sha(target),
            "words": sha(dest / "words.json"),
        },
    )


def groups(samples, pct):
    require(sorted(x[0] for x in samples) == list(range(3200)), "流量序号错误")
    threshold = (100 - pct) * 32
    result = {}
    for kind in ("new", "hot"):
        values = [x[1] for x in samples if (x[0] < threshold) == (kind == "new")]
        result[kind + "_p95_ms"] = performance.quantile(values, 95)
    return result


def analyze(folder=performance.PERF):
    document = {"runs": {}, "hashes": {}, "diff": {}, "summary": {}}
    version_ids = set()
    hashes = set()
    prior = ""
    for i, levels in enumerate(PLAN, 1):
        for pct in levels:
            previous = None
            for arm in "ab" if i % 2 else "ba":
                key = f"blend-{i}{arm}-{pct}"
                path = folder / key / "mix.json"
                raw = load(path)
                version = raw["version"]
                reference = load(folder / f"ab-1{arm}/hot-40.json")
                require(
                    version["binaries"]["api"]
                    == reference["version"]["binaries"]["api"]
                    and version["variant"] == reference["version"]["variant"],
                    "与正式 A/B 不是同一服务",
                )
                require(
                    raw["mode"] == "blend"
                    and raw["section"] == i
                    and raw["hot_percent"] == pct
                    and raw["workers"] == 40
                    and raw["start"] > prior
                    and raw["warmup"] is None,
                    "混合组安排错误",
                )
                prior = raw["start"]
                version_ids.add(
                    (version["binaries"]["bench"], version["words"], version["blend"])
                )
                hashes.add(raw["workload"])
                report = performance.summarize(raw, False)
                report.update(groups(raw["samples"], pct))
                document["runs"][key] = report
                document["hashes"][key] = sha(path)
                if previous:
                    document["diff"][f"{i}/{pct}"] = performance.compare(previous, raw)
                previous = raw
    require(len(hashes) == 8 and len(version_ids) == 1, "输入集合或客户端变化")
    for pct in (50, 80):
        stats = {}
        for arm in "ab":
            measures = [document["runs"][f"blend-{i}{arm}-{pct}"] for i in range(1, 5)]
            item = performance.aggregate(measures)
            for k in ("hot_p95_ms", "new_p95_ms"):
                item[k] = median(r[k] for r in measures)
            stats[arm] = item
        stats["ratio"] = stats["b"]["qps"] / stats["a"]["qps"]
        document["summary"][str(pct)] = stats
    return document


def main():
    cmd = argparse.ArgumentParser(description=__doc__)
    cmd.add_argument("--prepare", type=Path)
    cmd.add_argument("--record", action="store_true")
    cmd.add_argument("--runs", type=Path)
    args = cmd.parse_args()
    if args.prepare:
        root = args.prepare.resolve()
        require(root.is_relative_to(ROOT / "tmp"), "只能使用本机临时目录")
        words = questions()
        for variant in ("baseline", "current"):
            prepare(
                root / ("vanilla-" + variant), root / ("blendbin-" + variant), words
            )
        return
    report = analyze(args.runs or performance.PERF)
    filename = (args.runs or PROOF) / "blend.json"
    if args.record or args.runs:
        save(filename, report)
    else:
        require(load(filename) == report, "混合负载复算不一致")
    print(report["summary"])


if __name__ == "__main__":
    main()
