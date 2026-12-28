"""在不切换工作树的情况下重建与核对扩容前后的应用。"""

import argparse
import subprocess
from contextlib import ExitStack, contextmanager
from pathlib import Path

from blog_cases import ARMS, FROZEN, check_freeze
from runtime import BEFORE, DEFAULT_WORKERS, PORTS, ROOT, load, local_api, require, sha

# isort: split
from local import save
from prior import API_RELEASE, api_files
from rag_build import mapping
from release import version


def fingerprint():
    return {
        "before": load(API_RELEASE)["sha256"],
        "after": version(ROOT)["sha256"],
    }


def build(dest):
    check_freeze()
    folder = dest.resolve()
    require(
        folder.is_relative_to((ROOT / "tmp").resolve()), "请使用项目内新的临时构建目录"
    )
    folder.mkdir(parents=True, exist_ok=False)
    record = {
        "go": subprocess.check_output(["go", "version"], text=True, cwd=ROOT).strip(),
        "releases": fingerprint(),
        "protocol": FROZEN,
        "binaries": {},
    }
    diff = mapping(ROOT, folder / "original", version(ROOT)["files"], api_files())
    config = folder / "overlay.json"
    save(config, {"Replace": diff})
    for arm in ARMS:
        result = folder / f"api-{arm}.exe"
        cmd = ["go", "build", "-p", "2", "-buildvcs=false"]
        if arm == "before":
            cmd.extend(["-overlay", str(config)])
        subprocess.run(cmd + ["-o", str(result), "./cmd/api"], cwd=ROOT, check=True)
        record["binaries"][arm] = sha(result)
    require(record["releases"] == fingerprint(), "构建期间应用变化")
    record["matches_original"] = record["binaries"]["before"] == BEFORE
    save(folder / "build.json", record)
    print(record)


def validate(folder):
    control = load(folder / "build.json")
    if "advice" in control:
        from focus_build import study

        require(all(control[k] == v for k, v in study().items()), "简答对照版本不符")
    else:
        require(
            control["protocol"] == FROZEN and control["releases"] == fingerprint(),
            "题集或应用有变",
        )
    require(
        set(control["binaries"]) == set(ARMS)
        and len(set(control["binaries"].values())) == 2,
        "构建缺失或相同",
    )
    for arm in ARMS:
        require(
            control["binaries"][arm] == sha(folder / f"api-{arm}.exe"), "应用摘要不符"
        )
    return control


@contextmanager
def servers(folder, base=None, key=None, workers=DEFAULT_WORKERS):
    control = validate(folder)
    with ExitStack() as stack:
        routes = dict(zip(ARMS, PORTS, strict=True))
        for arm, port in routes.items():
            stack.enter_context(
                local_api(
                    folder / f"api-{arm}.exe",
                    control["binaries"][arm],
                    port,
                    base,
                    key,
                    workers,
                )
            )
        yield routes


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("folder", type=Path)
    build(parser.parse_args().folder)
