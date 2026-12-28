"""在全新目录还原各轮优化前的应用文件。不会切换 Git 分支或改写工作树。"""

import argparse
import difflib
from pathlib import Path

from compare import PROOF, QUESTIONS, ROOT, load, save, sha
from scores import require

ORIGIN = PROOF.parent / "assessment-version.json"
DELTA = QUESTIONS / "previous.json"
RELEVANCE = PROOF.parent / "relevance-version.json"
RAG_DELTA = ROOT / "bench/rag/previous.json"
API_RELEASE = PROOF.parent / "rag-version.json"
API_DELTA = ROOT / "bench/blog/pre-blog.json"
RANK_RELEASE = PROOF.parent / "blog-rank-version.json"
RANK_DELTA = ROOT / "bench/blog/pre-citation.json"
BLOG_STAGE = PROOF.parent / "blog-stage-version.json"
BLOG_DELTA = ROOT / "bench/blog/first-run.json"
FOLDERS = {"cmd", "configs", "deploy", "internal", "scripts", "web"}


def relative(key):
    path = Path(key)
    require(
        path.parts
        and not path.anchor
        and ".." not in path.parts
        and ":" not in key
        and "\\" not in key
        and key == path.as_posix()
        and (path.parts[0] in FOLDERS or key in {"go.mod", "go.sum"}),
        "源文件路径错误",
    )
    return path


def difference(new, old):
    a = new.decode("utf-8").splitlines(keepends=True)
    b = old.decode("utf-8").splitlines(keepends=True)
    matcher = difflib.SequenceMatcher(None, a, b, autojunk=False)
    return {
        "current": sha(new),
        "edits": [
            [start, end, "".join(b[i:j])]
            for op, start, end, i, j in matcher.get_opcodes()
            if op != "equal"
        ],
    }


def restore(current, change, expected):
    require(sha(current) == change["current"], "应用版本已变化，不能复用旧差异")
    rows = current.decode("utf-8").splitlines(keepends=True)
    pos = 0
    output = []
    for start, stop, content in change["edits"]:
        require(pos <= start <= stop <= len(rows), "复现文件的行号异常")
        output.extend(rows[pos:start])
        output.append(content)
        pos = stop
    output.extend(rows[pos:])
    data = "".join(output).encode("utf-8")
    require(sha(data) == expected, "还原的文件与原版指纹不一致")
    return data


def manifest(origin=ORIGIN):
    record = load(origin)
    size = {RELEVANCE: 196, API_RELEASE: 202, BLOG_STAGE: 205, RANK_RELEASE: 205}.get(
        origin, 181
    )
    files = record["files"]
    content = "".join(f"{digest}  {name}\n" for name, digest in files.items())
    require(sha(content) == record["sha256"] and len(files) == size, "原版清单不符")
    return files


def recover(base, current, changes):
    require(changes.keys() <= base.keys(), "差异超出该版应用清单")
    files = {}
    for key, digest in base.items():
        relative(key)
        data = current[key]
        if key in changes:
            data = restore(data, changes[key], digest)
        require(sha(data) == digest, f"原始应用文件摘要不符 {key}")
        files[key] = data
    return files


def source_files(origin):
    # 较早的迭代以 196 个文件的版本为起点。先还原这一版，再应用更早的差异。
    if origin == ORIGIN:
        return relevance_files()
    if origin == RELEVANCE:
        return api_files()
    return {key: (ROOT / relative(key)).read_bytes() for key in manifest(origin)}


def api_files():
    # 还原原有 API 评测版本，仅存源码差异，不读取模型回答。
    return recover_version(API_RELEASE, API_DELTA)


def relevance_files(path=RAG_DELTA):
    return recover_version(RELEVANCE, path)


def recover_version(origin, path):
    delta = load(path)
    require(delta["reference"] == sha(origin), "原版清单与差异不符")
    return recover(manifest(origin), source_files(origin), delta["changes"])


def record(folder, path, origin=ORIGIN):
    current = source_files(origin)
    changes = {}
    for key, expected in manifest(origin).items():
        name = relative(key)
        old = (folder / name).read_bytes()
        require(sha(old) == expected, f"基准文件与原版不符 {key}")
        new = current[key]
        if new != old:
            change = difference(new, old)
            require(restore(new, change, expected) == old, "差异校验错误")
            changes[key] = change
    save(path, {"reference": sha(origin), "changes": changes})
    print("已记录", len(changes), "份应用差异")


def verify(destination=None, path=DELTA, origin=ORIGIN):
    checked = recover_version(origin, path)
    base = manifest(origin)
    if destination is not None:
        destination.mkdir(parents=True, exist_ok=False)
        for name, data in checked.items():
            target = destination / name
            target.parent.mkdir(parents=True, exist_ok=True)
            with target.open("xb") as writer:
                writer.write(data)
            require(sha(target) == base[name], "写入后摘要不符")
    print("原版应用文件已核验", len(checked))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["record", "restore", "verify"])
    parser.add_argument("folder", nargs="?", type=Path)
    parser.add_argument("--delta", type=Path)
    parser.add_argument("--relevance", action="store_true", help="还原上一轮的 4B 应用")
    parser.add_argument(
        "--api", action="store_true", help="核验首次完整 API 评测的源码版本"
    )
    parser.add_argument(
        "--blog-stage", action="store_true", help="还原扩容后的首次评测应用"
    )
    parser.add_argument("--rank", action="store_true", help="核验引文修订前的检索定版")
    args = parser.parse_args()
    if sum((args.api, args.relevance, args.blog_stage, args.rank)) > 1:
        parser.error("每次只能选择一个历史版本")
    origin = API_RELEASE if args.api else RELEVANCE if args.relevance else ORIGIN
    path = args.delta or (
        API_DELTA if args.api else RAG_DELTA if args.relevance else DELTA
    )
    if args.blog_stage:
        origin = BLOG_STAGE
        path = args.delta or BLOG_DELTA
    if args.rank:
        origin = RANK_RELEASE
        path = args.delta or RANK_DELTA
    if args.action == "verify":
        verify(path=path, origin=origin)
    elif not args.folder:
        parser.error("指定基准目录或新的输出目录")
    elif args.action == "record":
        record(args.folder, path, origin)
    else:
        verify(args.folder, path, origin)


if __name__ == "__main__":
    main()
