import unittest

import known


class SampleTests(unittest.TestCase):
    def test_evenly_spaced_offsets_avoid_extremes(self):
        self.assertEqual(known.offsets(1000, 4), [125, 375, 625, 875])

    def test_absent_target_and_no_hits_are_zero(self):
        self.assertEqual(known.rank("x", []), 0)
        self.assertEqual(known.rank("x", ["y"]), 0)
        self.assertEqual(known.rank("x", ["a", "x"]), 2)

    def test_compares_the_entire_order_not_only_first_hit(self):
        self.assertNotEqual(
            known.order_digest(["a", "b"]), known.order_digest(["a", "c"])
        )
        self.assertNotEqual(
            known.order_digest(["a", "b"]), known.order_digest(["b", "a"])
        )
