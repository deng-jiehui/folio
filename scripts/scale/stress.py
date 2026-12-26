"""生成去重的长尾查询，短语只保存在本机临时目录。"""

import argparse
import json
import re

import check
import fetch


def select_phrases(titles, seen, count):
    selected = []
    for title in titles:
        words = re.findall(r"\b[a-zA-Z]{3,24}\b", title.lower())
        if len(words) < 4:
            continue
        phrase = " ".join(words[-4:])
        if phrase not in seen:
            seen.add(phrase)
            selected.append(phrase)
        if len(selected) == count:
            return selected
    raise ValueError("分片内的长尾查询不足")


def sample(root, shards, count, seen):
    queries = []
    for index in range(1, shards + 1):
        file = root / "ready" / f"{index:03}.jsonl"
        with file.open(encoding="utf-8") as stream:
            titles = (json.loads(line)["title"] for line in stream)
            queries.extend(select_phrases(titles, seen, count))
    return queries


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--endurance", action="store_true")
    args = parser.parse_args()
    root = fetch.ROOT
    _, baseline = check.fixtures(root)
    seen = set(baseline)
    queries = sample(root, 20, 200, seen)
    target = root / "stress.json"
    if args.endurance:
        # 排除先前的 320 和 4000 组短语，避免重复搜索同一条查询。
        queries = sample(root, 25, 800, seen)
        target = root / "endurance.json"
    target.write_text(json.dumps(queries), "utf-8")
    print("生成全量库压测词", len(queries))


if __name__ == "__main__":
    main()
