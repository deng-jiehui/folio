import unittest

import observe


class ObservationTests(unittest.TestCase):
    def test_cgroup_totals_across_disks(self):
        raw = (
            "usage_usec 987\nnr_throttled 0\nthrottled_usec 0\n"
            "44444\n99999\noom_kill 0\nmax 32\n"
            "8:1 rbytes=3 wbytes=20\n8:2 rbytes=4 wbytes=2\n"
        )
        stats = observe.cgroup(raw)
        self.assertEqual(stats["cpu_us"], 987)
        self.assertEqual(stats["read_bytes"], 7)
        self.assertEqual(stats["write_bytes"], 22)
        self.assertEqual(stats["limit"], 99999)
        self.assertEqual(stats["limit_events"], 32)
        with self.assertRaises(ValueError):
            observe.cgroup("")

    def test_compact_rows_keep_failures_and_check_timings(self):
        row = {"id": 0, "ms": 5, "hits": 0, "status": 200}
        self.assertEqual(observe.compact(row, False), [0, 5, 0, 200])
        with self.assertRaises(ValueError):
            observe.compact(row, True)
        row["error"] = "校验错误"
        self.assertEqual(observe.compact(row, True)[3], -200)
        row.pop("error")
        row["trace"] = "[4600,3300,490,710,1,3,0,0,0,2]"
        self.assertEqual(len(observe.compact(row, True)), 14)
        with self.assertRaises(ValueError):
            observe.compact(row, False)

    def test_workloads_are_disjoint_and_equal_length(self):
        words = [str(i) for i in range(7)]
        self.assertEqual(observe.part(words, 2, 3), ["3", "4", "5"])
        with self.assertRaises(ValueError):
            observe.part(words, 3, 3)
        with self.assertRaises(ValueError):
            observe.part(["x", "x"], 1, 1)

    def test_connection_estimate_excludes_stats_sampling(self):
        before = {"http": 1000, "Connections": 77}
        after = {"http": 1027, "Connections": 84}
        self.assertEqual(
            observe.opened(before, after, 5), {"es_new": 20, "mysql_new": 6}
        )

    def test_interleaved_groups_use_no_prior_formal_queries(self):
        words = [str(i) for i in range(20_000)]
        used = set(words[:12_800])
        first = []
        for section in (5, 6):
            for arm in ("baseline", "current"):
                cases = observe.fresh(words, section, arm)
                self.assertEqual(len(cases), 1600)
                self.assertFalse(used.intersection(cases))
                used.update(cases)
                first.append(int(cases[0]) % 2)
        self.assertEqual(first, [0, 1, 1, 0])
        self.assertEqual(len(used), 19200)
        with self.assertRaises(ValueError):
            observe.fresh(words, 2, "current")
