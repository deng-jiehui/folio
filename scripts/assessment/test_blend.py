import unittest

import blend


class BlendTests(unittest.TestCase):
    def test_hold_out_shards_and_rounds(self):
        words = [f"w{n}" for n in range(8960)]
        used = set()
        for pct in (50, 80):
            for k in range(1, 5):
                selected = blend.select(words, k, pct)
                self.assertEqual(len(selected), 3200 * (100 - pct) // 100)
                self.assertFalse(used.intersection(selected))
                used.update(selected)
        self.assertEqual(set(words), used)
        for k, pct in [(0, 50), (5, 80), (4, 60)]:
            with self.assertRaises(ValueError):
                blend.select(words, k, pct)
        with self.assertRaises(ValueError):
            blend.select(words[:-1], 1, 50)

    def test_overlay_only_appends_fixed_hot_terms(self):
        src = blend.source()
        self.assertIn('if *mode == "blend"', src)
        self.assertIn('queries("keyword")', src)
        self.assertIn("len(list) != 640", src)
        self.assertIn("len(list) != 1600", src)
        self.assertIn("seen[q]", src)

    def test_distinct_populations_and_missing_ids(self):
        samples = [[i, 13 if i < 640 else 2, 20, 200] for i in reversed(range(3200))]
        stats = blend.groups(samples, 80)
        self.assertEqual(stats["hot_p95_ms"], 2)
        self.assertEqual(stats["new_p95_ms"], 13)
        samples[0] = samples[1]
        with self.assertRaises(ValueError):
            blend.groups(samples, 80)
