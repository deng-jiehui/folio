"""冻结检查、计时与评测边界不依赖外部接口。"""

import io
import json
import unittest

import blog_cases
import blog_http
from runtime import environment


class ProtocolTest(unittest.TestCase):
    def test_paired_random_order(self):
        cases = blog_cases.cases()
        self.assertEqual(len(cases), 146)
        self.assertEqual(sum(c.family == "blog" for c in cases), 36)
        self.assertEqual(sum(c.family == "topic" for c in cases), 90)
        jobs = list(blog_cases.pairs(cases))
        self.assertEqual(len(jobs), 292)
        self.assertEqual(jobs, list(blog_cases.pairs(cases)))
        self.assertEqual(len({(arm, c.key) for arm, c in jobs}), 292)
        self.assertEqual(sum(a == "before" for a, _ in jobs[::2]), 73)
        for i in range(0, len(jobs), 2):
            self.assertEqual(jobs[i][1].key, jobs[i + 1][1].key)
            self.assertNotEqual(jobs[i][0], jobs[i + 1][0])
        self.assertEqual(len(blog_cases.search_cases()), 151)

    def test_target_identifier(self):
        values = blog_cases.cases()
        target = next(c for c in values if c.family == "blog")
        key = blog_cases.blog_id(target.origin, target.published)
        self.assertEqual(key, target.post)
        self.assertNotEqual(
            key, blog_cases.blog_id(target.origin + "-alt", target.published)
        )

    def test_requires_authorized_provider(self):
        self.assertEqual(environment(28080)["XNS_ANSWER_MODE"], "off")
        with self.assertRaises(ValueError):
            environment(28080, "http://127.0.0.1:18450/v1", "placeholder")
        with self.assertRaises(ValueError):
            environment(28080, "https://example.org/v1", "placeholder")

    def test_first_text_not_status(self):
        raw = b""
        for kind, obj in [
            ("status", {"text": "处理中"}),
            ("sources", {"sources": [{"number": 1}]}),
            ("prose", {"text": "  "}),
            ("prose", {"text": "结果"}),
            ("done", {"code": "ok", "mode": "chat", "continuation": "secret"}),
        ]:
            data = json.dumps(dict(request_id="unit", **obj))
            raw += f"event: {kind}\ndata: {data}\n\n".encode()
        clock = iter([2, 6, 9, 11, 16])
        response = blog_http.events(io.BytesIO(raw), "unit", lambda: next(clock))
        self.assertEqual(response["source_ms"], 6)
        self.assertEqual(response["prose_ms"], 11)
        self.assertEqual(response["total_ms"], 16)
        self.assertNotIn("secret", json.dumps(response))

    def test_corrupt_stream_rejected(self):
        data = b'event: status\ndata: {"request_id":"case"}\n\n'
        for stream in [b"", data, data.replace(b"case", b"other")]:
            with self.assertRaises(ValueError):
                blog_http.events(io.BytesIO(stream), "case", lambda: 1)

    def test_network_retry_never_resends_answer(self):
        from answers import wait_for_origin

        states = iter([False, False, True])
        delay = []
        tries = wait_for_origin(lambda: next(states), delay.append)
        self.assertEqual(tries, 3)
        self.assertEqual(delay, [30, 60])
        self.assertRaises(
            TimeoutError, wait_for_origin, lambda: False, lambda seconds: None
        )

    def test_online_limit_applies_across_the_two_versions(self):
        from answers import OnlineGate

        self.assertEqual(OnlineGate("offline", workers=12, gap=0.3).limit, 12)
        self.assertEqual(OnlineGate("offline", workers=20, gap=0.1).limit, 20)
        self.assertEqual(OnlineGate("offline", workers=40, gap=0.1).limit, 40)
        for bad in (0, 41):
            self.assertRaises(ValueError, OnlineGate, "offline", workers=bad, gap=0)
            self.assertRaises(ValueError, environment, 28080, workers=bad)
        self.assertRaises(ValueError, OnlineGate, "offline", workers=20, gap=-1)

    def test_rank_probe_cannot_contact_a_generator(self):
        probe = environment(28080, workers=20, probe=True)
        self.assertEqual(probe["XNS_ANSWER_MODE"], "chat")
        self.assertNotIn("XNS_MODEL", probe)
        self.assertNotIn("XNS_API_KEY", probe)
        self.assertNotIn("XNS_ANSWER_URL", probe)
        self.assertRaises(
            ValueError,
            environment,
            28080,
            "https://example.org/v1",
            "counterexample",
            20,
            True,
        )
