"""有错误或排序不匹配时不能把请求从分母中去掉。"""

import unittest

from load_quality import judge, summarize


class LoadQualityTests(unittest.TestCase):
    @staticmethod
    def fixture():
        return {
            "forms": {
                "lexical": {"zh": ["a", "b"]},
                "after": {"zh": ["b", "c"]},
            },
            "grades": {"a": 0, "b": 1, "c": 2},
        }

    def test_unseen_cannot_be_counted_as_a_miss(self):
        with self.assertRaises(ValueError):
            judge(self.fixture(), "zh", ["d"])
        with self.assertRaises(ValueError):
            judge(self.fixture(), "zh", ["b", "b"])

    def test_keep_errors_and_exact_page_types(self):
        plans = [("a", "zh", "问一"), ("b", "zh", "问二"), ("a", "mix", "问三")]
        packet = {
            "seconds": 2,
            "rows": [
                {"key": "a", "lang": "zh", "ids": ["b", "c"], "ms": 140},
                {"key": "b", "lang": "zh", "ids": ["a", "b"], "ms": 45},
                {"key": "a", "lang": "mix", "error": "timeout", "ms": 260},
            ],
        }
        sets = {k: self.fixture() for k in ("a", "b")}
        result = summarize(packet, sets, plans)
        self.assertEqual(result["n"], 3)
        self.assertEqual(result["ok_qps"], 1)
        self.assertEqual(result["hit"], 2)
        self.assertEqual(result["direct"], 1)
        self.assertEqual(result["pages"], {"after": 1, "lexical": 1, "error": 1})
        self.assertEqual(result["p95_ms"], 260)
        with self.assertRaises(ValueError):
            summarize(packet, sets, plans[::-1])

    def test_coincidental_identical_orders_are_left_ambiguous(self):
        fixture = self.fixture()
        fixture["forms"]["after"]["zh"] = ["a", "b"]
        self.assertEqual(judge(fixture, "zh", ["a", "b"])[0], "both")
