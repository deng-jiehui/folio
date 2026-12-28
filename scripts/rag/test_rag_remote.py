"""外部推理请求禁止越过预定目的地和并发上限。"""

import unittest

from rag_remote import Gate, check_activity, origin


class TestRemote(unittest.TestCase):
    def test_origin_has_no_redirect_or_credentials(self):
        self.assertEqual(origin("https://example.com/v1"), "https://example.com")
        for address in (
            "http://example.com/v1",
            "https://me@example.com/v1",
            "https://example.com/v1?a=x",
            "https://a/v1#top",
            "https://a/v1/other",
            "https://a\\\\example.com/v1",
        ):
            with self.assertRaises(ValueError):
                origin(address)

    def test_quota_stop_does_not_require_a_model_call(self):
        gate = Gate(6, 0)
        gate.watch(
            {
                "timings": {"model_calls": 0, "fallback": "budget"},
                "event": "done",
                "code": "ok",
            }
        )
        self.assertTrue(gate.halted.is_set())

    def test_bounded_activity(self):
        for size in (0, 41):
            with self.assertRaises(ValueError):
                Gate(size, 0)
        gate = Gate(2, 0)
        with gate.slot("a"), gate.slot("b"):
            pass
        with self.assertRaises(RuntimeError), gate.slot("c"):
            raise RuntimeError
        measure = check_activity(gate.data(), ["a", "b", "c"])
        self.assertEqual(measure["peak"], 2)
        self.assertEqual(measure["n"], 3)
        with self.assertRaises(ValueError):
            check_activity(gate.data(), ["a", "b"])
        with self.assertRaises(ValueError):
            check_activity({**gate.data(), "limit": 1}, ["a", "b", "c"])
