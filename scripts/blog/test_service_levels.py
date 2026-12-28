"""拒答和服务失败不能因没有生成耗时而消失。"""

import unittest

from service_levels import service


class ServiceLevels(unittest.TestCase):
    def test_fast_failure_does_not_speed_up_generation(self):
        completed = {"event": "done", "mode": "chat", "code": "ok", "text": "回答"}
        sample = {**completed, "prose_ms": 1100, "total_ms": 2500}
        fail = {**sample, "mode": "extract", "total_ms": 450}
        wrong = {**sample, "total_ms": 3200}
        rows = [sample, fail, wrong]
        verdicts = [{"pass": ok} for ok in [True, False, False]]
        result = service(rows, verdicts)
        self.assertEqual(result["terminals"]["n"], 3)
        self.assertEqual(result["complete"]["n"], 2)
        self.assertEqual(result["failed_last"]["p95"], None)
        self.assertEqual(result["failed_last"]["p50"], 3200)
        self.assertEqual(result["correct_at"]["3"], 1)
        self.assertEqual(result["correct_at"]["10"], 1)

    def test_empty_failure_is_explicit(self):
        fail = {
            "event": "failure",
            "mode": "",
            "code": "error",
            "text": "",
            "prose_ms": None,
            "total_ms": None,
        }
        result = service([fail], [{"pass": False}])
        self.assertEqual(result["terminals"]["n"], 0)
        self.assertEqual(result["failed_last"]["n"], 1)
        self.assertIsNone(result["failed_last"]["p50"])


if __name__ == "__main__":
    unittest.main()
