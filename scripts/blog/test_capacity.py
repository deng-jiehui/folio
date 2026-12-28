"""并发试验有固定题序、独立的成功校验和上限。"""

import unittest

from capacity import exercises, fits, more, prefer


class CapacityTests(unittest.TestCase):
    def test_automatic_pairs(self):
        tasks = exercises()
        self.assertEqual(len({v["q"] for v in tasks}), 40)
        for task in tasks:
            numbers = " ".join(str(x) for x in task["expected"])
            self.assertTrue(fits(task, numbers + "\n依据题目的条件可计算。"))
            self.assertFalse(fits(task, numbers))
            self.assertFalse(fits(task, numbers + " 0\n多余的值。"))
            self.assertFalse(fits(task, "9999 9999\n两个错误值。"))

    def test_step_up_gate(self):
        row = {
            "fast_pm": 100,
            "errors": 0,
            "complete": {"p95": 7000},
            "limit": 12,
            "n": 40,
            "correct": 40,
        }
        high = {**row, "fast_pm": 130, "limit": 20}
        self.assertTrue(more(row, high))
        self.assertFalse(more(row, high | {"errors": 1}))
        self.assertFalse(more(row, high | {"fast_pm": 104}))
        self.assertFalse(more(row, high | {"complete": {"p95": 15000}}))
        self.assertEqual(prefer([row, high]), 20)
        self.assertEqual(prefer([row, high | {"errors": 4}]), 12)
