"""未发出的续答保留在分母，已发出的回答不能跳过引文校验。"""

import unittest

import evaluate


class ReferenceTests(unittest.TestCase):
    def test_missing_followup_counts_with_zero_quotes(self):
        row = {
            "event": "failure",
            "text": "",
            "checks": [],
            "sources": [],
        }
        evaluate.validate_references(row)
        for edit in ({"text": "假回复"}, {"event": "done"}, {"checks": [True]}):
            with self.assertRaises(ValueError):
                evaluate.validate_references(row | edit)

    def test_real_answer_must_supply_matching_anchors(self):
        row = {
            "event": "done",
            "text": "答复",
            "sources": [{"number": 1}],
            "checks": [True],
            "paragraphs": [],
        }
        with self.assertRaises(ValueError):
            evaluate.validate_references(row)


class StageChecks(unittest.TestCase):
    @staticmethod
    def sets(hit):
        def row(lang, flag):
            return {"key": f"Q1-{lang}.1", "timings": {"title_ranked": flag}}

        return {
            "facts": [row("mix", hit), row("en", False)],
            "chinese": [row("zh", hit)],
        }

    def test_captures_determine_scoring_pool_instead_of_directory(self):
        for name, enabled, expected in (
            ("before", False, "before"),
            ("default", False, "lexical"),
            ("my_run", False, "lexical"),
            ("my_run", True, "after"),
        ):
            self.assertEqual(evaluate.stage_for(name, self.sets(enabled)), expected)

    def test_inconsistent_title_switch_is_not_a_complete_comparison(self):
        partial = self.sets(True)
        partial["chinese"] = self.sets(False)["chinese"]
        english = self.sets(True)
        english["facts"][1]["timings"]["title_ranked"] = True
        for name, data in (("before", self.sets(True)), ("x", partial), ("y", english)):
            with self.assertRaises(ValueError):
                evaluate.stage_for(name, data)


class PairedChecks(unittest.TestCase):
    def test_alternative_requires_clean_prose_and_success(self):
        items = [
            {"key": key, "event": "done", "code": "ok", "mode": mode}
            for key, mode in (("p", "chat"), ("q", "chat"), ("r", "extract"))
        ]
        marks = {
            key: {"facts": "++", "issue": issue}
            for key, issue in (("p", "ok"), ("q", "minor"), ("r", "ok"))
        }
        self.assertEqual(
            evaluate.choices(items, marks, clean=True), {"p": 1, "q": 0, "r": 0}
        )
        self.assertEqual(evaluate.choices(items, marks), {"p": 1, "q": 1, "r": 0})

    def test_paired_counts_preserve_individual_switches(self):
        # 同一意图两种问法一升一降，意图平均不变，仍要能看到两个方向的变化。
        before = {"p.1": 0, "q.1": 1, "r.1": 1, "s.1": 0}
        after = {"p.1": 1, "q.1": 0, "r.1": 1, "s.1": 0}
        self.assertEqual(
            evaluate.switches(before, after, list(before)),
            {
                "pass_both": 1,
                "fail_both": 1,
                "gained": ["p.1"],
                "lost": ["q.1"],
            },
        )
        with self.assertRaises(ValueError):
            evaluate.switches(before, after, ["r.1", "r.1"])


class BehaviorTests(unittest.TestCase):
    def test_report_execution_outcomes_without_changing_the_denominator(self):
        rows = [
            {"key": "one", "text": "```python\nfrom typing import List\n```"},
            {"key": "two", "text": "```python\ndef solve(x): return x\n```"},
            {"key": "three", "text": ""},
        ]
        data = {
            "one": {"status": "rejected", "tests": [False]},
            "two": {"status": "ran", "tests": [False]},
            "three": {"status": "unfinished", "tests": [False]},
        }
        report = evaluate.execution_details(rows, data)
        self.assertEqual(report["status"], {"ran": 1, "rejected": 1, "unfinished": 1})
        self.assertEqual(report["excluded_imports"], {"one": ["typing"]})
        self.assertEqual(report["failed_after_run"], ["two"])


class IncrementTests(unittest.TestCase):
    def test_generation_comparisons_use_the_same_application(self):
        from unittest.mock import patch

        runs = {k: k for k in ("direct", "modern", "reason", "basic")}
        with patch.object(evaluate, "compare_arms", side_effect=lambda a, b: (a, b)):
            groups = evaluate.contrasts(runs)
        for left, right in (
            ("direct", "modern"),
            ("modern", "reason"),
            ("direct", "reason"),
            ("basic", "reason"),
            ("basic", "modern"),
        ):
            self.assertEqual(groups[f"{left}_to_{right}"], (left, right))

    def test_only_registered_pairs_present_on_both_sides(self):
        from unittest.mock import patch

        with patch.object(evaluate, "compare_arms", return_value={"x": 1}) as compare:
            runs = {"default": 1, "hinted": 2, "unrelated": 3}
            result = evaluate.contrasts(runs)
            self.assertEqual(result, {"default_to_hinted": {"x": 1}})
            compare.assert_called_once_with(1, 2)
        self.assertEqual(evaluate.contrasts({"trial": None}), {})


class HintEffectTests(unittest.TestCase):
    def test_outside_changes_are_not_attributed_to_hint(self):
        before = {
            "cases": {"p-zh.1": 0, "q-zh.1": 1, "r-en.1": 0},
            "events": {"stack_hints": []},
        }
        after = {
            "cases": {"p-zh.1": 1, "q-zh.1": 0, "r-en.1": 1},
            "events": {"stack_hints": ["p-zh.1", "v.1"]},
        }
        contrast = evaluate.hint_effect(before, after)
        expected = contrast["with_hint"]
        self.assertEqual(expected["gained"], ["p-zh.1"])
        self.assertEqual(expected["lost"], [])
        self.assertEqual(contrast["without_hint"]["lost"], ["q-zh.1"])
        self.assertEqual(contrast["without_hint"]["gained"], ["r-en.1"])
        with self.assertRaises(ValueError):
            evaluate.hint_effect(after, before)
