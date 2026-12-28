import unittest

import proofs


class ProofTests(unittest.TestCase):
    def test_probes_are_independent_of_the_corpus(self):
        self.assertEqual(proofs.python_cases()["count_none"], 2)
        self.assertEqual(proofs.python_cases()["sum_rows"], [1, 2])
        self.assertIsNone(proofs.python_cases()["update_return"])

    def test_hash_checked_before_running_examples(self):
        for src in ("no code", "```go\npackage main\n```"):
            with self.assertRaises(ValueError):
                proofs.reviewed(
                    {"key": "user-go.2", "text": src},
                    review=proofs.BENCH.parent / "rag/control/reviewed.json",
                )
