"""检查证据与固定样本的绑定，拒绝名次重复或测错版本。"""

import unittest

from checks import intersection, verify_trial
from compare import sha


class ReportChecks(unittest.TestCase):
    def test_ann_candidates_must_be_distinct_and_in_range(self):
        self.assertEqual(intersection([2, 3], [3, 8, 2], 10, 2), 0.5)
        for expected, observed in [
            ([2, 2], [1, 3]),
            ([2, 3], [2, 2]),
            ([2, 3], [1, 10]),
            ([-1, 3], [1, 2]),
        ]:
            with self.assertRaises(ValueError):
                intersection(expected, observed, 10, 2)

    def test_timing_is_bound_to_the_ordered_page(self):
        run = {
            "first": 8.3,
            "repeat": 2.4,
            "page": sha("a,b"),
            "second_page": sha("a,b"),
            "equal": True,
        }
        self.assertTrue(verify_trial(run, ["a", "b"]))
        self.assertFalse(verify_trial(run, ["b", "a"]))
        for changed in ({"equal": False}, {"first": -1}, {"repeat": float("inf")}):
            with self.assertRaises(ValueError):
                verify_trial(run | changed, ["a", "b"])

    def test_run_summary_includes_failures_and_checks_timer(self):
        from checks import describe_batch

        row = {"event": "failure", "code": "ValueError", "timings": {}}
        data = {
            "at": "2026-12-27T00:00:00+00:00",
            "end": "2026-12-27T00:00:01+00:00",
            "mode": "facts",
            "rows": [row],
        }
        summary = describe_batch({"facts": data})
        self.assertEqual(summary["slots"], 1)
        self.assertEqual(summary["status"], {"failure/ValueError": 1})
        self.assertEqual(summary["calls"], 0)
        with self.assertRaises(ValueError):
            describe_batch({"example": data})
        with self.assertRaises(ValueError):
            describe_batch({"facts": data | {"end": "2025-01-01T00:00:00+00:00"}})


class GenerationTests(unittest.TestCase):
    @staticmethod
    def controls():
        return {
            arm: {
                "api": binary * 64,
                "index": "d" * 64,
                "origin_sha": "f" * 64,
                "mode": "chat",
                "model": "gpt-6.1-terra",
                "transport": "https",
                "workers": 6,
                "timeout": 25,
            }
            for arm, binary in [("control", "a"), ("after", "b")]
        }

    def test_require_distinct_arms(self):
        from checks import generation_controls

        runs = self.controls()
        self.assertEqual(generation_controls(runs), "gpt-6.1-terra")
        runs["after"]["api"] = runs["control"]["api"]
        self.assertRaises(ValueError, generation_controls, runs)
        del runs["control"]
        self.assertRaises(ValueError, generation_controls, runs)

    def test_reject_provider_or_index_changes(self):
        from checks import generation_controls

        for field, val in (
            ("model", "other"),
            ("transport", "local"),
            ("origin_sha", "c" * 64),
            ("mode", "extract"),
            ("index", "a" * 64),
            ("api", "bogus"),
        ):
            runs = self.controls()
            runs["after"][field] = val
            self.assertRaises(ValueError, generation_controls, runs)

    def test_concurrency_and_timeout(self):
        from checks import generation_controls

        for count in [0, 5, 41]:
            runs = self.controls()
            runs["after"]["workers"] = count
            self.assertRaises(ValueError, generation_controls, runs)
        runs = self.controls()
        runs["after"]["timeout"] = 1
        self.assertRaises(ValueError, generation_controls, runs)
