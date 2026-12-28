"""判分不能因为两个引文重复同一结论而翻倍。"""

import unittest

import rag_ratings as ratings
from rag_trace import part_id


class RagScoresTest(unittest.TestCase):
    def test_repeat_must_replace_whole_extra_group_only(self):
        from pathlib import Path
        from tempfile import TemporaryDirectory

        from rag_ratings import grading_folder

        with TemporaryDirectory() as temp:
            root = Path(temp)
            folder = root / "after"
            repeat = root / "after-extra"
            self.assertEqual(grading_folder(folder, "aligned"), folder)
            repeat.mkdir()
            self.assertEqual(grading_folder(folder, "facts"), folder)
            self.assertEqual(
                grading_folder(root / "control", "aligned"), root / "control"
            )
            for name in ["aligned", "holdout"]:
                self.assertEqual(grading_folder(folder, name), repeat)

    def test_fact_coverage_is_the_union_of_unique_points(self):
        topic = "X9-zh.1"
        a = {
            "post_id": "xxx",
            "revision": 1,
            "anchor": "L1",
            "heading": "回答 1",
            "quote": "first",
        }
        b = dict(a, quote="second", anchor="L2")
        marks = {
            part_id(topic, a): {"facts": "10", "why": "只支持第一条"},
            part_id(topic, b): {"facts": "01", "why": "只支持第二条"},
        }
        self.assertEqual(ratings.coverage(topic, [a, a], marks), 1)
        self.assertEqual(ratings.coverage(topic, [a, b], marks), 2)
        self.assertEqual(ratings.coverage(topic, [], marks), 0)
        with self.assertRaises(ValueError):
            ratings.coverage(topic, [a], {})

    def test_identical_text_different_status(self):
        row = {
            "key": "X9-zh.1",
            "prompt": "Q",
            "text": "A",
            "mode": "chat",
            "code": "ok",
            "event": "done",
            "sources": [],
        }
        self.assertNotEqual(
            ratings.answer_id(row), ratings.answer_id(dict(row, event="error"))
        )
        self.assertEqual(
            ratings.answer_id(row), ratings.answer_id(dict(row, timings={"ms": 3}))
        )
        self.assertNotEqual(
            ratings.answer_id(row), ratings.answer_id(dict(row, prompt="Q2"))
        )
