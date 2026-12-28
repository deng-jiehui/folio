"""对照实验的时钟、样本顺序和统计口径。"""

import unittest

from compare import BENCH, load
from dialog import paced_start
from latency import cases, quantile, summary


class SampleTest(unittest.TestCase):
    def test_pacing(self):
        pauses = []
        t = iter([4, 4.7, 9])
        self.assertEqual(paced_start(3.9, 0.8, lambda: next(t), pauses.append), 4.7)
        self.assertEqual(len(pauses), 1)
        self.assertAlmostEqual(pauses[0], 0.7)
        self.assertEqual(paced_start(4.7, 0.8, lambda: next(t), pauses.append), 9)
        self.assertEqual(len(pauses), 1)

    def test_cases(self):
        topics = load(BENCH / "topics.json")
        first, second = cases(topics), cases(topics)
        self.assertEqual(first, second)
        self.assertEqual(len(first), 90)
        self.assertEqual(len({q for _, _, q in first}), 90)

    def test_pair(self):
        self.assertEqual(quantile(range(1, 101), 0.95), 95)
        self.assertRaises(ValueError, quantile, [], 0.9)
        rows = [
            {"lang": k, "first": i + 1, "repeat": 1, "equal": i != 0}
            for i, k in enumerate(["zh", "mix", "en"])
        ]
        self.assertEqual(summary(rows)["all"]["changed"], 1)
        self.assertEqual(summary(rows)["en"]["first"]["p95"], 3)
