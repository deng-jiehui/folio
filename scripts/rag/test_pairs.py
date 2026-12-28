"""检查复测使用原来的提问，且未混入人工说明。"""

import unittest

import rag_trace
from rag_pairs import plan, verify


class PairsTest(unittest.TestCase):
    def test_old_phrasing(self):
        jobs = plan()
        self.assertEqual(60, len(jobs))
        self.assertEqual(60, len({k for k, _ in jobs}))
        self.assertEqual(
            dict(jobs)["P1-domain.1"],
            "技术范围：Python。\n"
            + rag_trace.load(rag_trace.BENCH / "topics.json")[0]["queries"]["zh"],
        )

    def test_reject_incomplete(self):
        with self.assertRaises(ValueError):
            verify({"documents": 0, "rows": []}, {}, {})
