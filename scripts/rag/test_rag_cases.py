"""逐题报告只能把真实通过计为通过，英文长问和短语分开。"""

import unittest

from rag_cases import comparison, evidence_text, safe


class CaseBookTest(unittest.TestCase):
    def test_markdown_and_effect(self):
        self.assertNotIn("\n", safe("a|b\nc"))
        self.assertNotIn("|", safe("a|b\nc"))
        self.assertNotIn("<", safe("<summary>"))
        self.assertEqual(comparison(0, 1), "改对")
        self.assertEqual(comparison(1, 0), "改错")
        self.assertEqual(comparison(0, 0), "都未过")

    def test_inputs_are_not_public_citations(self):
        item = {"input": 2, "shown": 0, "published": 0}
        self.assertEqual(evidence_text(item), "2 / —")
        self.assertEqual(evidence_text(dict(item, published=1)), "2 / 0")
