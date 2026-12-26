"""核对交互报告使用原始记录计算分位数和错误数。"""

import unittest

import report


class ReportTests(unittest.TestCase):
    def test_percentile(self):
        self.assertEqual(report.percentile(list(range(20, 0, -1)), 95), 19)
        self.assertEqual(report.percentile([3, 8, 1], 50), 3)
        with self.assertRaises(ValueError):
            report.percentile([], 50)

    def test_no_silent_filter(self):
        run = {
            "concurrency": 5,
            "samples": [
                {"ms": 1, "hits": 1, "status": 200},
                {"ms": 2, "hits": 0, "status": 200},
                {"ms": 1200, "hits": 0, "status": 500, "error": "异常"},
            ],
            "summary": {
                "n": 3,
                "failures": 1,
                "empty": 1,
                "nonempty": 1,
                "p50_ms": 2,
                "p95_ms": 1200,
                "p99_ms": 1200,
                "max_ms": 1200,
                "duration_s": 1.5,
                "qps": 2,
            },
        }
        self.assertEqual(report.checked(run)["p95_ms"], 1200)
        for key in ("failures", "p95_ms", "empty", "n", "qps"):
            with self.subTest(key=key), self.assertRaises(ValueError):
                report.checked(dict(run, summary={**run["summary"], key: 0}))

    def test_distinct_requests_and_slow_count(self):
        rows = [{"id": i, "ms": i * 100} for i in range(8)]
        result = report.windows(rows, 8)
        self.assertEqual(result["over_500_ms"], 2)
        self.assertEqual(result["p95_ms"], [100, 300, 500, 700])
        rows[4]["id"] = 7
        with self.assertRaises(ValueError):
            report.windows(rows, 8)
        with self.assertRaises(ValueError):
            report.windows(rows[:6], 8)

    def test_incomplete_browser(self):
        with self.assertRaises(ValueError):
            report.visible({"cases": [], "issues": []}, 390, ["linux"])
        with self.assertRaises(ValueError):
            report.visible(
                {"cases": [], "issues": ["未完成"]}, 1440, ["linux"]
            )

    def test_answer_time_is_separate(self):
        logs = [
            {"width": 390, "q": "git", "status": 200, "answer_ms": 1200},
            {"width": 390, "q": "go", "status": 200, "answer_ms": 2500},
        ]
        result = report.answer_time(logs, 390, ["git", "go"])
        self.assertEqual(result["p95_ms"], 2500)
        with self.assertRaises(ValueError):
            report.answer_time(logs, 390, ["go", "git"])


if __name__ == "__main__":
    unittest.main()
