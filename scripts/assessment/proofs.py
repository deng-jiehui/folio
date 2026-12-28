"""合成最小反例，隔离运行两段已经逐字检查的原问题代码。"""

import argparse
import json
import os
import re
import sqlite3
import subprocess
import sys
import tempfile
from collections import Counter
from pathlib import Path

from local import BENCH, PROOF, ROOT, load, now, save, sha

IMAGE = "sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e"
LIMITS = [
    "--pull=never",
    "--network",
    "none",
    "--read-only",
    "--cap-drop",
    "ALL",
    "--user",
    "65534:65534",
    "--pids-limit",
    "32",
    "--security-opt",
    "no-new-privileges",
    "--memory",
    "96m",
    "--cpus",
    "1",
]
LINUX = r"""
set -eu
export LC_ALL=C
cd /tmp
mkdir -p sub/deep .hidden
printf 'match\n' > one.php
printf 'match\n' > sub/two.php
printf 'top_level='
grep -rl match ./*.php | wc -l
printf 'recursive='
grep -rl --include='*.php' match . | wc -l
printf 'single_quoted_double_star='
grep -l match '**/*.php' 2>/dev/null | wc -l
printf 'numeric_sort='
printf 'a 300\nb 40\n' | sort -k2 -n | awk '{print $2}' | paste -sd,
printf 'du_conflict='
if du -sh --max-depth=1 . >/dev/null 2>&1; then echo accepted; else echo rejected; fi
printf 'du_dot_hidden='
du -d 1 . | grep -cF './.hidden'
printf 'du_star_hidden='
du -d 1 ./* | grep -cF './.hidden' || :
printf 'du_star_grandchild='
du -d 1 ./* | grep -cF './sub/deep'
printf 'stderr_to_stdout='
(exec 2>&1; bash -c 'echo child >&2')
printf 'stderr_to_null_bytes='
(exec 2>&1; bash -c 'echo ignored >&2' 2>/dev/null) | wc -c
printf 'grep_no_match_bytes='
echo test | grep not_found 2>&1 | wc -c
printf 'earlier_duplication='
(exec 2>&1 >file; echo err >&2; echo out)
printf 'remaining_in_file='
cat file
"""


def run(cmd, *, stdin=None, check=True, env=None, directory=ROOT):
    # Windows 文本模式会在 LF 前追加 CR，使容器里的 Bash 误解析行尾。
    data = stdin.encode("utf-8") if stdin is not None else None
    proc = subprocess.run(
        cmd,
        input=data,
        capture_output=True,
        cwd=directory,
        env=env,
        timeout=100,
        check=check,
    )
    if check:
        return proc.stdout.decode("utf-8", errors="replace").strip()
    return proc


def python_cases():
    c = Counter([None, 1, None, "n"])
    old = {"u": {"a": 1}}
    new = {"u": {"b": 2}}
    return {
        "count_none": c[None],
        "count_str": c["n"],
        "sum_rows": sum([[1], [], [2]], []),  # noqa: RUF017 复核原回答中的列表加法
        "shallow_union": old | new,
        "update_return": old.copy().update(new),
    }


def sql_cases():
    # 本地内存库，只读常量查询，避免触及真实帖子。
    db = sqlite3.connect(":memory:")
    try:
        left = (
            "WITH l(i) AS (VALUES(1),(2),(3)), "
            "r(i,d) AS (VALUES(1,2020),(2,2026)) "
            "SELECT l.i FROM l LEFT JOIN r ON l.i=r.i "
        )
        tests = {
            "date_on": left + "AND r.d>=2024 ORDER BY l.i",
            "date_where_or_null": left + "WHERE r.d>=2024 OR r.d IS NULL ORDER BY l.i",
            "one_salary_rank_two": "WITH e(s) AS (VALUES(7),(7)) SELECT "
            "DISTINCT s FROM (SELECT s,DENSE_RANK() OVER(ORDER BY s DESC) "
            "AS n FROM e) WHERE n=2",
            "one_salary_null": "WITH e(s) AS (VALUES(7),(7)) SELECT MAX(s) "
            "FROM e WHERE s < (SELECT MAX(s) FROM e)",
            "one_value_not_all_null": "WITH t(v) AS (VALUES(1),(NULL)) "
            "SELECT COUNT(*)=COUNT(v), COUNT(v)=0 FROM t WHERE v IS NOT NULL",
            "sorted_groups": "WITH t(ts,k) AS (VALUES(1,20),(1,30),(2,50)) "
            "SELECT ts,COUNT(*) FROM t GROUP BY ts HAVING COUNT(*)>1 "
            "ORDER BY COUNT(*) DESC",
        }
        return {k: [list(row) for row in db.execute(q)] for k, q in tests.items()}
    finally:
        db.close()


def reviewed(row, *, review=BENCH / "reviewed.json"):
    match = re.search(r"^```go\n(.*?)^```", row["text"], re.MULTILINE | re.DOTALL)
    if not match or sha(match[1]) != load(review)[row["key"]]:
        raise ValueError("只允许两份已复核的示例")
    return match[1]


def example(row, folder, *, review=BENCH / "reviewed.json"):
    # 只编译经复核的原样程序，运行阶段只挂载生成的单个可执行文件。
    source = reviewed(row, review=review)
    unit = folder / (row["key"] + ".go")
    unit.write_text(source, encoding="utf-8", newline="\n")
    binary = folder / row["key"]
    env = {
        **os.environ,
        "CGO_ENABLED": "0",
        "GOOS": "linux",
        "GOARCH": "amd64",
        "GOPROXY": "off",
        "GOFLAGS": "",
        "GOWORK": "off",
    }
    run(
        ["go", "build", "-buildvcs=false", "-trimpath", "-o", str(binary), str(unit)],
        env=env,
    )
    mount = f"type=bind,source={binary},target=/sample,readonly"
    result = run(["docker", "run", "--rm", *LIMITS, "--mount", mount, IMAGE, "/sample"])
    return {"key": row["key"], "sha": sha(source), "stdout": result}


def git_cases(folder):
    # 两个新建的本地仓库，禁止网络协议、外部钩子和用户配置，不接触项目分支。
    env = {
        **os.environ,
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_ALLOW_PROTOCOL": "file",
        "GIT_TERMINAL_PROMPT": "0",
        "LANG": "C",
        "LC_ALL": "C",
    }
    for name in (
        "GIT_DIR",
        "GIT_WORK_TREE",
        "GIT_INDEX_FILE",
        "GIT_COMMON_DIR",
        "GIT_OBJECT_DIRECTORY",
        "GIT_CONFIG_COUNT",
    ):
        env.pop(name, None)

    def git(*args, check=True):
        cmd = [
            "git",
            "-c",
            "core.hooksPath=.git/no-hooks",
            "-c",
            "user.email=test@example.invalid",
            "-c",
            "user.name=experiment",
            *args,
        ]
        return run(cmd, directory=folder, check=check, env=env)

    git("init", "-q", "-b", "main", "local")
    folder = folder / "local"
    git("commit", "--allow-empty", "-qm", "one")
    file = folder / "sample.txt"
    file.write_bytes(b"staged\n")
    git("add", "sample.txt")
    git("commit", "-qm", "two")
    git("clone", "-q", "--local", "--bare", ".", "../peer.git")
    git("remote", "add", "origin", "../peer.git")
    git("fetch", "-q", "origin")
    git("switch", "-q", "-c", "feature/login")
    git("branch", "-u", "origin/main")
    result = git("-c", "push.default=simple", "push", "--dry-run", check=False)
    remote = git("--git-dir=../peer.git", "rev-parse", "main")
    git("reset", "--soft", "HEAD~1")
    file.write_bytes(b"worktree\n")
    staged = git("diff", "--cached")
    unstaged = git("diff")
    return {
        "upstream": git("rev-parse", "--abbrev-ref", "@{u}"),
        "simple_refused_different_name": result.returncode != 0
        and b"does not match" in result.stderr,
        "soft_preserved_remote": git("--git-dir=../peer.git", "rev-parse", "main")
        == remote,
        "staged_old_text": "+staged" in staged and "worktree" not in staged,
        "worktree_compared_to_index": "-staged" in unstaged and "+worktree" in unstaged,
    }


def docker_cases(folder):
    # 只清理由本函数创建、从未挂载用户目录且已退出的临时验证容器。
    cid = run(["docker", "create", *LIMITS, IMAGE, "/bin/true"])
    if not re.fullmatch("[0-9a-f]{64}", cid):
        raise ValueError("测试容器 ID 无效")
    try:
        state = run(["docker", "inspect", "--format", "{{.State.Status}}", cid])
        run(["docker", "start", "-a", cid])
        stopped = run(["docker", "inspect", "--format", "{{.State.Status}}", cid])
        copied = folder / "version.txt"
        run(["docker", "cp", cid + ":/etc/debian_version", str(copied)])
        marker = copied.read_text().strip()
    finally:
        run(["docker", "container", "rm", cid])
    arg = "debian:bookworm-20261123-slim"
    formatting = run(["docker", "images", "--format", "{{.Labels}}", arg], check=False)
    return {
        "state_after_id_allocated": state,
        "state_when_copying": stopped,
        "copied_debian_version": marker,
        "labels_exit": formatting.returncode,
        "publish_all_in_help": "--publish-all" in run(["docker", "run", "--help"]),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    args = parser.parse_args()
    rows = load(PROOF / "example.json")["rows"]
    with tempfile.TemporaryDirectory(dir=ROOT / "tmp", prefix="xns-probe-") as tmp:
        folder = Path(tmp)
        data = {
            "at": now(),
            "image": IMAGE,
            "python": sys.version.split()[0],
            "go": run(["go", "version"]),
            "git": run(["git", "--version"]),
            "sqlite": sqlite3.sqlite_version,
            "python_cases": python_cases(),
            "sql_cases": sql_cases(),
            "go_cases": json.loads(
                run(["go", "run", "-buildvcs=false", "./scripts/assessment/probes"])
            ),
            "shell_cases": run(
                [
                    "docker",
                    "run",
                    "--rm",
                    "-i",
                    *LIMITS,
                    "--tmpfs",
                    "/tmp:rw,noexec,nosuid,size=8m",
                    IMAGE,
                    "bash",
                    "-s",
                ],
                stdin=LINUX,
            ).splitlines(),
            "git_cases": git_cases(folder),
            "docker_cases": docker_cases(folder),
            "examples": [example(r, folder) for r in rows[1:]],
        }
    save(args.out, data)
    print(json.dumps(data, indent=2, ensure_ascii=False))


if __name__ == "__main__":
    main()
