"""生成不含版次和耗时的判读材料，复用相同问题、正文和终止状态的判读。"""

import argparse
import re
from pathlib import Path

from rag_trace import (
    ARMS,
    BOOK,
    RUNS,
    encoded,
    load,
    part_id,
    pick,
    require,
    save,
    subject,
)

# 先由 rag_trace 定位项目中的两套原始评测脚本。
# isort: split
import evaluate
import holdout

MODES = (*evaluate.GRADED, "aligned", "holdout")


def answer_id(row):
    return encoded([row["prompt"], holdout.visible(row)])


def judgment_key(row):
    refs = row["sources"] if isinstance(row["sources"], list) else []
    return encoded([answer_id(row), [pick(p) for p in refs]])


def entries(root, mode):
    return load(root / (mode + ".json"))["rows"]


def grading_folder(path, mode):
    # 补测按完整题组区分。绝不按题或按结果在两次测量间选择。
    repeat = path.parent / "after-extra"
    if path.name == "after" and mode in ("aligned", "holdout") and repeat.is_dir():
        return repeat
    return path


def all_inputs(arm, path):
    if arm == "after":
        return load(path / "packets.json")
    return {
        r["key"]: r["sources"]
        for mode in ("facts", "chinese")
        for r in entries(path, mode)
        if r["sources"]
    }


def pieces(packets):
    out = {}
    for key, docs in packets.items():
        for doc in docs:
            uid = part_id(key, doc)
            out.setdefault(subject(key), {})[uid] = doc["quote"]
    return {k: dict(sorted(v.items())) for k, v in sorted(out.items())}


def coverage(key, docs, marks):
    bits = 0
    for doc in docs:
        name = part_id(key, doc)
        grade = marks.get(name, {})
        require(
            re.fullmatch("[01]{2}", grade.get("facts", ""))
            and grade.get("why", "").strip(),
            f"片段判读缺失 {key} {name}",
        )
        bits |= int(grade["facts"], 2)
    return bits.bit_count()


def inherited():
    """复用已核对的 API 拒答和短答。只信任能在保留的 API 记录中找到的原文。"""
    confirmed = load(BOOK / "api-common.json")
    bodies, full = {}, {}
    for arm in ARMS:
        for mode in ("unknown", "context"):
            for row in entries(RUNS / arm, mode):
                sig = judgment_key(row)
                if sig not in confirmed:
                    continue
                proof = confirmed[sig]
                uid = answer_id(row)
                require(
                    proof["question"] == row["key"] and proof["answer"] == uid,
                    "复用题号或正文不符",
                )
                full[sig] = proof["mark"]
                bodies[uid] = {k: v for k, v in proof["mark"].items() if k != "cites"}
    require(full.keys() == confirmed.keys(), "存在无法追溯到 API 的判读")
    return bodies, full


def anonymous(root):
    bodies, references = {}, {}
    fragments = {}
    history, identical = inherited()
    for arm in ARMS:
        path = root / arm
        for mode in MODES:
            for row in entries(grading_folder(path, mode), mode):
                uid = answer_id(row)
                key = row["key"]
                item = {
                    "key": key,
                    "prompt": row["prompt"],
                    "text": row["text"],
                    "event": row["event"],
                    "code": row["code"],
                    "mode": row["mode"],
                }
                if uid not in history:
                    bodies.setdefault(mode, {}).setdefault(key, {})[uid] = item
                sig = judgment_key(row)
                if mode in evaluate.GRADED and sig not in identical and row["sources"]:
                    references.setdefault(mode, {}).setdefault(key, {})[sig] = {
                        **item,
                        "quotes": [p["quote"] for p in row["sources"]],
                    }
        for key, parts in pieces(all_inputs(arm, path)).items():
            fragments.setdefault(key, {}).update(parts)

    def ordered(data):
        return {
            group: {k: dict(sorted(by_key[k].items())) for k in sorted(by_key)}
            for group, by_key in data.items()
        }

    return {
        "answers": ordered(bodies),
        "citations": ordered(references),
        "segments": {k: dict(sorted(v.items())) for k, v in sorted(fragments.items())},
    }


def compile_arm(path, grades, ref_grades):
    previous, identical = inherited()
    record = evaluate.make_sheet(path)
    extra = {}
    recycled = {"body": 0, "whole": 0}
    for mode in MODES:
        for row in entries(grading_folder(path, mode), mode):
            uid, sig = answer_id(row), judgment_key(row)
            reused = uid in previous
            recycled["body"] += int(reused)
            key = row["key"]
            if mode in evaluate.GRADED and sig in identical:
                record[mode][key] = identical[sig]
                recycled["whole"] += 1
                continue
            require(reused or uid in grades, f"未判正文 {key} {uid}")
            mark = dict(previous[uid] if reused else grades[uid])
            if mode in ("aligned", "holdout"):
                extra.setdefault(mode, {})[holdout.uid(row)] = mark
                continue
            mark["cites"] = []
            if row["sources"]:
                cite = ref_grades.get(sig, {})
                require(
                    len(cite.get("cites", ())) == len(row["sources"])
                    and cite.get("why", "").strip(),
                    f"缺少引文判读 {key} {sig}",
                )
                mark["cites"] = cite["cites"]
                mark["source_note"] = cite["why"]
            record[mode][key] = mark
    evaluate.check_labels(record)
    return record, extra, recycled


def compile_all(root, book):
    answers = load(book / "answers.json")
    references = load(book / "citations.json")
    labels = load(book / "segments.json")
    todo = anonymous(root)
    for name, store in [("answers", answers), ("citations", references)]:
        keys = {
            uid
            for part in todo[name].values()
            for cases in part.values()
            for uid in cases
        }
        require(keys == store.keys(), f"{name} 新标注集合不等于待判集合")
    require(
        {uid for items in todo["segments"].values() for uid in items} == labels.keys(),
        "原文判读集合不符",
    )
    return {arm: compile_arm(root / arm, answers, references) for arm in ARMS}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("blind", "assemble", "check"))
    parser.add_argument("--root", type=Path, default=RUNS)
    parser.add_argument("--book", type=Path, default=BOOK)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    if args.action == "blind":
        if args.output is None:
            parser.error("请指定新目录中的匿名判读文件")
        save(args.output, anonymous(args.root))
        return
    for arm, (record, extra, reused) in compile_all(args.root, args.book).items():
        for name, data in [("judgments", record), ("extra", extra)]:
            target = args.book / arm / f"{name}.json"
            if args.action == "assemble":
                save(target, data)
            else:
                require(data == load(target), "判读结果已变化")
        print(arm, "复用数", reused)


if __name__ == "__main__":
    main()
