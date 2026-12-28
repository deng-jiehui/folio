"""检查实际 SSE 事件的配对、引用及敏感凭据边界。"""

import json
import unittest

import dialog


def packet(kind, **kwargs):
    obj = {"request_id": "test", **kwargs}
    return f"event: {kind}\ndata: {json.dumps(obj)}\n\n"


class DialogTests(unittest.TestCase):
    def test_partial_output_does_not_count_as_success(self):
        with self.assertRaises(ValueError):
            dialog.parse(packet("prose", text="未结束"), "test")
        with self.assertRaises(ValueError):
            dialog.parse(packet("done", code="ok"), "other")

    def test_follow_up_token_is_kept_out_of_results(self):
        stream = (
            packet("status", text="加载")
            + packet("prose", text="甲")
            + packet("prose", text="乙")
            + packet("done", code="ok", mode="chat", continuation="private")
        )
        answer, token = dialog.parse(stream, "test")
        self.assertEqual(answer["text"], "甲乙")
        self.assertEqual(token, "private")
        self.assertNotIn("private", str(answer))

    def test_citation_checks_link_version_paragraph_and_quote(self):
        src = {
            "number": 1,
            "post_id": "a",
            "revision": 3,
            "anchor": "L3",
            "quote": "原始语句",
            "url": "/post/a?revision=3#L3",
        }
        para = {"text": "原始语句", "citations": [1]}
        blocks = {"L3": "可核实的原始语句"}
        self.assertTrue(dialog.matches(src, para, blocks))
        for key, value in (("revision", 2), ("number", 2), ("quote", "臆造")):
            self.assertFalse(dialog.matches({**src, key: value}, para, blocks))
        self.assertFalse(dialog.matches(src, para, {"L3": "同一行但已更改"}))

    def test_pool_includes_anchor_and_no_top_six_or_duplicates(self):
        pages = {"en": ["z", "b", "c", "d", "e", "f"], "zh": ["b", "z"]}
        ids = dialog.pool("one", "source", pages)
        self.assertCountEqual(ids, ["source", "z", "b", "c", "d", "e"])
        self.assertEqual(
            ids, dialog.pool("one", "source", {"zh": pages["zh"], "en": pages["en"]})
        )

    def test_chinese_is_a_separate_follow_up_study(self):
        topics = [{"key": "V1", "queries": {"zh": "中文", "mix": "混合", "en": "en"}}]
        self.assertEqual(
            list(dialog.sessions("chinese", topics)), [("V1-zh", ["中文"])]
        )
        self.assertEqual(len(list(dialog.sessions("facts", topics))), 2)
