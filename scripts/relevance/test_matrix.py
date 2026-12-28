"""图内每个格子都与实际题号、检索等级和严格结果对应。"""

import unittest
import xml.etree.ElementTree as ET

import matrix


class MatrixTest(unittest.TestCase):
    def test_group_by_intent_and_reject_bad_order(self):
        sample = {
            k: {"zh": {"hit": 1, "direct": int(j == 0)}}
            for j, k in enumerate(matrix.KEYS)
        }
        marks = {k + "-zh.1": int(j % 2 == 0) for j, k in enumerate(matrix.KEYS)}
        cells = matrix.collect(dict(reversed(list(sample.items()))), marks)
        self.assertEqual(cells[0], ("P1", 2, 1))
        self.assertEqual(cells[1], ("P2", 1, 0))
        self.assertEqual(len(cells), 30)
        sample["P1"]["zh"]["hit"] = 0
        with self.assertRaises(ValueError):
            matrix.collect(sample, marks)

    def test_render_all_four_arms(self):
        rows = [(k, i % 3, i % 2) for i, k in enumerate(matrix.KEYS)]
        svg = ET.fromstring(matrix.render([rows] * 4))
        self.assertEqual(len(svg.findall(".//*[@data-item]")), 120)
        self.assertEqual(len(svg.findall(".//*[@data-result]")), 120)
        self.assertEqual(len(svg.findall(".//*[@data-result='1']")), 60)
        self.assertEqual(len(svg.findall(".//*[@data-grade='2']")), 40)
        title = "".join(svg.itertext())
        for label in ("gpt-6.1-terra", "纯中文", "中英混写", "优化前", "优化后"):
            self.assertIn(label, title)
        self.assertNotIn("旧 4B", title)
        self.assertIn("20/30", title)
        self.assertIn("15/30", "".join(svg.itertext()))
