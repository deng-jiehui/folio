"""生成应用指纹、干净复验树或不含运行数据的源码交付包。需要 Python 3.12。"""

import argparse
import hashlib
import json
import posixpath
import re
import shutil
from pathlib import Path
from zipfile import ZIP_DEFLATED, ZipFile

ROOT = Path(__file__).resolve().parents[2]
BASE = "892e2d29e84cc6c573dba567e2456d1d6c3c479e"
PROOF = Path("docs/tech-community/evidence/blog-version.json")
TOP = {
    ".gitignore",
    ".gitattributes",
    ".golangci.yml",
    "go.mod",
    "go.sum",
    "Makefile",
    "PLAN.md",
    "README.md",
}
FOLDERS = {
    "bench",
    "cmd",
    "configs",
    "deploy",
    "design",
    "docs",
    "internal",
    "scripts",
    "web",
}
OMIT = {
    ".git",
    "keys",
    "tmp",
    "__pycache__",
    "node_modules",
    "dist",
    "playwright-report",
    "test-results",
    "coverage",
    "venv",
}
TYPES = {
    ".go",
    ".lua",
    ".yaml",
    ".yml",
    ".sql",
    ".json",
    ".jsonl",
    ".md",
    ".txt",
    ".png",
    ".svg",
    ".mmd",
    ".cjs",
    ".log",
    ".csv",
    ".sh",
    ".ps1",
    ".patch",
    ".py",
    ".mjs",
    ".ts",
    ".vue",
    ".css",
    ".html",
}
PROOF_TYPES = {".json", ".jsonl", ".csv", ".png", ".log", ".txt"}
RUNTIME_STATE = {"session.json", "api.json", "worker.json", "web.json"}
WEB = {
    "web/package.json",
    "web/package-lock.json",
    "web/tsconfig.json",
    "web/vite.config.ts",
    "web/index.html",
    "web/bench/scale.mjs",
    "web/bench/scale-report.mjs",
    "web/bench/conversation.mjs",
}
MODEL = {
    "scripts/tech-community/requirements.txt",
    "scripts/tech-community/embedding.py",
    "scripts/tech-community/models.ps1",
    "scripts/tech-community/requirements-retrieval.txt",
    "scripts/tech-community/multilingual.py",
    "scripts/tech-community/build_titles.py",
    "scripts/tech-community/title_index.py",
    "scripts/tech-community/cross_encoder.py",
    "scripts/tech-community/retrieval_models.py",
    "scripts/tech-community/title_server.py",
    "scripts/community.ps1",
}


def inventory(root):
    """只有源码、技术资料及指定证据目录允许进入交付包。"""
    result = []
    for folder, dirs, files in root.walk():
        dirs[:] = [
            d
            for d in dirs
            if (folder != root or d in FOLDERS)
            and d not in OMIT
            and not d.startswith(".")
            and not (folder / d).is_junction()
            and not (folder / d).is_symlink()
        ]
        for name in files:
            path = folder / name
            rel = path.relative_to(root).as_posix()
            if path.is_symlink() or not path.is_file():
                continue
            if folder == root:
                if name in TOP:
                    result.append(name)
                continue
            if name.startswith((".", "~")) or path.suffix == ".pyc":
                continue
            if rel.startswith("configs/") and rel != "configs/folio.yaml":
                continue
            if rel.startswith("docs/tech-community/evidence/"):
                if path.suffix not in PROOF_TYPES or name in RUNTIME_STATE:
                    continue
                if path.suffix == ".log" and name.startswith(
                    ("api-", "worker-", "web-")
                ):
                    continue
            elif path.suffix == ".log":
                continue
            if name in ("Dockerfile", "Redisfile") or path.suffix in TYPES:
                result.append(rel)
    return sorted(result)


def digest(path):
    with path.open("rb") as handle:
        return hashlib.file_digest(handle, "sha256").hexdigest()


def application(name):
    if name in WEB | MODEL | {"go.mod", "go.sum"}:
        return True
    if name.endswith("_test.go") or Path(name).name.startswith("test_"):
        return False
    return name.startswith(
        (
            "cmd/",
            "configs/",
            "deploy/",
            "internal/",
            "scripts/scale/",
            "web/src/",
            "web/public/",
        )
    )


def version(root):
    files = {name: digest(root / name) for name in inventory(root) if application(name)}
    lines = "".join(f"{sha}  {name}\n" for name, sha in files.items())
    return {
        "reference": BASE,
        "sha256": hashlib.sha256(lines.encode("utf-8")).hexdigest(),
        "files": files,
    }


def check_manual_links(root, names):
    """对照实际入包清单检查本次新增手册的相对文件和目录链接。"""
    paths = set(names)
    dirs = {parent.as_posix() for name in names for parent in Path(name).parents}
    missing = []
    count = 0
    for name in names:
        if name != "README.md" and not (
            name.startswith("docs/tech-community/") and name.endswith(".md")
        ):
            continue
        content = (root / name).read_text(encoding="utf-8")
        for link in re.findall(r"\]\(([^()\s]+)\)", content):
            path = link.partition("#")[0]
            if not path or path.startswith(("http://", "https://")):
                continue
            count += 1
            ref = posixpath.normpath(posixpath.join(posixpath.dirname(name), path))
            if ref not in paths and ref not in dirs:
                missing.append(f"{name} -> {link}")
    if missing:
        raise ValueError("手册链接未入包\n" + "\n".join(missing))
    return count


def build_archive(root, target):
    checksum = Path(str(target) + ".sha256")
    if checksum.exists() or checksum.is_symlink():
        raise FileExistsError(checksum)
    names = inventory(root)
    count = check_manual_links(root, names)
    print(f"手册相对链接核对 {count} 处")
    target.parent.mkdir(parents=True, exist_ok=True)
    with ZipFile(target, "x", compression=ZIP_DEFLATED) as archive:
        for name in names:
            archive.write(root / name, name)
    with ZipFile(target) as archive:
        if archive.namelist() != names or archive.testzip() is not None:
            raise ValueError("交付包完整性校验失败")
        for name in names:
            data = archive.read(name)
            if hashlib.sha256(data).hexdigest() != digest(root / name):
                raise ValueError(f"交付内容不一致 {name}")
    result = f"{digest(target)}  {target.name}\n"
    with checksum.open("x", encoding="utf-8") as fh:
        fh.write(result)
    print(f"{len(names)} 项，{target.stat().st_size} 字节")
    print(result.strip())


def snapshot(root, target):
    """快照必须为全新目录，不复用运行数据、生成文件或安装的依赖。"""
    names = inventory(root)
    target.mkdir(parents=True, exist_ok=False)
    for name in names:
        dest = target / name
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(root / name, dest)
    if inventory(target) != names or version(root) != version(target):
        raise ValueError("干净复验树与源目录不一致")
    print(f"复验树 {target}，共 {len(names)} 项")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "action", choices=("version", "record", "snapshot", "zip", "verify")
    )
    parser.add_argument("target", nargs="?", type=Path)
    args = parser.parse_args()
    data = version(ROOT)
    print(f"应用 SHA-256 {data['sha256']}，共 {len(data['files'])} 项")
    proof = ROOT / PROOF
    if args.action == "record":
        proof.parent.mkdir(parents=True, exist_ok=True)
        with proof.open("w", encoding="utf-8", newline="\n") as handle:
            json.dump(data, handle, ensure_ascii=False, indent=2)
            handle.write("\n")
    if (
        args.action in ("zip", "verify")
        and json.loads(proof.read_text(encoding="utf-8")) != data
    ):
        raise ValueError("应用文件已变化，请复查新版本并重新记录指纹")
    if args.action == "verify":
        count = check_manual_links(ROOT, inventory(ROOT))
        print(f"手册相对链接核对 {count} 处")
    if args.action == "zip":
        target = args.target or (ROOT / "delivery" / "小年书-大规模搜索实测版.zip")
        build_archive(ROOT, target)
    if args.action == "snapshot":
        if not args.target:
            parser.error("请指定全新的复验目录")
        snapshot(ROOT, args.target.resolve())


if __name__ == "__main__":
    main()
