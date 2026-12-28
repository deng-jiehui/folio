"""短批次总用时、错题和选段摘要的复核。"""

import unittest

from blog_replay import digest_block
from repeat import stats
from runtime import sha


class Diagnostics(unittest.TestCase):
    def test_pooled_speed_is_not_average_of_rates(self):
        ok = {"ms": 500, "rank": 5, "cn": True, "ranked": True}
        slow = {**ok, "ms": 501, "ranked": False}
        fail = {**slow, "rank": 0, "error": "timeout", "ms": 5000}
        data = stats(
            [
                {"seconds": 1, "rows": [ok, ok]},
                {"seconds": 5, "rows": [slow, fail]},
            ]
        )
        self.assertEqual(data["n"], 4)
        self.assertEqual(data["errors"], 1)
        self.assertEqual(data["hit5"], 3)
        self.assertEqual(data["ranked"], 2)
        self.assertEqual(data["fast5"], 2)
        self.assertEqual(data["p95_ms"], 5000)
        self.assertEqual(data["rps"], 0.5)

    def test_empty_selection(self):
        value = digest_block(
            {
                "labels": None,
                "topics": None,
                "selected": None,
                "digest": sha("[]"),
            }
        )
        self.assertEqual(value["sources"], [])

    def test_replay_rejects_changed_anchor_and_hides_text(self):
        source = {
            "post_id": "p",
            "revision": 1,
            "anchor": "L9",
            "heading": "条件",
            "quote": "a<3 && b>1",
        }
        record = {
            "labels": [1],
            "topics": ["Go"],
            "selected": [source],
            "digest": sha(
                r'[[1,"Go","p",1,"L9","条件","a\u003c3 \u0026\u0026 b\u003e1"]]'
            ),
        }
        self.assertNotIn(source["quote"], str(digest_block(record)))
        source["anchor"] = "L8"
        with self.assertRaises(ValueError):
            digest_block(record)


if __name__ == "__main__":
    unittest.main()
