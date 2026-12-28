"""保证基准比较按意图配对、不以引文代替正确性、检查整页次序。"""

import unittest

from rag_scores import audit_pilot, changes, evidence_slice, matching_pages


class ScoringTest(unittest.TestCase):
    def test_sources_keep_numerators_and_denominators_together(self):
        from rag_scores import ratio_change

        parts = [(1, 1, 2, 2), (0, 0, 0, 2)]
        change = ratio_change(parts)
        self.assertEqual(change["delta"], -0.5)
        self.assertLess(change["samples"], 10000)
        self.assertEqual(change["interval"], [-0.5, 0.0])

    def test_cluster_uses_intents_and_keeps_losses(self):
        before = {"AA-mix.1": 1, "AA-en.1": 0, "BB-mix.1": 0, "BB-en.1": 0}
        after = {"AA-mix.1": 0, "AA-en.1": 1, "BB-mix.1": 1, "BB-en.1": 0}
        stats = changes(before, after, ("mix", "en"), ("AA", "BB"))
        self.assertEqual(stats["n"], 2)
        self.assertEqual(stats["delta"], 0.25)
        self.assertEqual(stats["questions"]["lost"], ["AA-mix.1"])
        self.assertEqual(stats["questions"]["gained"], ["AA-en.1", "BB-mix.1"])
        del after["AA-en.1"]
        with self.assertRaises(ValueError):
            changes(before, after, ("mix", "en"), ("AA", "BB"))

    def test_input_is_not_shown_and_is_not_answer_accuracy(self):
        data = [
            {"input": 2, "shown": 0, "strict": 0, "direct": False},
            {"input": 1, "shown": 1, "strict": 1, "direct": True},
            {"input": 0, "shown": 0, "strict": 1, "direct": False},
        ]
        stats = evidence_slice(data)
        self.assertEqual(stats["n"], 3)
        self.assertEqual(stats["input"]["any"], 2)
        self.assertEqual(stats["input"]["both"], 1)
        self.assertEqual(stats["shown"]["any"], 1)
        self.assertEqual(stats["direct"], 1)
        self.assertEqual(stats["strict"], 2)
        self.assertEqual(stats["input"]["passed"], [1, 1, 0])

    def test_replay_reuses_the_same_grades_and_requires_both_facts(self):
        original = {
            "passages": {"A": [["x", "10"], ["y", "01"]], "B": []},
            "coverage": {"A": 2, "B": 0},
            "questions": 2,
            "n": 2,
        }
        self.assertEqual(audit_pilot(original, {"x": "10", "y": "01"})["both"], 1)
        with self.assertRaises(ValueError):
            audit_pilot(original, {"x": "01"})
        with self.assertRaises(ValueError):
            audit_pilot(dict(original, coverage={"A": 1, "B": 0}), {})

    def test_order_matters_even_if_hit_does_not_change(self):
        old = {"T1": {"pages": {"mix": ["1", "2"], "zh": ["3"]}}}
        new = {"T1": {"pages": {"mix": ["2", "1"], "zh": ["3"]}}}
        self.assertEqual(matching_pages(old, new), 1)
        with self.assertRaises(ValueError):
            matching_pages(old, {})
