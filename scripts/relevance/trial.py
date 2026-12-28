"""用最小行差异在新目录重建实验阶段的 Go API。不给实验开关增加生产配置。"""

import argparse
from pathlib import Path

from compare import QUESTIONS, ROOT, load, save, sha
from prior import difference, relative, relevance_files, restore
from scores import require

ARCHIVE = QUESTIONS / "trials.json"


def application(key):
    try:
        path = relative(key)
    except ValueError:
        return False
    return key in {"go.mod", "go.sum"} or (
        path.parts[0] in {"cmd", "internal"}
        and path.suffix in {".go", ".txt", ".lua"}
        and not path.name.endswith("_test.go")
    )


def inputs(tree):
    paths = [tree / name for name in ("go.mod", "go.sum")]
    for folder in ("cmd", "internal"):
        paths.extend((tree / folder).rglob("*"))
    return {
        p.relative_to(tree).as_posix(): p.read_bytes()
        for p in sorted(paths)
        if p.is_file() and application(p.relative_to(tree).as_posix())
    }


def digest(files):
    return sha("".join(f"{sha(files[k])}  {k}\n" for k in sorted(files)))


def capture(root, snapshot):
    current, previous = inputs(root), inputs(snapshot)
    return {
        "current": digest(current),
        "expected": digest(previous),
        "omit": sorted(current.keys() - previous.keys()),
        "patches": {
            k: {"expected": sha(data), **difference(current.get(k, b""), data)}
            for k, data in previous.items()
            if data != current.get(k)
        },
    }


def materialize(root, plan):
    files = inputs(root)
    if root == ROOT and digest(files) != plan["current"]:
        files = {k: v for k, v in relevance_files().items() if application(k)}
    require(digest(files) == plan["current"], "当前 API 源码版本变化")
    for key in plan["omit"]:
        require(key in files, "移除项不在输入清单")
        del files[key]
    for key, patch in plan["patches"].items():
        require(application(key), "包含构建范围外的文件")
        files[key] = restore(files.get(key, b""), patch, patch["expected"])
    require(digest(files) == plan["expected"], "复原后源码摘要不同")
    return files


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["record", "restore", "verify"])
    parser.add_argument("names", nargs="*")
    parser.add_argument("--output", type=Path)
    parser.add_argument("--archive", type=Path, default=ARCHIVE)
    args = parser.parse_args()
    if args.action == "record":
        if not args.names:
            parser.error("需要提供 name=source 形式的源码快照")
        records = {}
        for entry in args.names:
            name, _, folder = entry.partition("=")
            require(name.isalnum() and name not in records and folder, "试验名无效")
            records[name] = capture(ROOT, Path(folder))
            materialize(ROOT, records[name])
        save(args.archive, records)
        return
    plans = load(args.archive)
    if args.action == "restore":
        if len(args.names) != 1 or not args.output:
            parser.error("重建时指定一个试验和全新的输出目录")
        files = materialize(ROOT, plans[args.names[0]])
        args.output.mkdir(parents=True, exist_ok=False)
        for key, data in files.items():
            filename = args.output / relative(key)
            filename.parent.mkdir(parents=True, exist_ok=True)
            with filename.open("xb") as handle:
                handle.write(data)
        require(inputs(args.output) == files, "输出目录文件不一致")
        return
    for name, record in plans.items():
        files = materialize(ROOT, record)
        print(name, len(files), digest(files))


if __name__ == "__main__":
    main()
