"""不混淆前五命中、最终答对和给足资料后仍然答错。"""

import unittest

import language_report as report
from language_pairs import ARMS


class ReportTests(unittest.TestCase):
    def test_paths_do_not_treat_selected_as_supported(self):
        search = {s: {"hit": 1, "direct": int(s == "zh_none")} for s in ARMS[:4]}
        segments = {
            s: {"selected": 1, "supports": int(s == "en_none")} for s in ARMS[:4]
        }
        self.assertEqual(
            report.columns(search, segments),
            ["部分 / 部分", "直解 / 部分", "无据 / 无据", "无据 / 有据"],
        )
        segments["zh_none"].update(selected=0, supports=1)
        with self.assertRaises(ValueError):
            report.columns(search, segments)

    def test_distinguish_clean_minor_and_extra_error(self):
        import language_pairs as study
        from holdout import uid

        rows = [
            {"key": k, "text": k, "code": "ok", "mode": "chat", "event": "done"}
            for k in ("P1", "P2", "P3", "P4")
        ]
        marks = {
            uid(row): {"facts": facts, "issue": issue, "why": "仅测试口径。"}
            for row, facts, issue in zip(
                rows,
                ("++", "++", "++", "+x"),
                ("ok", "minor", "false", "false"),
                strict=True,
            )
        }
        result = study.with_details(rows, marks)
        self.assertEqual(result["passed"], 2)
        self.assertEqual(result["clean"], 1)
        self.assertEqual(result["extra_errors"], 1)
        self.assertEqual(result["points"], 7)

    def test_empty_post_pool_cannot_give_a_direct_hit(self):
        with self.assertRaises(ValueError):
            report.display_pair(
                {"hit": 0, "direct": 1}, "hit", "direct", ("0", "1", "2")
            )

    def test_find_failures_with_and_without_reference(self):
        def make(values):
            return dict(zip(ARMS, values, strict=True))

        flags = {
            "A": make([0, 0, 0, 0, 1, 1, 1, 1]),
            "B": make([1, 1, 1, 1, 0, 0, 0, 0]),
            "C": make([0, 1, 1, 0, 0, 1, 1, 0]),
        }
        self.assertEqual(report.failures(flags), (["A"], ["B"], []))
        with self.assertRaises(ValueError):
            report.failures({"A": {"short": 1}})

    def test_effects_average_by_intent_before_resampling(self):
        def flags(values):
            return dict(zip(ARMS, values, strict=True))

        study = {
            "A": flags([0, 0, 1, 0, 1, 1, 0, 1]),
            "B": flags([1, 0, 0, 1, 0, 0, 0, 0]),
        }
        effects = report.effects(study)
        self.assertEqual(effects["question"]["n"], 2)
        self.assertAlmostEqual(effects["question"]["delta"], 1 / 6)
        self.assertAlmostEqual(effects["material"]["delta"], -1 / 4)
        self.assertAlmostEqual(effects["reference"]["delta"], -1 / 8)
        self.assertEqual(effects["question"]["same"], 1)
        self.assertEqual(effects["reference"]["win"], 1)
        self.assertEqual(effects["reference"]["loss"], 1)
        with self.assertRaises(ValueError):
            report.effects({"C": {**study["B"], "zh_none": -1}})
        with self.assertRaises(ValueError):
            report.effects({"A": {}})

    def test_repeat_table_gives_both_counts_and_changes(self):
        row = {
            "first": {"n": 30, "passed": 15},
            "second": {"n": 30, "passed": 17},
            "identical": 14,
            "changed": ["A", "B", "D", "E"],
        }
        result = report.repeat_table({"zh_none": row})
        self.assertIn("15/30", result)
        self.assertIn("17/30", result)
        self.assertIn("14/30", result)
        self.assertIn("26/30", result)
        self.assertIn("A、B、D、E", result)
        with self.assertRaises(ValueError):
            report.repeat_table({"zh_none": row | {"identical": 28}})

    def test_ties_do_not_disappear(self):
        left = {"A": 0, "B": 1, "C": 0, "D": 1}
        right = {"A": 1, "B": 0, "C": 0, "D": 1}
        self.assertEqual(report.paired_cells(left, right), [1, 1, 1, 1])
        with self.assertRaises(ValueError):
            report.paired_cells(left, {"A": 1})
        with self.assertRaises(ValueError):
            report.paired_cells(left, right | {"C": 2})

    def test_clean_judgment_and_overclaim_separated(self):
        row = {"text": "答复", "code": "ok", "mode": "chat", "event": "done"}
        mark = {"facts": "++", "issue": "minor", "why": "略有不精确。"}
        self.assertTrue(report.grade(row, mark).startswith("过"))
        self.assertTrue(report.grade(row, mark | {"issue": "false"}).startswith("失"))
        self.assertTrue(report.grade(row | {"event": "failure"}, mark).startswith("失"))


class CaptureRoundTrip(unittest.TestCase):
    def test_community_subset_and_general_scores_stay_separate(self):
        import contextlib
        import io
        import tempfile
        from pathlib import Path
        from unittest.mock import patch

        import language_pairs as study
        from holdout import uid

        fake_profile = {"model": study.MODEL, "server": "test-endpoint"}
        fake_answer = {
            "choices": [{"message": {"content": "占位"}, "finish_reason": "stop"}]
        }
        with tempfile.TemporaryDirectory() as folder:
            base = Path(folder)
            dest = base / "batch.json"
            with (
                patch.object(study, "profile", return_value=fake_profile),
                patch.object(study, "request_model", return_value=fake_answer) as model,
                contextlib.redirect_stdout(io.StringIO()),
            ):
                study.capture(base / "tmp", dest, None)
                self.assertEqual(model.call_count, 254)
                with self.assertRaises(ValueError):
                    study.capture(base / "tmp", dest, None)
                study.capture(base / "tmp", base / "verified.json", None)
                self.assertEqual(model.call_count, 254)
            data = study.load(dest)["rows"]
            marks = {
                uid(row): {"facts": "+-", "issue": "missing", "why": "仅测试流程。"}
                for row in data
            }
            self.assertEqual(len(marks), 30)
            grades = base / "marks.json"
            study.save(grades, marks)
            measures = study.score(dest, grades)
            self.assertEqual(measures["archive"]["control"]["n"], 14)
            self.assertEqual(measures["archive"]["selected"]["n"], 14)
            self.assertEqual(len(measures["answers"]), 8)
            self.assertEqual(measures["answers"]["short"]["n"], 30)
            output = report.complete(data, marks, measures)
            self.assertEqual(output.count("简问加真实社区摘录"), 14)
            self.assertEqual(output.count("仅测试流程。"), 254)
