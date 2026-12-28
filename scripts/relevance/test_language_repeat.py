"""同题重复时沿用相同判读，不能靠更换请求、筛选题目改变样本。"""

import contextlib
import io
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import language_pairs as study
import language_repeat as repeat
from holdout import uid


class RepeatTests(unittest.TestCase):
    def test_order_for_all_and_only_matched_questions(self):
        design = repeat.schedule()
        self.assertEqual(len(design), 88)
        self.assertEqual(len({study.fingerprint(v) for v in design}), 88)
        full = study.experiment()
        self.assertEqual(design, [q for q in reversed(full) if q in design])
        for a, b, n in repeat.CONDITIONS:
            left = {job["key"] for job in design if job["arm"] == a}
            right = {job["key"] for job in design if job["arm"] == b}
            self.assertEqual(left, right)
            self.assertEqual(len(left), n)

    def test_stability_does_not_count_the_same_intent_twice(self):
        a = {"A": 1, "B": 1, "C": 0}
        b = {"A": 1, "B": 0, "C": 0}
        result = repeat.compare([a, b], [b, b])
        self.assertEqual(result["first"]["loss"], 1)
        self.assertEqual(result["second"]["loss"], 0)
        self.assertEqual(result["mean"]["n"], 3)
        self.assertAlmostEqual(result["mean"]["delta"], -1 / 6)
        with self.assertRaises(ValueError):
            repeat.compare([a, b], [b, {"C": 0}])

    def test_replay_must_match_first_round_and_reuse_marks(self):
        meta = {
            "model": study.MODEL,
            "server": "fixed",
        }
        answer = {
            "choices": [{"message": {"content": "示例"}, "finish_reason": "stop"}]
        }
        with tempfile.TemporaryDirectory() as folder:
            p = Path(folder)
            with (
                patch.object(study, "profile", return_value=meta),
                patch.object(study, "request_model", return_value=answer) as model,
                contextlib.redirect_stdout(io.StringIO()),
            ):
                study.capture(p / "tmp1", p / "raw.json", None)
                study.capture(
                    p / "tmp2", p / "second.json", None, design=repeat.schedule()
                )
                self.assertEqual(model.call_count, 342)
            first, second = (study.load(p / f) for f in ("raw.json", "second.json"))
            marks = {
                uid(row): {"facts": "++", "issue": "ok", "why": "测试。"}
                for row in first["rows"]
            }
            self.assertEqual(repeat.fresh(second["rows"], marks), {})
            result = repeat.score(first, second, marks, {})
            self.assertEqual(result["identical"], 88)
            self.assertEqual(result["stable"], 88)
            with self.assertRaises(ValueError):
                repeat.score(first, second, marks, marks)
            with self.assertRaises(ValueError):
                repeat.score(
                    first, second | {"profile": meta | {"server": "new"}}, marks, {}
                )
            second["rows"][0]["request"] = "different"
            with self.assertRaises(ValueError):
                repeat.score(first, second, marks, {})
