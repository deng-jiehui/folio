"""辅助评测标准库函数。只读原判分，独立复核后在同一受限容器中运行原文。"""

import argparse
import ast
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "assessment"))

import sandbox
from compare import BENCH, OUT, QUESTIONS, load, save, sha
from scores import require

GROUPS = ("modern", "medium", "reason", "basic")
IMPORTS = {
    "typing": {"Any", "Dict", "List", "Optional", "Set", "Tuple", "Union"},
    "collections": {"Counter"},
}
NAMES = {
    "Counter",
    "TypeError",
    "ValueError",
    "isinstance",
    "len",
    "float",
    "int",
    "list",
    "sorted",
    "dict",
    "set",
    "sum",
    "str",
    "tuple",
}
METHODS = {
    "add",
    "append",
    "copy",
    "count",
    "get",
    "items",
    "join",
    "keys",
    "sort",
    "split",
    "strip",
    "update",
    "values",
}
SYNTAX = (
    ast.Module,
    ast.FunctionDef,
    ast.Lambda,
    ast.arguments,
    ast.arg,
    ast.Return,
    ast.If,
    ast.IfExp,
    ast.Assign,
    ast.AugAssign,
    ast.AnnAssign,
    ast.For,
    ast.Continue,
    ast.Break,
    ast.Try,
    ast.ExceptHandler,
    ast.Raise,
    ast.Expr,
    ast.ImportFrom,
    ast.alias,
    ast.Constant,
    ast.FormattedValue,
    ast.JoinedStr,
    ast.Dict,
    ast.List,
    ast.Tuple,
    ast.ListComp,
    ast.DictComp,
    ast.GeneratorExp,
    ast.comprehension,
    ast.Slice,
    ast.UnaryOp,
    ast.BinOp,
    ast.BoolOp,
    ast.Compare,
    ast.operator,
    ast.boolop,
    ast.unaryop,
    ast.cmpop,
    ast.Attribute,
    ast.Name,
    ast.Load,
    ast.Store,
    ast.Subscript,
    ast.Call,
    ast.keyword,
)


def allowed_node(node):
    if not isinstance(node, SYNTAX):
        return False
    if isinstance(node, ast.ImportFrom):
        return (
            not node.level
            and node.module in IMPORTS
            and all(not a.asname and a.name in IMPORTS[node.module] for a in node.names)
        )
    if isinstance(node, ast.Name):
        return not node.id.startswith("_")
    if isinstance(node, ast.Attribute):
        return node.attr in METHODS and isinstance(node.ctx, ast.Load)
    if isinstance(node, ast.FunctionDef):
        args = node.args
        return (
            node.name.isidentifier()
            and not node.name.startswith("_")
            and not node.decorator_list
            and not getattr(node, "type_params", [])
            and len(args.args) == 1
            and not any(
                (
                    args.defaults,
                    args.kwonlyargs,
                    args.vararg,
                    args.kwarg,
                    args.posonlyargs,
                )
            )
        )
    if isinstance(node, ast.Call):
        if isinstance(node.func, ast.Name):
            return node.func.id in NAMES
        return isinstance(node.func, ast.Attribute) and node.func.attr in METHODS
    if isinstance(node, ast.Return):
        return node.value is not None
    return True


def suitable(src):
    """限制为一个独立函数及可枚举的标准库类型、计数器和常见集合操作。"""
    if not src or len(src) > 8192:
        return False
    try:
        unit = ast.parse(src)
    except (SyntaxError, ValueError, RecursionError):
        return False
    if not unit.body or not all(isinstance(n, ast.ImportFrom) for n in unit.body[:-1]):
        return False
    fn = unit.body[-1]
    return (
        isinstance(fn, ast.FunctionDef)
        and fn.name == "solve"
        and all(allowed_node(node) for node in ast.walk(unit))
    )


def permitted(src, initial, reviewed):
    return bool(src) and sha(src) == initial == reviewed and suitable(src)


def inspect_batch(group, *, execute=False, proof_root=OUT, book_root=QUESTIONS):
    """复用已完成的原始用例。只为再次完整审核且已登记的函数增加一份结果。"""
    path = proof_root / group
    code = path / "code.json"
    primary = path / "execution.json"
    book = book_root / group
    first = book / "reviewed.json"
    second = book / "function-review.json"
    scores = load(primary)
    data = load(code)
    recorded = load(second)
    items = load(BENCH / "code.json")
    require(
        data["questions"] == sha(BENCH / "code.json")
        and scores["image"] == sandbox.IMAGE
        and scores["capture"] == sha(code)
        and scores["review"] == sha(first),
        "原始函数、题目、镜像或首次审核表已变",
    )
    initial = load(first)
    target = path / "function-tests.json"
    if execute:
        require(not target.exists(), "保留原始辅助结果，不得覆盖")
    saved = None if execute else load(target)
    rows = {}
    extra = set()
    for item, row in zip(items, data["rows"], strict=True):
        key = item["key"] + ".1"
        src = sandbox.extract(row["text"])
        result = scores["rows"][key]
        cases = item["cases"]
        require(
            key == row["key"]
            and row["prompt"] == item["prompts"][0]
            and result["sha"] == sha(src or "")
            and len(cases) == 5,
            "函数原文或用例不匹配",
        )
        if key in recorded:
            require(
                result["status"] == "rejected"
                and row["event"] == "done"
                and row["code"] == "ok"
                and permitted(src, initial.get(key), recorded[key]),
                f"{key} 不满足单独审核或语法约束",
            )
            extra.add(key)
            tests = (
                sandbox.isolated(cases, src) if execute else saved["rows"][key]["tests"]
            )
            state = "supplement"
        else:
            state = "original" if result["status"] == "ran" else "unverified"
            tests = result["tests"]
        require(
            len(tests) == 5
            and all(type(t) is bool for t in tests)
            and (state != "unverified" or not any(tests)),
            "用例投票无效",
        )
        rows[key] = {"source": state, "tests": tests, "sha": result["sha"]}
    require(set(recorded) == extra and len(rows) == 12, "有多余或缺失的审核记录")
    summary = {
        "image": sandbox.IMAGE,
        "original": sha(primary),
        "second": sha(second),
        "rows": rows,
        "additional": len(extra),
        "ran": sum(r["source"] != "unverified" for r in rows.values()),
        "passed": sum(all(r["tests"]) for r in rows.values()),
        "cases": sum(sum(r["tests"]) for r in rows.values()),
    }
    if execute:
        save(target, summary)
    else:
        require(summary == saved, f"{group} 辅助结果不符")
    print(
        group,
        "补充运行",
        len(extra),
        "整题",
        summary["passed"],
        "用例",
        summary["cases"],
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["run", "verify"])
    parser.add_argument("group", choices=GROUPS, nargs="?")
    args = parser.parse_args()
    if args.action == "run" and not args.group:
        parser.error("运行需要显式指定已审核批次")
    for group in (args.group,) if args.group else GROUPS:
        inspect_batch(group, execute=args.action == "run")


if __name__ == "__main__":
    main()
