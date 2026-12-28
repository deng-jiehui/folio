"""诊断材料与模型请求的来源和顺序必须可审计。"""

import unittest

from rag_ablate import base_jobs, design, fingerprint
from rag_counter import check_sequence


class DiagnosticTest(unittest.TestCase):
    def test_only_fixed_input_and_single_output(self):
        packets = {x["key"] + "-zh.1": [] for x in base_jobs()}
        rows = [
            {
                "arm": x["arm"],
                "key": x["key"],
                "request": fingerprint(x),
                "event": "done",
                "code": "ok",
                "mode": "chat",
                "text": "正文",
                "at": "time",
                "ms": 1,
                "completion_tokens": 12,
            }
            for x in design(packets)
        ]
        check_sequence(rows, packets)
        with self.assertRaises(ValueError):
            check_sequence(rows[:-1], packets)
        with self.assertRaises(ValueError):
            check_sequence(rows[::-1], packets)
        rows[1]["reasoning"] = "不得保存"
        with self.assertRaises(ValueError):
            check_sequence(rows, packets)
