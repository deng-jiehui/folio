"""确保比较基于相同问题、共同候选池和相同评分口径。"""

import unittest

import compare


class TransferTest(unittest.TestCase):
    def test_rank(self):
        samples = [
            {"id": "a", "items": ["b", "a"]},
            {"id": "c", "items": []},
        ]
        result = compare.transfer_metrics(samples)
        self.assertEqual(result["n"], 2)
        self.assertEqual(result["hit5"], 1)
        self.assertEqual(result["hit1"], 0)
        self.assertEqual(result["mrr20"], 0.25)
        with self.assertRaises(ValueError):
            compare.transfer_metrics(samples * 2)


class PoolTest(unittest.TestCase):
    def test_joint_order(self):
        from pool_compare import joint, score

        baseline = {"zh": ["x"], "en": ["x"], "mix": []}
        new = {"zh": ["b", "y"], "en": ["y"], "mix": ["x"]}
        arms = {"baseline": baseline, "candidate": new}
        ids = joint("A", "x", arms)
        self.assertEqual(set(ids), {"b", "x", "y"})
        self.assertEqual(ids, joint("A", "x", dict(reversed(list(arms.items())))))
        grades = {"x": 1, "y": 2, "b": 0}
        values = score(arms, grades, "x")
        self.assertEqual(values["baseline"]["zh"]["recall"], 0.5)
        self.assertEqual(values["candidate"]["zh"]["rr"], 0.5)
        self.assertEqual(values["candidate"]["zh"]["origin20"], 0)
        self.assertEqual(values["candidate"]["zh"]["direct"], 1)
        with self.assertRaises(ValueError):
            score(arms, {"x": 1, "y": 2}, "x")

    def test_paired_analysis(self):
        from pool_compare import paired

        pairs = [(0, 1), (1, 0), (1, 1), (0, 0)]
        result = paired(pairs)
        self.assertEqual(result["same"], 2)
        self.assertEqual(result["delta"], 0)
        self.assertEqual(result["p_exact"], 1)
        gain = paired([(0, 1)] * 8)
        self.assertEqual(gain["p_exact"], 2 / 256)
        self.assertEqual(gain["interval"], [1.0, 1.0])
        self.assertEqual(paired([(1, 1)])["p_exact"], 1)


class CaptureTest(unittest.TestCase):
    def test_static_protocol(self):
        import dialog
        import evaluate
        import scores

        folder = compare.PROOF.parent / "rag/control"
        records = compare.BENCH.parent / "rag/control"
        labels = compare.load(records / "judgments.json")
        topics = compare.load(dialog.TOPICS)
        rows = scores.verify_capture("facts", topics, labels, proof=folder)
        self.assertEqual(len(rows), 60)
        trials = scores.programs(
            scores.dataset("code", proof=folder)["rows"],
            proof=folder,
            review=records / "reviewed.json",
        )
        self.assertEqual(trials["passed"], 9)
        self.assertEqual(evaluate.choices(rows, labels["facts"])["P1-mix.1"], 1)
        wrong = dict(labels, inputs={**labels["inputs"], "facts": "inconsistent"})
        with self.assertRaises(ValueError):
            scores.verify_capture("facts", topics, wrong, proof=folder)

    def test_program_hash_required(self):
        import tempfile
        from pathlib import Path

        import proofs

        row = {"key": "example", "text": "```go\npackage main\n```"}
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "review.json"
            compare.save(path, {"example": "wrong"})
            with self.assertRaises(ValueError):
                proofs.reviewed(row, review=path)
