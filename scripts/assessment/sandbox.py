"""只执行已逐字检查且摘要一致的 Python 小函数。"""

import argparse
import ast
import inspect
import json
import re
import subprocess
from pathlib import Path

from local import BENCH, load, now, save, sha

IMAGE = "sha256:44cf1793efa7c7a476bb0f2cff81443f4a072c90c1cb127e2924933daa3e8c64"
REVIEW = BENCH / "reviewed.json"


def extract(text):
    pattern = r"^```(?:python(?:3)?|py)[ \t]*\n(.*?)^```[ \t]*$"
    match = re.search(
        pattern, text.replace("\r\n", "\n"), re.IGNORECASE | re.MULTILINE | re.DOTALL
    )
    return match[1] if match else None


def allowed(src):
    """辅助筛查。安全边界还包括逐项复核的摘要和无网络的受限容器。"""
    if len(src) > 8192:
        return False
    try:
        tree = ast.parse(src)
    except (ValueError, SyntaxError, RecursionError):
        return False
    if len(tree.body) != 1 or not isinstance(tree.body[0], ast.FunctionDef):
        return False
    if tree.body[0].name != "solve":
        return False
    names = {
        "len",
        "int",
        "float",
        "set",
        "list",
        "dict",
        "sorted",
        "sum",
        "Counter",
        "get_second_col",
    }
    attrs = {
        "append",
        "add",
        "get",
        "items",
        "update",
        "count",
        "sort",
        "strip",
        "split",
        "join",
    }
    for node in ast.walk(tree):
        if isinstance(node, (ast.Import, ast.ClassDef, ast.Global, ast.Nonlocal)):
            return False
        if isinstance(node, ast.ImportFrom) and (
            node.level
            or node.module != "collections"
            or [n.name for n in node.names] != ["Counter"]
            or node.names[0].asname
        ):
            return False
        if isinstance(node, ast.Name) and node.id.startswith("_"):
            return False
        if isinstance(node, ast.Attribute) and node.attr not in attrs:
            return False
        if isinstance(node, ast.FunctionDef) and node.decorator_list:
            return False
        if isinstance(node, ast.Call):
            if isinstance(node.func, ast.Name) and node.func.id in names:
                continue
            if not isinstance(node.func, ast.Attribute):
                return False
    return True


def equal(out, expected):
    """在隔离解释器内逐层检查，不能让 False 冒充 0。"""
    if type(out) is not type(expected):
        return False
    if isinstance(out, dict):
        return out.keys() == expected.keys() and all(
            equal(out[k], v) for k, v in expected.items()
        )
    if isinstance(out, list):
        return len(out) == len(expected) and all(
            equal(a, b) for a, b in zip(out, expected)
        )
    return out == expected


DRIVER = (
    inspect.getsource(equal)
    + """
import json
import sys
import resource

resource.setrlimit(resource.RLIMIT_CPU, (2, 3))
resource.setrlimit(resource.RLIMIT_FSIZE, (0, 0))
source, cases = json.load(sys.stdin)
results = []
for value, expected in cases:
    scope = {}
    try:
        exec(source, scope)
        results.append(equal(scope['solve'](value), expected))
    except Exception:
        results.append(False)
print(json.dumps(results))
"""
)


def isolated(cases, src):
    cmd = [
        "docker",
        "run",
        "--pull=never",
        "-i",
        "--rm",
        "--network",
        "none",
        "--read-only",
        "--cap-drop",
        "ALL",
        "--pids-limit",
        "16",
        "--user",
        "65534:65534",
        "--memory",
        "96m",
        "--memory-swap",
        "96m",
        "--cpus",
        "1",
        "--security-opt",
        "no-new-privileges",
        IMAGE,
        "python",
        "-I",
        "-S",
        "-B",
        "-c",
        DRIVER,
    ]
    proc = subprocess.run(
        cmd,
        input=json.dumps([src, cases]).encode(),
        capture_output=True,
        timeout=20,
        check=True,
    )
    tests = json.loads(proc.stdout)
    if (
        not isinstance(tests, list)
        or len(tests) != len(cases)
        or any(type(t) is not bool for t in tests)
    ):
        raise ValueError("无效的容器响应")
    return tests


def evaluate(row, cases, approved):
    src = extract(row["text"])
    out = {"tests": [False] * len(cases), "sha": sha(src or "")}
    if row["event"] != "done" or row["code"] != "ok":
        return {**out, "status": "unfinished"}
    if not src:
        return {**out, "status": "missing"}
    if sha(src) != approved:
        return {**out, "status": "unreviewed"}
    if not allowed(src):
        return {**out, "status": "rejected"}
    try:
        passed = isolated(cases, src)
    except (subprocess.SubprocessError, OSError, ValueError) as exc:
        return {**out, "status": type(exc).__name__}
    return {**out, "tests": passed, "status": "ran"}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("capture", type=Path)
    parser.add_argument("out", type=Path)
    parser.add_argument("--review", type=Path, default=REVIEW)
    args = parser.parse_args()
    src = BENCH / "code.json"
    answers = load(args.capture)
    if answers["mode"] != "code" or answers["questions"] != sha(src):
        raise ValueError("代码题版本不匹配")
    reviews = load(args.review)
    rows = {}
    for spec, row in zip(load(src), answers["rows"], strict=True):
        key = spec["key"] + ".1"
        if row["key"] != key or row["prompt"] != spec["prompts"][0]:
            raise ValueError("题目和回答不匹配")
        rows[key] = evaluate(row, spec["cases"], reviews.get(key))
        print(key, rows[key]["status"], sum(rows[key]["tests"]), flush=True)
    save(
        args.out,
        {
            "rows": rows,
            "at": now(),
            "image": IMAGE,
            "capture": sha(args.capture),
            "review": sha(args.review),
        },
    )


if __name__ == "__main__":
    main()
