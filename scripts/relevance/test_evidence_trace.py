"""核对归档段落的筛选门槛及分母。"""

import unittest

from evidence_trace import explain


class TraceTests(unittest.TestCase):
    def setUp(self):
        self.item = {
            "rank": 1,
            "anchor": "L10",
            "digest": "e" * 64,
            "weight": 0.3,
            "title": 1.0,
            "body": 2.0,
        }

    def test_where_the_last_candidate_is_lost(self):
        for change, reason in (
            ({"title": -4}, "title"),
            ({"body": -1}, "body"),
            ({"weight": -2}, "combined"),
            ({}, "selected"),
        ):
            status, chosen = explain("", [self.item | change])
            self.assertEqual(status, reason)
            self.assertEqual(chosen is not None, reason == "selected")
        self.assertEqual(explain("format", []), ("format", None))
        self.assertEqual(explain("", []), ("no_excerpt", None))

    def test_best_candidate_must_clear_all_thresholds(self):
        bad = self.item | {"rank": 2, "title": 22.0, "body": -0.1}
        tied = self.item | {"rank": 3}
        self.assertEqual(explain("", [bad, self.item, tied])[1], self.item)
        for change in (
            {"rank": 0},
            {"rank": 7},
            {"body": float("nan")},
            {"digest": "bad"},
        ):
            with self.assertRaises(ValueError):
                explain("", [self.item | change])


class AblationTests(unittest.TestCase):
    def test_identical_text_can_have_different_quotes(self):
        from evidence_trace import ablation

        row = {
            "key": "a",
            "event": "done",
            "mode": "chat",
            "code": "ok",
            "prompt": "问题",
            "text": "同文",
            "sources": [],
        }
        mark = {"facts": "++", "issue": "ok"}
        left = {"a": (row, mark), "b": (row | {"key": "b"}, mark)}
        right = {
            "a": (row | {"sources": [1]}, mark),
            "b": (row | {"key": "b", "text": "有误"}, mark | {"issue": "false"}),
        }
        summary = ablation(left, right)
        self.assertEqual(summary["cited"]["identical"], 1)
        self.assertEqual(summary["uncited"]["lost"], ["b"])
        self.assertEqual(summary["uncited"]["before"], 1)
        with self.assertRaises(ValueError):
            ablation(left, {"a": right["a"]})
        with self.assertRaises(ValueError):
            ablation(left, right | {"a": (row | {"prompt": "改题"}, mark)})
