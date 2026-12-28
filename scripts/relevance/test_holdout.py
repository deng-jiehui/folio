"""正文去重、隐藏版本和失败分母的回归用例。"""

import unittest

import holdout


class BlindTests(unittest.TestCase):
    def setUp(self):
        self.row = {
            "key": "H01",
            "text": "没有额外说明",
            "code": "ok",
            "event": "done",
            "mode": "chat",
            "timings": {"model_ms": 853},
        }
        self.mark = {"facts": "++", "issue": "ok", "why": "说明了两个要点。"}

    def test_output_does_not_show_timing_or_profile(self):
        other = self.row | {"text": "另一个回答"}
        record = {"old": [self.row], "release": [other]}
        original = holdout.anonymous(record)
        self.assertEqual(original, holdout.anonymous(dict(reversed(record.items()))))
        self.assertEqual(len(original["H01"]), 2)
        self.assertNotIn("release", str(original))
        self.assertNotIn("model_ms", str(original))

    def test_deduplicate_identical_prose_but_keep_errors_separate(self):
        same = self.row | {"timings": {}}
        self.assertEqual(holdout.uid(self.row), holdout.uid(same))
        other = self.row | {"event": "error", "code": "incomplete"}
        both = holdout.anonymous({"a": [self.row], "b": [same], "c": [other]})
        self.assertEqual(len(both["H01"]), 2)
        ratings = {uid: self.mark for uid in both["H01"]}
        report = holdout.summary(
            [self.row, other | {"key": "H02"}],
            {
                **ratings,
                holdout.uid(other | {"key": "H02"}): self.mark,
            },
        )
        self.assertEqual(report["passed"], 1)
        self.assertEqual(report["n"], 2)

    def test_non_answers_and_ungraded_items_cannot_pass(self):
        token = holdout.uid(self.row)
        for missing in ({}, {token: self.mark | {"why": ""}}, {token: {"facts": "++"}}):
            with self.assertRaises(ValueError):
                holdout.summary([self.row], missing)
        miss = self.mark | {"issue": "false"}
        self.assertEqual(holdout.summary([self.row], {token: miss})["passed"], 0)


class ProfileTests(unittest.TestCase):
    def test_main_and_extra_need_same_binary_and_model(self):
        source = {"binary": "aaa", "model": "x"}
        holdout.same_profile(source, source)
        for key in ["binary", "model"]:
            with self.assertRaises(ValueError):
                holdout.same_profile(source, source | {key: "z"})
        with self.assertRaises(ValueError):
            holdout.same_profile({}, {})
