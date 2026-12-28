import unittest

import cases


class CaseTests(unittest.TestCase):
    def test_keep_table_scannable(self):
        self.assertEqual(cases.cell("a | b\n<c>"), "a &#124; b &lt;c&gt;")

    def test_separate_missed_fact_and_unsupported_citation(self):
        self.assertEqual(cases.points("+-"), "对 / 缺")
        self.assertEqual(cases.points("x+"), "错 / 对")
        self.assertEqual(cases.citations([]), "无")
        self.assertEqual(cases.citations([0, 1, 2]), "无关、同题、支持")
