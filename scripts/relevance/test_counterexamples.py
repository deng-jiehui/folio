"""用固定输入确认示例的执行结果，不能只检查命令中有没有参数。"""

import unittest

import counterexamples


class CounterexampleTest(unittest.TestCase):
    def test_empty_result_and_one_null_are_distinct(self):
        rows = counterexamples.sql()
        self.assertEqual(rows["offset"], [])
        self.assertEqual(rows["max"], [[None]])
        self.assertEqual(rows["where_or_null"], [[2], [3]])
        self.assertEqual(rows["join_on"], [[1], [2], [3]])

    def test_both_mistakes_must_be_observable(self):
        rows = {
            "literal": ["1", "0"],
            "descriptor": ["0", "1"],
            "reverse_key": ["15", "3"],
            "reverse_global": ["3", "15"],
        }
        counterexamples.check_shell(rows)
        with self.assertRaises(ValueError):
            counterexamples.check_shell(rows | {"reverse_global": ["15", "3"]})
        with self.assertRaises(ValueError):
            counterexamples.check_shell(rows | {"literal": ["0", "1"]})


class CommandTests(unittest.TestCase):
    def test_examples_must_match_both_outcomes(self):
        values = {
            "go": ["3", "6 2", "blocked", "9 true", "0 false"],
            "grep": ["1:a.b", "2:za.b", "1:a.b"],
        }
        counterexamples.verify_extra(values)
        for field in ("go", "grep"):
            with self.subTest(field=field), self.assertRaises(ValueError):
                counterexamples.verify_extra(values | {field: values[field][1:]})

    def test_command_explanations_require_observed_differences(self):
        values = {
            "redirect_lines": [0, 1],
            "matched_files": [1, 2],
            "summary_conflict": 1,
            "hidden_file": 1,
            "copy_destination_required": True,
        }
        counterexamples.verify_commands(values)
        for name, bad in (
            ("redirect_lines", [1, 1]),
            ("matched_files", [2, 2]),
            ("summary_conflict", 0),
            ("hidden_file", 0),
            ("copy_destination_required", False),
        ):
            with self.subTest(name=name), self.assertRaises(ValueError):
                counterexamples.verify_commands(values | {name: bad})
