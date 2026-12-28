"""把采集器的原段标注还原到 Markdown 行锚点，只导出段号、版本和耗时。"""

import argparse
import json
from pathlib import Path
from statistics import median

from blog_cases import BOOK, check_freeze
from runtime import load, require, sha

# isort: split
from local import save


def escaped(s):
    # 对应 Go 导入器的 renderBlock。引用必须保留经过相同转义的原句。
    for a, b in [
        ("\\", "\\\\"),
        ("[", "\\["),
        ("]", "\\]"),
        ("<", "&lt;"),
        (">", "&gt;"),
        ("`", "\\`"),
    ]:
        s = s.replace(a, b)
    return s.replace("~~~", r"\~\~\~")


def load_lines(path):
    with path.open("rb") as file:
        for line in file:
            yield json.loads(line)


def locate(source, blocks):
    check_freeze()
    posts = {b["post_id"]: b["blocks"] for b in load_lines(blocks)}
    wanted = {q["source"]: q for q in load(BOOK / "recent.json")}
    table = {}
    for row in load_lines(source):
        item = wanted.pop(row["url"], None)
        if not item:
            continue
        pins = {}
        for i, digest in item["passages"].items():
            part = row["blocks"][int(i)]
            text = part["text"]
            require(sha(text) == digest, "博客标注原段发生变化")
            if not part["code"]:
                text = escaped(text)
            anchors = [
                block["anchor"]
                for block in posts[item["post"]]
                if block["text"] == text or part["code"] and text in block["text"]
            ]
            require(len(anchors) == 1, "未找到唯一的原段锚点 " + item["key"])
            pins[i] = anchors[0]
        table[item["key"]] = pins
        if not wanted:
            break
    require(not wanted and len(table) == 36, "有标注未匹配原文")
    return table


def rows(path):
    values = {}
    for item in load_lines(path):
        key = item["key"]
        require(key not in values, "题号重复")
        values[key] = {k: item[k] or [] for k in ("before", "selected", "options")}
        values[key]["ms"] = item["ms"]
    return values


def stats(diagnosis):
    cases = diagnosis["anchors"]
    require(len(cases) == 36, "缺少题源")
    summary = []
    for data in diagnosis["experiments"]:
        require(data.keys() == cases.keys(), "诊断题源不一致")
        report = {"n": len(data)}
        for stage in ("before", "options", "selected"):
            count = total = all_found = shown = 0
            for key, entry in data.items():
                selected = set(entry[stage])
                gold = set(cases[key].values())
                found = gold & selected
                count += bool(found)
                all_found += gold == found
                total += len(found)
                shown += bool(selected)
            report[stage] = {
                "any": count,
                "all": all_found,
                "segments": total,
                "returned": shown,
            }
        report["median_ms"] = round(median(x["ms"] for x in data.values()), 3)
        summary.append(report)
    return summary


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--input", required=True, type=Path)
    parser.add_argument("--blocks", required=True, type=Path)
    parser.add_argument("--output", required=True, type=Path)
    parser.add_argument("sessions", nargs="+", type=Path)
    args = parser.parse_args()
    diagnosis = {
        "anchors": locate(args.input, args.blocks),
        "experiments": [rows(f) for f in args.sessions],
    }
    summary = stats(diagnosis)
    save(args.output, diagnosis)
    for report in summary:
        print(report["selected"], report["median_ms"])
