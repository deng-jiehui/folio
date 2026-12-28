"""错题、缺答和慢答都不能从分母里消失。"""

import math
import unittest

import blog_metrics as scores
from blog_cases import Question

CASE = Question("P.zh", "P", "topic", "zh", "测试", "doc", ("一", "二"))
RAW = {
    "key": "P.zh",
    "code": "ok",
    "event": "done",
    "mode": "chat",
    "text": "回答",
    "prose_ms": 4000,
    "total_ms": 9900,
    "timings": {"model_calls": 1},
    "refs": [
        {"ok": True, "sha": "x", "post": "doc"},
        {"ok": True, "sha": "z", "post": "doc"},
    ],
}


class Metrics(unittest.TestCase):
    def test_fact_and_citation_separate(self):
        marked = scores.measure(CASE, RAW, "11", ["10", "01"])
        self.assertTrue(marked["pass"])
        self.assertTrue(marked["fast"])
        self.assertEqual(marked["grounded"], 2)
        bad = scores.measure(CASE, RAW, "10", ["10", "01"])
        self.assertFalse(bad["pass"])
        self.assertEqual(bad["grounded"], 1)
        self.assertEqual(bad["outcome"], "wrong")
        self.assertEqual(scores.quality([marked, bad], 4), -1.5)

    def test_delay_and_missing(self):
        slow = scores.measure(CASE, RAW | {"prose_ms": 5001}, "11", ["00", "10"])
        self.assertTrue(slow["pass"])
        self.assertFalse(slow["fast"])
        self.assertEqual(slow["grounded"], 1)
        fail = scores.measure(CASE, RAW | {"event": "failure"}, "fail", ["00", "00"])
        self.assertFalse(fail["fast"])
        self.assertFalse(fail["pass"])
        self.assertEqual(scores.quality([slow, fail], 4), 0.5)

    def test_negative_control(self):
        unknown = Question("U", "U", "unknown", "zh", "未知", "", ("未提供",))
        result = scores.measure(
            unknown,
            RAW | {"key": "U", "code": "insufficient", "text": "", "refs": []},
            "abstain",
            [],
        )
        self.assertTrue(result["pass"])
        self.assertEqual(scores.quality([result], 4), 0)
        with self.assertRaises(ValueError):
            scores.measure(CASE, RAW, "10", ["11"])

    def test_mrr_and_gain(self):
        met = scores.retrieval([0, 2])
        self.assertEqual(met["mrr20"], 0.25)
        self.assertAlmostEqual(met["ndcg10"], 0.5 / math.log2(3))
        self.assertEqual(met["hit5"], 1)
        with self.assertRaises(ValueError):
            scores.retrieval([22])

    def test_repeated_language_intent(self):
        entries = [(c, 0, 1) for c in ["old", "old", "old"]] + [("other", 1, 0)]
        effect = scores.resample([entries], ntimes=200)
        self.assertEqual(effect["clusters"], 2)
        self.assertEqual(effect["difference"], 0.5)
        self.assertEqual(effect["lo"], -1)
        self.assertEqual(effect["hi"], 1)
        self.assertEqual(effect, scores.resample([entries], ntimes=200))
