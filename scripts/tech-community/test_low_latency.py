"""验证批量检索、精排名额和输入版本边界。"""

import unittest
from uuid import UUID

from title_server import Reranker


def hit(i):
    return {"id": str(UUID(int=i)), "revision": 4}


class Index:
    @staticmethod
    def read_titles(pairs):
        return [f"Python list title {k}" if v == 4 else None for k, v in pairs]

    @staticmethod
    def related_many(phrases):
        return [[hit(i) for i in range(33, 97)] for _ in phrases]


class Rank:
    def __init__(self):
        self.pairs = []

    def rank(self, query, choices):
        self.pairs.append((query, len(choices)))
        return [1.0] * len(choices)


class TestShortList(unittest.TestCase):
    def test_both_channels_kept(self):
        scorer = Rank()
        service = Reranker(Index(), scorer)
        hits = [hit(i) for i in range(1, 33)]
        result = service.related("有序列表", "python list", hits, fast=True)
        ids = [h["id"] for h in result]
        self.assertIn(hit(1)["id"], ids)
        self.assertIn(hit(33)["id"], ids)
        self.assertLessEqual(len(ids), 24)
        self.assertLessEqual(sum(n for _, n in scorer.pairs), 48)
        self.assertEqual(len(scorer.pairs), 2)
        self.assertEqual(ids, list(dict.fromkeys(ids)))

    def test_stale_titles_do_not_reenter(self):
        service = Reranker(Index(), Rank())
        result = service.related(
            "有序列表", "python list", [{**hit(1), "revision": 7}], fast=True
        )
        self.assertNotIn(hit(1)["id"], [h["id"] for h in result])

    def test_unknown_hint_single_lane(self):
        scorer = Rank()
        service = Reranker(Index(), scorer)
        service.related("新的任务", "", [hit(8)], fast=True)
        self.assertEqual(len(scorer.pairs), 1)

    def test_chinese_evidence_uses_original_text(self):
        scorer = Rank()
        service = Reranker(None, scorer)
        texts = ["数字表示排队时间，单位是秒。", "Retry after the specified delay."]
        result = service.rank("重试的间隔怎么算", "retry delay", texts, fast=True)
        self.assertEqual(result, [1.0, 1.0])
        self.assertEqual([n for _, n in scorer.pairs], [2, 1])


class WidthSettings(unittest.TestCase):
    def test_new_query_probes_do_not_change_other_clients(self):
        from types import SimpleNamespace
        from unittest.mock import Mock

        from title_index import TitleIndex

        fa = Mock(nlist=2048, nprobe=96)
        fa.search.return_value = ([[]], [[]])
        index = SimpleNamespace(count=2207192, index=fa, encoder=Mock())
        TitleIndex.related(index, "条件选择")
        self.assertNotIn("params", fa.search.call_args.kwargs)
        TitleIndex.related_many(index, ["条件选择"])
        self.assertEqual(fa.search.call_args.kwargs["params"].nprobe, 192)
        self.assertEqual(fa.nprobe, 96)
        fa.nlist = 140
        TitleIndex.related_many(index, ["条件选择"])
        self.assertEqual(fa.search.call_args.kwargs["params"].nprobe, 140)
        self.assertEqual(fa.nprobe, 96)
