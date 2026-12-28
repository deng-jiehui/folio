"""检查等义问题搜索的配对和判读边界。"""

import unittest

from language_search import extra, grade_pool, item, queries


class PairedSearchTests(unittest.TestCase):
    def test_fixed_queries(self):
        plan = queries()
        self.assertEqual(len(plan), 30)
        self.assertEqual(len({q for row in plan.values() for q in row.values()}), 120)
        row = plan["G3"]
        self.assertEqual(row["domain"].split("\n", 1)[1], row["short"])
        self.assertIn("Go", row["domain"])
        self.assertIn("7", row["zh_none"])
        self.assertIn("7", row["en_none"])

    def test_keep_stored_grades(self):
        ref = {"grades": {"a": 2, "b": 1}, "target": "a"}
        pages = {"c": ["b", "f", "g", "a", "d", "j"], "e": ["d", "b"]}
        ids = extra("test", ref, pages)
        self.assertCountEqual(ids, ["f", "g", "d"])
        row = {"ids": ids, "grades": [1, 1, 0], "note": "示例"}
        grades = grade_pool(ref, ids, row)
        self.assertEqual(len(grades), 5)
        self.assertEqual(grades["a"], 2)
        self.assertNotIn("d", ref["grades"])
        for change in (
            {"ids": ids[::-1]},
            {"grades": [True, 1, 0]},
            {"grades": [2]},
            {"grades": [0, 1, None]},
            {"note": ""},
        ):
            with self.assertRaises(ValueError):
                grade_pool(ref, ids, row | change)

    def test_direct_and_original_are_separate(self):
        result = item(
            ["x", "b", "c", "d", "e", "a"],
            {"x": 2, "b": 1, "c": 0, "d": 0, "e": 0, "a": 2},
            "a",
        )
        self.assertEqual(result["direct"], 1)
        self.assertEqual(result["hit"], 1)
        self.assertEqual(result["origin5"], 0)
        self.assertEqual(result["origin20"], 1)
        self.assertAlmostEqual(result["precision"], 0.4)
        with self.assertRaises(ValueError):
            item(["x", "x"], {"x": 2}, "x")
