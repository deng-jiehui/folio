"""不能把未观测的时间段算成独占，也不能把重叠请求并入正式成绩。"""

import unittest

import client_load


class ClientTest(unittest.TestCase):
    def test_count_only_samples_inside_the_batch(self):
        rows = [
            ("2026-12-27T04:11:00Z", 1, 1),
            ("2026-12-27T04:11:03Z", 1, 0),
            ("2026-12-27T04:11:06Z", 0, 0),
            ("2026-12-27T04:11:09Z", 1, 2),
        ]
        summary = client_load.window(rows, rows[1][0], rows[2][0])
        self.assertEqual(summary["observations"], 2)
        self.assertEqual(summary["with_other"], 0)
        self.assertEqual(summary["with_api"], 1)
        self.assertEqual(summary["largest_gap_s"], 3)
        self.assertEqual(
            client_load.window(rows, rows[0][0], rows[-1][0])["with_other"], 2
        )
        with self.assertRaises(ValueError):
            client_load.window([], rows[0][0], rows[-1][0])
        with self.assertRaises(ValueError):
            client_load.window(rows[::-1], rows[0][0], rows[-1][0])

    def test_compare_same_cases_and_measurement_not_grade(self):
        row = {
            "key": "P1.1",
            "prompt": "问题",
            "text": "答案",
            "event": "done",
            "code": "ok",
            "mode": "chat",
            "sources": [],
            "timings": {"total_ms": 20},
        }
        s = client_load.fragment(row)
        later = [row | {"timings": {"total_ms": 10}}]
        result = client_load.compare([s], later)
        self.assertEqual(result["same_body"], 1)
        self.assertEqual(result["original_p50_ms"], 20)
        self.assertEqual(result["repeat_p50_ms"], 10)
        self.assertNotIn("text", s)
        self.assertNotIn("prompt", s)
        self.assertEqual(
            client_load.compare([s], [row | {"text": "另一答复"}])["same_body"], 0
        )
        with self.assertRaises(ValueError):
            client_load.compare([s], [row | {"prompt": "另一问题"}])
