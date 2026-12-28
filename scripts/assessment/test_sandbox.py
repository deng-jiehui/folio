"""校验隔离执行前的拒绝规则和判分方式。"""

import unittest

import sandbox


class SandboxTests(unittest.TestCase):
    def test_first_block_only(self):
        text = "前言\n```python\ndef solve(x): return x\n```\n```py\npass\n```"
        self.assertEqual(sandbox.extract(text), "def solve(x): return x\n")
        self.assertIsNone(sandbox.extract("```bash\necho 1\n```"))
        self.assertIsNone(sandbox.extract("```py\ndef solve(x):\n"))

    def test_no_side_effects_or_dynamic_access(self):
        for body in [
            "import os",
            "open('x')",
            "getattr(x, 'name')",
            "x.__class__",
            "from collections import defaultdict",
            "eval('1')",
        ]:
            self.assertFalse(sandbox.allowed("def solve(x): " + body))
        self.assertFalse(sandbox.allowed("print(1)\ndef solve(x): return x"))
        self.assertFalse(sandbox.allowed("def wrong(x): return x"))
        self.assertTrue(
            sandbox.allowed(
                "def solve(x):\n from collections import Counter\n return Counter(x)"
            )
        )

    def test_rejected_fails_all_examples_without_starting_docker(self):
        row = {
            "text": "```py\ndef solve(x): return x\n```",
            "event": "done",
            "code": "ok",
        }
        actual = sandbox.evaluate(row, [[1, 1], [2, 2]], "not-reviewed")
        self.assertEqual(actual["tests"], [False, False])
        self.assertEqual(actual["status"], "unreviewed")
        row["text"] = "没有代码"
        self.assertEqual(sandbox.evaluate(row, [], "")["status"], "missing")

    def test_strict_types_and_output_size(self):
        self.assertTrue(sandbox.equal({"a": [1]}, {"a": [1]}))
        self.assertFalse(sandbox.equal([False], [0]))
        self.assertFalse(sandbox.equal([1], [1, 2]))
        self.assertFalse(sandbox.equal((1,), [1]))
        self.assertFalse(sandbox.equal({1: 3}, {"1": 3}))
