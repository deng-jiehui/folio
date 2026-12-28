"""只替换三条简答语句，在临时目录中编译检索定版和候选版。"""

import argparse
import subprocess
from pathlib import Path

from blog_cases import ARMS, BOOK, FROZEN, OUT, check_freeze
from runtime import ROOT, load, require, sha

# isort: split
from local import save
from prior import RANK_DELTA, RANK_RELEASE, recover_version
from rag_build import mapping
from release import version

RANK = OUT.parent / "blog-rank-version.json"
PROMPTS = BOOK / "advice.json"
PLAN = BOOK / "FOCUS.md"
NAME = "internal/answer/generate.go"


def sources():
    changes = load(PROMPTS)
    baseline = recover_version(RANK_RELEASE, RANK_DELTA)
    base = load(RANK)
    require(
        changes["name"] == NAME
        and base["files"][NAME] == changes["prior"]
        and len(changes["edits"]) == 3,
        "对照文件不符",
    )
    original = baseline[NAME]
    result = original
    for left, right in changes["edits"]:
        require(
            result.count(left.encode()) == 1 and right.encode() not in result,
            "简答语句有变化",
        )
        result = result.replace(left.encode(), right.encode())
    ordered = (original, result)
    texts = dict(zip(ARMS, ordered, strict=True))
    releases = {}
    for arm, text in texts.items():
        files = {**base["files"], NAME: sha(text)}
        lines = "".join(f"{digest}  {k}\n" for k, digest in files.items())
        releases[arm] = sha(lines)
        if arm == "before":
            require(
                files == base["files"] and releases[arm] == base["sha256"],
                "检索定版程序不符",
            )
        else:
            require(sha(text) == changes["candidate"], "候选文件异常")
    return texts, releases


def study():
    return {
        "protocol": FROZEN,
        "plan": sha(PLAN),
        "advice": sha(PROMPTS),
        "releases": sources()[1],
    }


def build(folder):
    check_freeze()
    require(folder.is_relative_to((ROOT / "tmp").resolve()), "请选择新的临时目录")
    folder.mkdir(parents=True, exist_ok=False)
    texts, _ = sources()
    info = study()
    binaries = {}
    current = version(ROOT)["files"]
    baseline = recover_version(RANK_RELEASE, RANK_DELTA)
    for arm, content in texts.items():
        config = folder / f"overlay-{arm}.json"
        overlay = mapping(ROOT, folder / arm, current, {**baseline, NAME: content})
        save(config, {"Replace": overlay})
        if arm == "after":
            # 另留仅替换短答提示的映射，针对当前代码运行候选提示测试。
            require(str(ROOT / NAME) in overlay, "候选提示未与工作树区分")
            save(
                folder / "advice-only.json",
                {"Replace": {str(ROOT / NAME): overlay[str(ROOT / NAME)]}},
            )
        cmd = ["go", "build", "-p", "2", "-buildvcs=false", "-overlay", str(config)]
        result = folder / f"api-{arm}.exe"
        subprocess.run([*cmd, "-o", str(result), "./cmd/api"], cwd=ROOT, check=True)
        binaries[arm] = sha(result)
    require(study() == info, "试验中发生改动")
    info["go"] = subprocess.check_output(["go", "version"], text=True).strip()
    info["binaries"] = binaries
    save(folder / "build.json", info)
    print(info)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("folder", type=Path)
    build(cli.parse_args().folder.resolve())
