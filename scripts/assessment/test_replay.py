"""重复实验不能把变化、未执行和错误当成正确。"""

import unittest

import replay


def sample(**changes):
    return {
        "key": "G1.1",
        "prompt": "原问题",
        "at": "1",
        "timings": {"total_ms": 70},
        "text": "回答",
        "event": "done",
        "mode": "chat",
        "code": "ok",
        "checks": [True],
        "ids": ["p1"],
        "sources": [{"n": 1}],
        "paragraphs": [{"text": "原句"}],
        **changes,
    }


class ReplayTests(unittest.TestCase):
    def test_ignore_only_timing_and_keep_unavailable_separate(self):
        unavailable = sample(
            key="G1.2",
            event="failure",
            code="ValueError",
            text="",
            checks=[],
            sources=[],
            paragraphs=[],
        )
        prior = [sample(), unavailable]
        rows = [sample(at="2", timings={"total_ms": 4}), unavailable]
        packed = replay.pack(prior, rows)
        self.assertEqual(replay.restore(prior, packed), rows)
        report = replay.summary(prior, rows)
        self.assertEqual(report["unchanged"], 2)
        self.assertEqual(report["identical_nonempty_text"], 1)
        self.assertEqual(report["normal"], 1)

    def test_text_and_source_changes_are_separate(self):
        before, after = [sample()], [sample(sources=[{"n": 2}], checks=[False])]
        report = replay.summary(before, after)
        self.assertEqual(report["unchanged"], 0)
        self.assertEqual(report["same_citations"], 0)
        self.assertEqual(report["identical_nonempty_text"], 1)
        self.assertEqual(report["checked"], 0)
        self.assertEqual(replay.restore(before, replay.pack(before, after)), after)

    def test_no_dropped_duplicate_or_renamed_cases(self):
        for bad in ([], [sample(key="B.1")], [sample(prompt="改题")]):
            with self.assertRaises(ValueError):
                replay.pack([sample()], bad)
        with self.assertRaises(ValueError):
            replay.pack([sample(), sample()], [sample(), sample()])

    def test_modified_record_rejected(self):
        before, after = [sample()], [sample(text="新回答")]
        data = replay.pack(before, after)
        altered = [sample(text="替换答案")]
        with self.assertRaises(ValueError):
            replay.restore(altered, data)
