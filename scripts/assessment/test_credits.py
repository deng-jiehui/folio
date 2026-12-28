import unittest

import credits


class AttributionTests(unittest.TestCase):
    def test_credit_uses_the_exact_section_when_an_answer_repeats_the_question(self):
        suffix = (
            " · 作者 · [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/)"
        )
        question = "[原问题](https://stackoverflow.com/q/102)" + suffix
        answer = "[原回答](https://stackoverflow.com/a/103)" + suffix
        blocks = [
            {"anchor": "L1", "text": "同一段代码"},
            {"anchor": "L3", "text": question},
            {"anchor": "L7", "text": "同一段代码", "heading": "回答 1"},
            {"anchor": "L9", "text": answer, "heading": "回答 1"},
        ]
        source = {"anchor": "L7", "heading": "回答 1", "quote": "一段代码"}
        self.assertEqual(credits.anchored_credit(blocks, source), answer)
        for change in ({"anchor": "L1"}, {"anchor": "L8"}, {"quote": "其他代码"}):
            with self.assertRaises(ValueError):
                credits.anchored_credit(blocks, source | change)
        blocks[3]["heading"] = "回答 2"
        with self.assertRaises(ValueError):
            credits.anchored_credit(blocks, source)

    def test_take_attribution_after_the_exact_excerpt(self):
        body = (
            "题意\n\n[原问题](https://stackoverflow.com/q/102) · 原提问者 · "
            "[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/)"
            "\n\n## 回答 1\n\n做法\n\n[原回答](https://stackoverflow.com/a/103)"
            " · 原回答者 · [CC BY-SA 4.0]"
            "(https://creativecommons.org/licenses/by-sa/4.0/)"
        )
        self.assertIn("/q/102", credits.credit(body))
        self.assertIn("/a/103", credits.credit(body, "做法"))
        for line in ("没有出现的引用", "4.0"):
            with self.assertRaises(ValueError):
                credits.credit(body, line)
