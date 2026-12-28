"""检查语言诊断图中的配对方向、分母和区间边界。"""

import unittest
from xml.etree import ElementTree

import language_chart as chart
from language_pairs import PAIRS


class LanguageChartTests(unittest.TestCase):
    def test_not_all_rows_share_the_same_denominator(self):
        for n in (14, 30):
            delta = {"n": n, "interval": [-0.5, 0.75], "delta": 1 / n}
            value = chart.point(2, 3, delta)
            self.assertEqual(value, (n, 2, 3, 1 / n, -0.5, 0.75))
            with self.assertRaises(ValueError):
                chart.point(3, 2, delta)
            with self.assertRaises(ValueError):
                chart.point(2, 3, delta | {"interval": [-1, 1.1]})
            with self.assertRaises(ValueError):
                chart.point(11, n + 1, delta)
        self.assertEqual([chart.pixel(v) for v in (-1, 0, 1)], [490, 712, 934])

    def test_plot_contains_all_contrasts_and_readable_values(self):
        pairs = {(a, b) for _, group in chart.BLOCKS for _, a, b in group}
        self.assertEqual(pairs, set(PAIRS) | {("control", "selected")})
        data = {
            (a, b): (14 if a == "control" else 30, 7, 7, 0, -0.25, 0.25)
            for a, b in pairs
        }
        svg = ElementTree.fromstring(chart.draw(data))
        self.assertEqual(len(svg.findall(".//{*}circle")), 11)
        self.assertEqual("".join(svg.itertext()).count("7 → 7"), 11)
        body = chart.draw(data)
        self.assertIn("14", body)
        self.assertNotIn("-0.0", body)
