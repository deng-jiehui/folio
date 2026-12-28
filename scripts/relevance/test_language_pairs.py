"""固定输入、证据及对照条件。"""

import copy
import unittest

import language_pairs as language


class LanguageTests(unittest.TestCase):
    def test_balanced_pairs_and_order(self):
        rows = language.schedule()
        self.assertEqual(rows, language.schedule())
        self.assertEqual(len(rows), 240)
        self.assertEqual(len({(r["key"], r["arm"]) for r in rows}), 240)
        prompts = [r["question"] for r in rows]
        self.assertFalse(any("严格" in q or "评分" in q for q in prompts))
        for pos in range(0, len(rows), 8):
            block = rows[pos : pos + 8]
            self.assertEqual(len({r["key"] for r in block}), 1)
            self.assertEqual({r["arm"] for r in block}, set(language.ARMS))

    def test_same_notes_and_language_only(self):
        cases = {r["arm"]: r for r in language.schedule()[:8]}
        for suffix in ("none", "en", "zh"):
            zh, en = cases["zh_" + suffix], cases["en_" + suffix]
            self.assertNotEqual(zh["question"], en["question"])
            self.assertEqual(zh["note"], en["note"])
            a, b = (language.payload(x) for x in (zh, en))
            for message, rec in zip([a, b], [zh, en], strict=True):
                user = message["messages"][1]
                user["content"] = user["content"].replace(rec["question"], "Q")
            self.assertEqual(a, b)
            self.assertEqual(bool(zh["note"]), suffix != "none")
        self.assertTrue(
            cases["domain"]["question"].endswith(cases["short"]["question"])
        )
        self.assertEqual(cases["en_none"]["question"], cases["en_zh"]["question"])

    def test_no_excerpt_changes_only_json_contents(self):
        cases = {r["arm"]: r for r in language.schedule()[:8]}
        for lang in ["zh", "en"]:
            bodies = []
            for reference in ["none", "en", "zh"]:
                p = language.payload(cases[f"{lang}_{reference}"])
                lines = p["messages"][1]["content"].splitlines()
                if reference == "none":
                    self.assertEqual(lines[1], "[]")
                bodies.append(lines[:1] + lines[2:])
            self.assertEqual(bodies[0], bodies[1])
            self.assertEqual(bodies[0], bodies[2])

    def test_hidden_reasoning_never_exported(self):
        msg = {"content": "结论", "reasoning_content": "内部", "extra": "不导出"}
        reply = {"choices": [{"finish_reason": "stop", "message": msg}]}
        row = language.result(reply)
        self.assertEqual(row["text"], "结论")
        self.assertEqual(row["code"], "ok")
        self.assertNotIn("内部", str(row))
        reply["choices"][0]["finish_reason"] = "length"
        self.assertNotEqual(language.result(reply)["code"], "ok")
        msg["content"] = "<think>内部</think>不应记录"
        with self.assertRaises(ValueError):
            language.result(reply)

    def test_no_replacement_or_dropped_rows(self):
        jobs = language.experiment()
        rows = [
            {
                "key": item["key"],
                "arm": item["arm"],
                "request": language.fingerprint(item),
            }
            for item in jobs
        ]
        language.validate(rows)
        for bad in [rows[:-1], rows[::-1], rows + rows[-1:]]:
            with self.assertRaises(ValueError):
                language.validate(bad)
        bad = copy.deepcopy(rows)
        bad[0]["request"] = "不同输入"
        with self.assertRaises(ValueError):
            language.validate(bad)


class ActualNotesTests(unittest.TestCase):
    def test_real_notes_only_for_all_top_five_direct_hits(self):
        records = language.experiment()
        self.assertEqual(len(records), 254)
        self.assertEqual(
            [r for r in records if r["arm"] != "archive"], language.schedule()
        )
        targets = [x for x in records if x["arm"] == "archive"]
        original = {x["key"]: x["question"] for x in records if x["arm"] == "short"}
        self.assertEqual(len(targets), 14)
        self.assertEqual(len({x["key"] for x in targets}), 14)
        for row in targets:
            self.assertEqual(row["question"], original[row["key"]])
            self.assertNotIn("原问题", row["note"])
            self.assertNotIn("已脱敏", row["note"])
            self.assertTrue(0 < len(row["note"]) < 600)

    def test_blinded_reader_sees_only_whole_blocks(self):
        actual = language.experiment()
        start = [r for r in actual if r["key"] == actual[0]["key"]]
        self.assertEqual(language.completed(actual[: len(start) - 1]), [])
        self.assertEqual(language.completed(actual[: len(start) + 2]), start)
        self.assertEqual(language.completed(actual), actual)
