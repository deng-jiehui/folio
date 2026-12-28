"""核验候选摘要、原文选择及版次依赖。"""

import copy
import unittest

import rag_trace as trace


def example():
    doc = {
        "post_id": "test",
        "revision": 1,
        "anchor": "L3",
        "heading": "回答 1",
        "quote": "Keep <this> & remove that",
    }
    other = dict(doc, quote="Another example.", anchor="L8")
    return doc, other


class ContextTest(unittest.TestCase):
    def test_chosen_must_match_ordered_group(self):
        doc, other = example()
        rows = [
            dict(doc, group=1, topic="Go"),
            dict(other, group=2, topic="Go"),
        ]
        meta = {
            "archive_digest": trace.digest(rows),
            "archive_windows": 2,
            "archive_choice": 2,
        }
        record = {"sources": [other], "timings": meta}
        trace.agree(record, rows)
        changed = copy.deepcopy(rows)
        changed[0]["quote"] = "Not shown, but still required"
        with self.assertRaises(ValueError):
            trace.agree(record, changed)
        with self.assertRaises(ValueError):
            trace.agree(dict(record, sources=[doc]), rows)

    def test_two_scoped_original_sentences_must_keep_identity(self):
        first, second = example()
        items = [dict(first, group=1, topic="Go"), dict(second, group=2, topic="Go")]
        meta = {
            "archive_digest": trace.digest(items),
            "archive_windows": 2,
            "archive_choice": 1,
            "archive_secondary": 2,
        }
        trace.agree({"sources": [first, second], "timings": meta}, items)
        for field in ("post_id", "heading", "topic"):
            changed = [items[0], {**items[1], field: "另一篇"}]
            flags = {**meta, "archive_digest": trace.digest(changed)}
            with self.assertRaises(ValueError):
                trace.agree({"sources": changed, "timings": flags}, changed)
        for bad in ([first], [second, first], [first, first]):
            with self.assertRaises(ValueError):
                trace.agree({"sources": bad, "timings": meta}, items)

    def test_use_recorded_path_and_match_the_digest(self):
        doc, other = example()
        primary = [dict(doc, group=1, topic="Go")]
        extended = [dict(other, group=1, topic="Go")]
        item = {
            "sources": [doc],
            "timings": {
                "archive_digest": trace.digest(primary),
                "archive_windows": 1,
                "archive_choice": 1,
                "body_fallback": True,
            },
        }
        self.assertEqual(trace.recover(item, extended, primary), primary)
        # 如果实际加入正文，不能回头拿首屏填充缺失记录。
        item["timings"].update(body_fallback=False, body_added=1)
        with self.assertRaises(ValueError):
            trace.recover(item, extended, primary)

    def test_only_the_matching_part_of_the_chosen_group_may_be_displayed(self):
        first, second = example()
        items = [dict(x, group=1, topic="") for x in (first, second)]
        meta = {
            "archive_digest": trace.digest(items),
            "archive_windows": 1,
            "archive_choice": 1,
        }
        trace.agree({"sources": [second], "timings": meta}, items)
        for invalid in (
            [second, first],
            [first, first],
            [],
            [dict(second, quote="not in source")],
        ):
            with self.assertRaises(ValueError):
                trace.agree({"sources": invalid, "timings": meta}, items)

    def test_positions_and_boundaries(self):
        doc, other = example()
        a = dict(doc, group=1, topic="")
        b = dict(other, group=1, topic="")
        for bad in [
            [a, a],
            [a, dict(b, group=3)],
            [a, dict(b, heading="回答 2")],
            [a, dict(b, quote="a" * 289)],
            [a, dict(b, revision=2)],
        ]:
            with self.assertRaises(ValueError):
                trace.validate(bad)
        trace.validate([a, b])

    def test_scoring_same_piece_for_language_variants(self):
        doc, other = example()
        self.assertEqual(trace.part_id("P8-mix.1", doc), trace.part_id("P8-zh.1", doc))
        self.assertNotEqual(
            trace.part_id("P8-zh.1", doc), trace.part_id("P8-zh.1", other)
        )
        self.assertNotEqual(
            trace.part_id("P8-zh.1", doc), trace.part_id("P9-zh.1", doc)
        )
