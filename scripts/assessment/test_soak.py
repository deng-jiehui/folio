import unittest

import soak


class SoakTests(unittest.TestCase):
    def test_ceiling_histogram_conserves_all_samples(self):
        times = [0.01, 0.2, 1.01, 1.1, 2.6, 80.1]
        hist = soak.histogram(times)
        self.assertEqual(sum(hist.values()), len(times))
        self.assertEqual(soak.percentile(hist, 50), 1.1)
        self.assertEqual(soak.percentile(hist, 95), 80.1)
        self.assertEqual(soak.percentile({"11": 3, "9": 3}, 50), 0.9)

    def test_throughput_uses_weighted_durations(self):
        windows = [
            {"n": 40, "duration_s": 2, "failures": 1, "empty": 3},
            {"n": 40, "duration_s": 8, "failures": 0, "empty": 2},
        ]
        result = soak.totals(windows)
        self.assertEqual(result["qps"], 8)
        self.assertEqual(result["failures"], 1)
        self.assertEqual(result["empty"], 5)
