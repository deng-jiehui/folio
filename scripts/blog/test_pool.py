"""补充相关性评测不得漏判、串题或复用过时分数。"""

import unittest

import pool_eval


class PoolTests(unittest.TestCase):
    def test_old_labels_are_tied_to_query(self):
        labels = pool_eval.history()
        self.assertEqual(len(labels), 30)
        self.assertTrue(all(set(g.values()) <= {0, 1, 2} for g in labels.values()))
        self.assertTrue(all(len(g) >= 5 for g in labels.values()))
        self.assertNotEqual(pool_eval.token("A", "id"), pool_eval.token("B", "id"))

    def test_independent_pool(self):
        expected = {"tag": {"t", "a", "b"}}
        old = {"tag": {"a": 2, "excluded": 1}}
        new = {"tag": {"t": 1, "b": 0}}
        passes = pool_eval.combine(expected, old, new)
        self.assertEqual(passes, {"tag": {"a": 2, "b": 0, "t": 1}})
        for invalid in (
            {"b": 0},
            {"a": 0, "t": 1, "b": 1},
            {"t": 1, "b": True},
            {"t": 1, "b": -1},
        ):
            with self.assertRaises(ValueError):
                pool_eval.combine(expected, old, {"tag": invalid})
