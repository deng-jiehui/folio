"""验证历史 API 成绩和材料对照可以在没有本机生成数据时复算。"""

import unittest
from unittest.mock import patch

import rag_counter
import rag_ratings
import rag_scores
from rag_trace import BOOK, RUNS, load


class IndependentTest(unittest.TestCase):
    def test_only_api_sources(self):
        with patch.object(rag_ratings, "load", side_effect=self.safe_load):
            result = rag_ratings.compile_all(RUNS, BOOK)
        for arm, (main, extra, _) in result.items():
            self.assertEqual(main, load(BOOK / arm / "judgments.json"))
            self.assertEqual(extra, load(BOOK / arm / "extra.json"))

    @staticmethod
    def safe_load(path):
        if any(group in path.parts for group in ("reason", "basic", "modern", "think")):
            raise AssertionError("不能依赖本机生成批次")
        return load(path)

    def test_index_and_frozen_claims(self):
        self.assertEqual(
            rag_scores.development(), load(RUNS / "scores.json")["development"]
        )
        self.assertEqual(rag_counter.score(), load(RUNS / "context-scores.json"))
