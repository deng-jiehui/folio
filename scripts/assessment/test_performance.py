import unittest

import performance


class PerformanceTests(unittest.TestCase):
    def test_nearest_rank_and_invalid_counters(self):
        self.assertEqual(performance.quantile(list(range(20, 0, -1)), 95), 19)
        self.assertEqual(performance.quantile([3], 99), 3)
        with self.assertRaises(ValueError):
            performance.delta({"n": 5}, {"n": 3}, "n")

    def test_cpu_usage_does_not_double_count_idle(self):
        a = {"busy": 1, "idle": 8}
        b = {"busy": 4, "idle": 9}
        self.assertEqual(performance.busy(a, b), 75)

    def test_timed_phases_distinguish_service_time_from_network(self):
        # 三个阶段的耗时不重叠，ES 内部耗时不能再次相加。
        phases = performance.breakdown(
            [
                [1, 25, 20, 200, 20000, 10000, 2000, 4000, 500, 9, 3, 2, 80, 7],
                [2, 15, 20, 200, 14000, 8000, 2000, 3000, 0, 7, 0, 6, 180, 9],
            ]
        )
        self.assertEqual(phases["es_ms"], 9)
        self.assertEqual(phases["outside_ms"], 3)
        self.assertEqual(phases["other_ms"], 2.25)
        self.assertEqual(phases["miss_rows"], 3)
        self.assertEqual(phases["waits_delta"], 4)
        self.assertEqual(phases["wait_ms_delta"], 0.1)

    def test_pair_checks_order_and_result_counts_including_missing(self):
        a = {
            "workload": "a",
            "workers": 20,
            "mode": "unique",
            "section": 1,
            "samples": [[0, 4, 17, 200], [1, 5, 2, 200]],
        }
        b = {**a, "samples": [[0, 3, 17, 200], [1, 6, 2, 200]]}
        self.assertEqual(performance.compare(a, b), 0)
        b["samples"][0][2] = 4
        self.assertEqual(performance.compare(a, b), 1)
        with self.assertRaises(ValueError):
            performance.compare(a, {**b, "samples": list(reversed(b["samples"]))})

    def test_split_must_be_the_reserved_disjoint_set(self):
        self.assertEqual(
            performance.expected_size(
                {"interleaved": True, "workers": 20, "section": 5, "mode": "unique"}
            ),
            1600,
        )
        self.assertEqual(
            performance.expected_size({"mode": "keyword", "workers": 60}), 3200
        )
        with self.assertRaises(ValueError):
            performance.expected_size(
                {"interleaved": True, "workers": 20, "section": 2, "mode": "unique"}
            )
