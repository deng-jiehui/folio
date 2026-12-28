"""核对逐题附录的表格和评分符号。"""

import unittest

from casebook import citation_label, code_label, page_label, text


class CaseBookTests(unittest.TestCase):
    def test_verbatim_render_does_not_execute_markdown(self):
        from casebook import verbatim

        raw = "~~~go\n<example>\n~~~\n\n# 不改标题"
        lines = verbatim(raw)
        self.assertTrue(all(line.startswith("    ") for line in lines if line))
        self.assertEqual("\n".join(item[4:] for item in lines), raw)

    def test_code_supplement_stays_separate(self):
        first = {"status": "rejected", "tests": [False] * 5}
        second = {"source": "supplement", "tests": [True] * 4 + [False]}
        self.assertEqual(code_label(first, second), "拦截，补验 4/5")
        second["source"] = "unverified"
        self.assertEqual(code_label(first, second), "拦截")

    def test_mode_row_distinguishes_latency_and_scoring(self):
        from casebook import mode_row

        data = {
            "facts": {"strict": 31, "n": 60},
            "zh": {"strict": 13, "n": 30},
            "context": {"complete": 9, "without_conflict": 7, "n": 10},
            "latency": {"first_p50_ms": 1578, "p95_ms": 9867},
        }
        extra = {"passed": 8, "n": 18}
        self.assertEqual(
            mode_row("推理 384", data, extra),
            ["推理 384", "13/30", "31/60", "8/18", "9/10", "7/10", "1.58", "9.87"],
        )

    def test_table_cells(self):
        self.assertEqual(text("这行|含表格\n分隔"), "这行&#124;含表格 分隔")
        self.assertEqual(citation_label([]), "无")
        self.assertEqual(citation_label([1, 2]), "1、2")

    def test_different_hit_grades(self):
        self.assertEqual(page_label({"direct": 1, "hit": 1}), "直解")
        self.assertEqual(page_label({"direct": 0, "hit": 1}), "部分")
        self.assertEqual(page_label({"direct": 0, "hit": 0}), "未中")

    def test_code_never_maps_rejection_to_wrong_output(self):
        self.assertEqual(code_label({"status": "rejected", "tests": [False]}), "拦截")
        self.assertEqual(code_label({"status": "ran", "tests": [True, False]}), "1/2")


class ExtraTests(unittest.TestCase):
    def test_held_out_reasons_follow_record_order(self):
        import casebook
        from holdout import uid

        example = {"key": "H02", "prompt": "一个问题", "source": "https://example.org"}
        row = example | {"text": "正文", "mode": "chat", "event": "done", "code": "ok"}
        marks = {uid(row): {"facts": "++", "issue": "false", "why": "示例有误"}}
        values = casebook.extra_row(example, [row], marks)
        self.assertEqual(values[0], "H02")
        self.assertIn("一个问题", values[1])
        self.assertIn("https://example.org", values[1])
        self.assertEqual(values[2], "失 · 示例有误")
        with self.assertRaises(ValueError):
            casebook.extra_row(example, [row | {"key": "H03"}], marks)
