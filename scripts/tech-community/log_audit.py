"""只读核查本机隔离演练日志。输出统计数字和类别，不输出命中内容。"""

import argparse
import json
import re
from collections import Counter
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MARKERS = {
    "邮箱": r"[\w.+-]+@[\w.-]+\.[a-z]{2,}",
    "认证凭据": (
        r"bearer\s+[a-z\d._~-]+|eyJ[\w-]+\.[\w-]+\.[\w-]+|"
        r"(?:access_token|refresh_token|api_key|password|cookie|"
        r"continuation)"
        r"""["']?\s*[:=]\s*\S+|-----BEGIN [A-Z ]*PRIVATE KEY-----"""
    ),
    "验证码": r"""(?:dev_code|verification_code|验证码)["']?\s*[:=]\s*\S+""",
    "签名地址": r"X-Amz-(?:Signature|Credential|Security-Token)=",
    "查询参数": r"[?&](?:q|question|prefix|follow_up)=",
}


def inspect_text(text, samples):
    flags = [
        name
        for name, pattern in MARKERS.items()
        if re.search(pattern, text, re.I)
    ]
    if any(value in text for value in samples):
        flags.append("合成原文")
    return flags


def audit(root, project, samples):
    if not re.fullmatch("xns[a-z0-9-]{2,24}|models-run", project):
        raise ValueError("仅支持本机的隔离项目")
    folder = root / "tmp" / project
    if not folder.is_dir() or folder.is_symlink() or folder.is_junction():
        raise ValueError("未找到可核查的日志目录")
    count = size = 0
    hits = Counter()
    for path in sorted(folder.iterdir()):
        if not re.fullmatch(
            r"(api|worker|web|bge|qwen)-[\w-]+\.(log|err|out)", path.name
        ):
            continue
        if not path.is_file() or path.is_symlink():
            continue
        data = path.read_bytes()
        count += 1
        size += len(data)
        hits.update(inspect_text(data.decode("utf-8", "replace"), samples))
    if not count:
        raise ValueError("没有匹配的运行日志")
    return {
        "project": project,
        "files": count,
        "bytes": size,
        "flags": dict(hits),
    }


def known_samples():
    paths = [ROOT / "scripts/tech-community/demo.json"]
    paths.extend((ROOT / "bench/community").glob("corpus-v*.json"))
    snippets = set()
    for path in paths:
        data = json.loads(path.read_text(encoding="utf-8"))
        if data.get("question"):
            snippets.add(data["question"])
        for item in data.get("cases", []):
            snippets.add(item["question"])
        for post in data["posts"]:
            snippets.update(post["body"].splitlines())
    return sorted(x for x in snippets if len(x) >= 16)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("projects", nargs="+")
    parser.add_argument("--directory", type=Path, default=ROOT)
    args = parser.parse_args()
    samples = known_samples()
    results = [audit(args.directory, p, samples) for p in args.projects]
    report = {
        "time": datetime.now(timezone.utc).isoformat(),
        "scope": "只查指定应用和模型进程日志，按敏感模式及合成整句匹配",
        "patterns": list(MARKERS),
        "samples": len(samples),
        "results": results,
    }
    print(json.dumps(report, ensure_ascii=False, indent=2))
    if any(row["flags"] for row in results):
        raise SystemExit(1)


if __name__ == "__main__":
    main()
