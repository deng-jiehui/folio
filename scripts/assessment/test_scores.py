import unittest

import scores


class ScoringTests(unittest.TestCase):
    def test_points_and_additional_errors_are_independent(self):
        row = {"event": "done", "mode": "chat", "code": "ok"}
        good = {"facts": "++", "issue": "minor"}
        self.assertTrue(scores.strict(row, good))
        self.assertFalse(scores.strict(row, {"facts": "++", "issue": "false"}))
        self.assertFalse(scores.strict(row, {"facts": "+-", "issue": "miss"}))
        self.assertFalse(scores.strict({**row, "event": "error"}, good))

    def test_no_citation_is_not_a_correct_citation(self):
        rows = [
            {"key": "a", "checks": [], "sources": []},
            {"key": "b", "checks": [True, False], "sources": [{}, {}]},
        ]
        opinions = {"a": {"cites": []}, "b": {"cites": [1, 2]}}
        stats = scores.references(rows, opinions)
        self.assertEqual(stats["answered_with_refs"], 1)
        self.assertEqual(stats["valid"], 1)
        self.assertEqual(stats["count"], 2)
        self.assertEqual(stats["supported_valid"], 0)
        opinions["b"]["cites"] = [2]
        with self.assertRaises(ValueError):
            scores.references(rows, opinions)

    def test_misses_and_conflicts_survive_aggregation(self):
        rows = [
            {"key": "M1.1", "event": "done", "code": "ok"},
            {"key": "M1.2", "event": "done", "code": "ok"},
            {"key": "M1.3", "event": "error", "code": "incomplete"},
        ]
        marks = {r["key"]: {"target": True, "conflict": False} for r in rows}
        marks["M1.2"]["conflict"] = True
        stats = scores.multiturn(rows, marks)
        self.assertEqual(stats["targets"], [1, 1, 0])
        self.assertEqual(stats["clean"], [1, 0, 0])
        self.assertEqual(stats["complete"], 0)

    def test_require_same_set_and_no_duplicate_keys(self):
        scores.check_keys([{"key": "x"}], {"x"})
        for keys in (["x", "x"], [], ["y"]):
            with self.assertRaises(ValueError):
                scores.check_keys([{"key": k} for k in keys], {"x"})
