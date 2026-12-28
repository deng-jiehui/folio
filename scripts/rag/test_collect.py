"""确认连续超时会停止，单题降级照实保留。"""

import unittest

from rag_collect import SafetyStop


class CollectTest(unittest.TestCase):
    def test_extraction_counts_as_timeout(self):
        measure = SafetyStop()
        timeout = {"code": "model_timeout", "timings": {"model_calls": 1}}
        normal = {"code": "ok", "timings": {"model_calls": 1}}
        fallback = {
            "code": "ok",
            "timings": {"model_calls": 1, "fallback": "model_timeout"},
        }
        measure(timeout)
        measure(normal)
        measure(timeout)
        with self.assertRaises(RuntimeError):
            measure(fallback)
