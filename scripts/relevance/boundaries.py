"""用常量验证版本相关的细节。绝不把模型输出传给终端或数据库。"""

import argparse
import ast
import re
import subprocess
from pathlib import Path

from compare import BENCH, OUT, load, save
from local import now
from sandbox import extract
from scores import require

# 仅用内联常量，不打开业务表。两个查询先后展示没有额外排序、排序后限制一行的结果。
SQL = """
SELECT VERSION(), FIND_IN_SET('ONLY_FULL_GROUP_BY',@@session.sql_mode)>0;
WITH t(s) AS (SELECT 10 UNION ALL SELECT 10 UNION ALL SELECT 5 UNION ALL SELECT 6)
SELECT MAX(s) FROM t WHERE s < (SELECT MAX(s) FROM t);
WITH t(s) AS (SELECT 10 UNION ALL SELECT 10 UNION ALL SELECT 5 UNION ALL SELECT 6)
SELECT MAX(s) FROM t WHERE s < (SELECT MAX(s) FROM t) ORDER BY s DESC LIMIT 1;
WITH t(s) AS (SELECT 10 UNION ALL SELECT 10)
SELECT MAX(s) FROM t WHERE s < (SELECT MAX(s) FROM t);
WITH t(s) AS (SELECT 10 UNION ALL SELECT 10)
SELECT MAX(s) FROM t WHERE s < (SELECT MAX(s) FROM t) ORDER BY s DESC LIMIT 1;
"""


def imports(text):
    """只读语法树，列出顶层导入，解释部分答复为什么未进入执行阶段。"""
    try:
        tree = ast.parse(text)
    except (ValueError, SyntaxError, RecursionError):
        return None
    names = []
    for node in tree.body:
        if isinstance(node, ast.ImportFrom):
            names.append(node.module)
        elif isinstance(node, ast.Import):
            names.extend(n.name for n in node.names)
    return names


def excluded(rows, runs):
    result = {}
    for row in rows:
        if runs[row["key"]]["status"] == "rejected":
            result[row["key"]] = imports(extract(row["text"]) or "")
    return result


def ties():
    """取原 C8 同值输入，用两条独立写的排序键说明稳定排序的区别。"""
    task = next(k for k in load(BENCH / "code.json") if k["key"] == "C8")
    rows, expected = task["cases"][2]

    def number(row):
        return int(row.split()[1])

    return {
        "expected": expected,
        "stable": sorted(rows, key=number),
        "secondary": sorted(rows, key=lambda s: (number(s), s)),
    }


def docker(*args, stdin=None, check=True):
    return subprocess.run(
        ["docker", *args],
        capture_output=True,
        text=True,
        encoding="utf-8",
        input=stdin,
        check=check,
        timeout=20,
    )


def capture():
    at = now()
    client = docker("version", "--format", "{{.Client.Version}}").stdout.strip()
    args = ("image", "ls", "--filter", "reference=*python*", "--format")
    good = docker(*args, "{{.ID}}").stdout.splitlines()
    bad = docker(*args, "{{.Id}}", check=False)
    sql = docker(
        "exec",
        "-i",
        "xnsscale01-mysql-1",
        "sh",
        "-c",
        'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -uroot --batch --skip-column-names',
        stdin=SQL,
    ).stdout.splitlines()
    mysql, strict = sql[0].split("\t")
    return {
        "at": at,
        "docker": {
            "version": client,
            "good": bool(good) and all(re.fullmatch("[0-9a-f]{12}", v) for v in good),
            "bad": "Id" if bad.returncode and "field Id" in bad.stderr else "",
        },
        "mysql": {
            "version": mysql,
            "full_group_by": strict == "1",
            "ranked": sql[1:3],
            "absent": sql[3:],
        },
        "ties": ties(),
    }


def verify(values):
    cli, db = values["docker"], values["mysql"]
    require(cli["good"] is True and cli["bad"] == "Id", "镜像编号字段校验不符")
    require(
        db["full_group_by"] is True
        and db["ranked"] == ["6", "6"]
        and db["absent"] == ["NULL", "NULL"],
        "并列与空值验证不符",
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    if args.output:
        save(args.output, capture())
    data = load(args.output or OUT / "boundaries.json")
    verify(data)
    require(data["ties"] == ties(), "稳定排序相等键样例改变")
    print(data)


if __name__ == "__main__":
    main()
