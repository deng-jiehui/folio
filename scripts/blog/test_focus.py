"""锁定候选提示的采用条件，不允许事后选时间或忽略答错。"""

import unittest

from focus_eval import decision


def sample():
    return {
        "technical": {
            "before": {"strict": 100, "fast": 85, "end_ms": {"p50": 2000, "p95": 4000}},
            "after": {"strict": 100, "fast": 85, "end_ms": {"p50": 1800, "p95": 4200}},
        },
        "unknown": {arm: {"strict": 10} for arm in ("before", "after")},
        "specific": {arm: {"strict": 5} for arm in ("before", "after")},
    }


class Focus(unittest.TestCase):
    def test_both_timing_limits_apply(self):
        stats = sample()
        self.assertTrue(decision(stats)["adopt"])
        for p, value in [("p50", 1801), ("p95", 4201)]:
            modified = sample()
            modified["technical"]["after"]["end_ms"][p] = value
            self.assertFalse(decision(modified)["adopt"])

    def test_one_failure_invalidates_speedup(self):
        for group, key in [
            ("technical", "fast"),
            ("technical", "strict"),
            ("specific", "strict"),
            ("unknown", "strict"),
        ]:
            stats = sample()
            stats[group]["after"][key] -= 1
            self.assertFalse(decision(stats)["adopt"])


if __name__ == "__main__":
    unittest.main()
