"""区分归档模板命中和真实内容中的偶然重合。"""

import unittest

import language


class LanguageTests(unittest.TestCase):
    def test_offsets_and_domains(self):
        body = (
            '正文数据\n```go\nfmt.Println("发送")\n```\n// 接收\n'
            "[原问题](https://stackoverflow.com/q/1)\n\n---\n\n"
            "节选自 Stack Overflow 公开归档，已转换格式。"
        )
        self.assertEqual(language.origin(body, "正文<em>数据</em>"), "body")
        self.assertEqual(
            language.origin(body, 'fmt.Println("<em>发送</em>")'), "example"
        )
        self.assertEqual(language.origin(body, "// <em>接收</em>"), "example")
        self.assertEqual(language.origin(body, "已<em>转换</em>格式"), "credit")
        self.assertEqual(language.origin(body, "[原<em>问题</em>]"), "credit")

    def test_ambiguous_and_missing_do_not_count_as_success(self):
        self.assertEqual(language.origin("词，词。", "<em>词</em>"), "unknown")
        self.assertEqual(language.origin("代码", "代码"), "unknown")
        self.assertEqual(language.origin("例子", "<em>没有</em>"), "unknown")

    def test_full_highlight_and_reference_group(self):
        src = "x < y 的正文。\n\n[原问题](https://stackoverflow.com/q/1)"
        text = "x &lt; y 的<em>正文</em>。\n\n[原<em>问题</em>]"
        self.assertEqual(language.origin(src, text), "mixed")
