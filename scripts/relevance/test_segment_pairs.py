"""验证只换查询时不允许替换片段、位置和加权项。"""

import unittest

from segment_pairs import decide, review


class FixedPassagesTests(unittest.TestCase):
    def setUp(self):
        self.row = {
            "anchor": "L21",
            "digest": "a" * 64,
            "rank": 2,
            "title": -1.0,
            "body": -1.5,
            "weight": 0.1,
        }

    def test_only_scores_may_change(self):
        good = self.row | {"body": 2}
        self.assertEqual(decide([self.row], [good]), (None, good))
        for change in (
            {"rank": 1},
            {"anchor": "L4"},
            {"digest": "b" * 64},
            {"weight": 2},
        ):
            with self.assertRaises(ValueError):
                decide([self.row], [good | change])
        with self.assertRaises(ValueError):
            decide([self.row], [])

    def test_distinguish_no_hit_from_judged(self):
        sheet = {self.row["digest"]: {"supports": 1, "why": "给出必要操作。"}}
        self.assertEqual(review(None, sheet, {2}), (0, 0, 0))
        self.assertEqual(review(self.row, sheet, {1}), (1, 0, 1))
        self.assertEqual(review(self.row, sheet, {2}), (1, 1, 1))
        with self.assertRaises(ValueError):
            review(self.row, {}, set())
