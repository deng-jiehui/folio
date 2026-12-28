"""近似索引与精确近邻的重合度有上下界。"""

import unittest

from probe_width import overlap


class Width(unittest.TestCase):
    def test_query_coverage(self):
        gold = list(range(20))
        self.assertEqual(overlap(gold, list(range(64))), (20, True))
        self.assertEqual(overlap(gold, list(range(10, 74))), (10, False))
        self.assertRaises(ValueError, overlap, gold, [4] * 64)
        self.assertRaises(ValueError, overlap, gold, list(range(-1, 63)))
        self.assertRaises(ValueError, overlap, gold, list(range(54)))
