"""不切换分支、不改当前工作树，通过 Go 文件映射重建两版实验程序。"""

import argparse
import subprocess
import sys
from pathlib import Path

from rag_trace import ARMS, RUNS, SCRIPTS, load, require, save, sha

sys.path.insert(0, str(SCRIPTS / "tech-community"))
from prior import RELEVANCE, ROOT, api_files, relative, relevance_files
from release import version

MANIFEST = RUNS.parent / "rag-version.json"


def mapping(root, copy, files, previous):
    require(previous.keys() <= files.keys(), "旧版应包含的文件不在工作树")
    overlay = {}
    for key, digest in files.items():
        file = root / relative(key)
        require(file.is_file() and sha(file) == digest, f"当前应用有变 {key}")
        if key not in previous:
            # 空值仅表示本次编译不使用这条路径。
            overlay[str(file)] = ""
        elif sha(previous[key]) != digest:
            temp = copy / relative(key)
            temp.parent.mkdir(parents=True, exist_ok=True)
            with temp.open("xb") as output:
                output.write(previous[key])
            overlay[str(file)] = str(temp)
    return overlay


def releases():
    return {
        arm: load(source)["sha256"]
        for arm, source in zip(ARMS, (RELEVANCE, MANIFEST), strict=True)
    }


def check(meta):
    require(meta["releases"] == releases(), "两份应用清单或顺序改变")
    files = meta["executables"]
    require(
        files.keys() == set(ARMS)
        and len(set(files.values())) == 2
        and all(len(x) == 64 for x in files.values()),
        "程序摘要无效或两版相同",
    )
    return files


def build(path):
    manifest = version(ROOT)
    path.mkdir(parents=True, exist_ok=False)
    meta = {
        "go": subprocess.check_output(["go", "version"], text=True, cwd=ROOT).strip(),
        "releases": releases(),
        "executables": {},
    }
    for arm in ARMS:
        target = path / (arm + ".exe")
        command = ["go", "build", "-buildvcs=false", "-p", "1"]
        prior = relevance_files() if arm == "control" else api_files()
        overlay = mapping(ROOT, path / (arm + "-source"), manifest["files"], prior)
        config = path / (arm + "-build.json")
        save(config, {"Replace": overlay})
        command.extend(["-overlay", str(config)])
        subprocess.run([*command, "-o", str(target), "./cmd/api"], check=True, cwd=ROOT)
        meta["executables"][arm] = sha(target)
    files = check(meta)
    meta["original_match"] = (
        files["control"] == load(RUNS / "control/runtime.json")["api"]
    )
    save(path / "build.json", meta)
    print(meta)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("output", type=Path)
    build(parser.parse_args().output.resolve())
