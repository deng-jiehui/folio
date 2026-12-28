import unittest
from xml.etree import ElementTree

import chart


class ChartTests(unittest.TestCase):
    def test_equal_concurrency_and_visible_labels(self):
        def metric(num):
            return {"qps": num, "p95_ms": num / 2}

        pairs = {"hot-40": {"before": metric(200), "after": metric(400)}}
        mixed = {
            "50": {"a": metric(15), "b": metric(34)},
            "80": {"a": metric(50), "b": metric(86)},
        }
        svg = chart.render(pairs, mixed)
        root = ElementTree.fromstring(svg)
        self.assertEqual(root.tag, "{http://www.w3.org/2000/svg}svg")
        self.assertEqual(svg.count('class="bar"'), 12)
        self.assertIn(">400.0<", svg)
        self.assertIn(">7.5<", svg)
        self.assertLess(svg.index("50%"), svg.index("100%"))
        self.assertNotIn("<script", svg)
