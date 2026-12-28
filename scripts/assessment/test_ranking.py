"""手算多相关文档、无结果、重复命中与样本截断。"""

import unittest

import ranking


class RankingTests(unittest.TestCase):
    def test_graded_gain_distinguishes_direct_and_partial_answers(self):
        qrels = {"a": 2, "b": 1, "c": 0}
        result = ranking.metrics(["c", "b", "a"], qrels, 2)
        self.assertEqual(result["precision"], 0.5)
        self.assertEqual(result["recall"], 0.5)
        self.assertEqual(result["rr"], 0.5)
        self.assertAlmostEqual(result["ndcg"], 0.6309297536 / 3.6309297536)

    def test_short_pages_do_not_shrink_precision_denominator(self):
        result = ranking.metrics(["a"], {"a": 2}, 5)
        self.assertEqual(result["precision"], 0.2)
        self.assertEqual(result["ndcg"], 1.0)
        self.assertEqual(ranking.metrics([], {"a": 2}, 5)["rr"], 0)
        self.assertEqual(ranking.metrics(["a"], {"a": 0}, 5)["ndcg"], 0)

    def test_unjudged_docs_and_duplicates_cannot_silently_raise_scores(self):
        for ids in (["unknown"], ["a", "a"]):
            with self.assertRaises(ValueError):
                ranking.metrics(ids, {"a": 2}, 5)

    def test_anchor_rank_keeps_missing_rows_and_cutoffs(self):
        result = ranking.anchor_metrics([1, 5, 20, 0])
        self.assertEqual(result["n"], 4)
        self.assertEqual(result["hit5"], 2)
        self.assertEqual(result["hit20"], 3)
        self.assertAlmostEqual(result["mrr20"], 0.3125)
        self.assertAlmostEqual(result["ndcg5"], (1 + 0.3868528072) / 4)
        with self.assertRaises(ValueError):
            ranking.anchor_metrics([21])

    def test_title_subset_never_copies_short_titles_or_urls(self):
        self.assertIsNone(ranking.variants("Where is my server?"))
        self.assertIsNone(ranking.variants("Visit https://a.test now for sample logs"))
        result = ranking.variants("How do I merge two columns using pandas in Python?")
        self.assertEqual(result["keywords"], "merge columns pandas")
        self.assertNotEqual(result["title"], result["partial"])
