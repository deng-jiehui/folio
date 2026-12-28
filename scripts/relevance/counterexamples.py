"""用固定的最小输入复现常见误判。只执行此文件内的常量，不执行模型文本。"""

import argparse
import os
import sqlite3
from pathlib import Path

from compare import OUT, ROOT, load, save, sha
from proofs import LIMITS, run
from sandbox import IMAGE
from scores import require

# 两个数字依次表示文件 1 与标准输出中的行数。所有文件均在临时内存盘。
SHELL = r"""
set -eu
cd /tmp
printf 'name a y 15\nname a y 3\n' > data.txt
sort -k4,4n -r data.txt | awk '{print $4}'
sort -k4,4nr data.txt | awk '{print $4}'
(exec 2>1; echo err >&2) > captured
wc -l < 1
wc -l < captured
: > 1
(exec 2>&1; echo err >&2) > captured
wc -l < 1
wc -l < captured
"""


def sql():
    db = sqlite3.connect(":memory:")
    try:
        salary = "WITH e(s) AS (VALUES(7),(7)) "
        join = (
            "WITH l(i) AS (VALUES(1),(2),(3)), r(i,d) AS (VALUES(1,2020),(2,2026)) "
            "SELECT l.i FROM l LEFT JOIN r ON l.i=r.i "
        )
        queries = {
            "offset": salary
            + "SELECT DISTINCT s FROM e ORDER BY s DESC LIMIT 1 OFFSET 1",
            "max": salary + "SELECT MAX(s) FROM e WHERE s < (SELECT MAX(s) FROM e)",
            "join_on": join + "AND r.d>=2024 ORDER BY l.i",
            "where_or_null": join + "WHERE r.d>=2024 OR r.d IS NULL ORDER BY l.i",
        }
        return {k: [list(row) for row in db.execute(q)] for k, q in queries.items()}
    finally:
        db.close()


def check_shell(rows):
    require(
        rows
        == {
            "literal": ["1", "0"],
            "descriptor": ["0", "1"],
            "reverse_key": ["15", "3"],
            "reverse_global": ["3", "15"],
        },
        "重定向或排序的反例不成立",
    )


# 固定输入分别检查持久重定向、通配符预展开、深度选项和隐藏文件。
COMMANDS = r"""
set -eu
cd /tmp
(2>&1; echo err >&2) > separate 2> errors
(exec 2>&1; echo err >&2) > persistent 2> errors
wc -l < separate
wc -l < persistent
mkdir nested
printf 'foo\n' > nested/keep.php
printf 'foo\n' > nested/other.php
: > './--include=keep.php'
grep -rl foo --include=*.php . | wc -l
grep -rl foo --include='*.php' . | wc -l
status=0
du -sd1 . >/dev/null 2>&1 || status=$?
printf '%d\n' "$status"
: > .hidden-file
printf '%s\n' */ .* | grep -cxF '.hidden-file'
"""


def shell(script):
    return run(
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
        stdin=script,
    ).splitlines()


def check_commands():
    values = list(map(int, shell(COMMANDS)))
    require(len(values) == 6, "命令输出行数有误")
    help_text = run(["docker", "cp", "--help"])
    return {
        "redirect_lines": values[:2],
        "matched_files": values[2:4],
        "summary_conflict": values[4],
        "hidden_file": values[5],
        "copy_destination_required": "CONTAINER:SRC_PATH DEST_PATH" in help_text,
    }


def verify_commands(record):
    require(record["redirect_lines"] == [0, 1], "持久重定向的差别不符")
    require(record["matched_files"] == [1, 2], "文件模式引用的差别不符")
    require(record["summary_conflict"] == 1, "未观察到 du 选项冲突")
    require(record["hidden_file"] == 1, "通配符未命中隐藏文件")
    require(record["copy_destination_required"] is True, "未确认复制需要目标")


def capture():
    lines = shell(SHELL)
    rows = {
        "reverse_global": lines[:2],
        "reverse_key": lines[2:4],
        "literal": lines[4:6],
        "descriptor": lines[6:],
    }
    check_shell(rows)
    return {"image": IMAGE, "shell": rows, "sql": sql()}


def verify(record):
    require(record["image"] == IMAGE, "命令验证镜像不同")
    check_shell(record["shell"])
    require(record["sql"] == sql(), "内存表查询与记录不同")


GO_SOURCE = ROOT / "scripts/relevance/observations/main.go"
EXTRA = r"""
set -eu
cd /tmp
printf 'a.b\nza.b\naxb\n' > data.log
grep -nF 'a.b' data.log
grep -nFx 'a.b' data.log
"""


def verify_extra(result):
    require(result["go"] == ["3", "6 2", "blocked", "9 true", "0 false"], "Go 观察不符")
    require(result["grep"] == ["1:a.b", "2:za.b", "1:a.b"], "整行固定串匹配不符")


def extra_observations(path):
    scope = {"program": sha(GO_SOURCE), "shell": sha(EXTRA), "image": IMAGE}
    if path:
        require(not path.exists(), "保留已有观察记录")
        result = {
            "go": run(
                ["go", "run", "-buildvcs=false", str(GO_SOURCE)],
                env={
                    **os.environ,
                    "GOPROXY": "off",
                    "GOWORK": "off",
                    "CGO_ENABLED": "0",
                },
            ).splitlines(),
            "grep": shell(EXTRA),
        }
        verify_extra(result)
        save(path, {"inputs": scope, "results": result})
    previous = load(path or OUT / "extra-observations.json")
    require(previous["inputs"] == scope, "补充题探针发生变化")
    verify_extra(previous["results"])
    print("补充题的参数求值、字节与码点、通道和整行匹配观测一致")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--commands", action="store_true")
    mode.add_argument("--extra", action="store_true")
    args = parser.parse_args()
    if args.extra:
        extra_observations(args.output)
        return
    if args.commands:
        if args.output:
            save(args.output, {"image": IMAGE, "commands": check_commands()})
        data = load(args.output or OUT / "commands.json")
        require(data["image"] == IMAGE, "命令验证镜像不同")
        verify_commands(data["commands"])
        print("重定向、通配符、目录统计和复制语法验证通过")
        return
    if args.output:
        save(args.output, capture())
    verify(load(args.output or OUT / "counterexamples.json"))
    print("重定向、排序与 SQL 边界验证通过")


if __name__ == "__main__":
    main()
