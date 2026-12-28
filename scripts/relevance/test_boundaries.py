"""核对命令模板与 SQL 样例，区分拒绝运行和运行后答错。"""

import unittest

import boundaries


class BoundaryTest(unittest.TestCase):
    def test_static_source_does_not_run(self):
        self.assertEqual(
            boundaries.imports("from typing import List\nraise RuntimeError()\n"),
            ["typing"],
        )
        self.assertEqual(boundaries.imports("def solve(x): return x"), [])
        self.assertIsNone(boundaries.imports("def f("))

    def test_only_rejected_items_get_an_import_report(self):
        rows = [
            {"key": "one", "text": "```python\nfrom typing import List\n```"},
            {"key": "two", "text": "```python\nfrom collections import Counter\n```"},
        ]
        states = {"one": {"status": "rejected"}, "two": {"status": "ran"}}
        self.assertEqual(boundaries.excluded(rows, states), {"one": ["typing"]})

    def test_observed_values_required(self):
        values = {
            "docker": {
                "version": "28.0.0",
                "good": True,
                "bad": "Id",
            },
            "mysql": {
                "version": "8.4.0",
                "full_group_by": True,
                "ranked": ["6", "6"],
                "absent": ["NULL", "NULL"],
            },
        }
        boundaries.verify(values)
        for group, name, altered in [
            ("docker", "bad", ""),
            ("docker", "good", False),
            ("mysql", "ranked", ["6", "5"]),
            ("mysql", "absent", []),
        ]:
            with self.assertRaises(ValueError):
                boundaries.verify(values | {group: values[group] | {name: altered}})

    def test_tie_changes_input_order(self):
        examples = boundaries.ties()
        self.assertEqual(examples["expected"], ["z 5", "a 5"])
        self.assertEqual(examples["secondary"], ["a 5", "z 5"])
        self.assertEqual(examples["expected"], examples["stable"])
