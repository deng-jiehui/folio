"""原文、锚点和首屏文章必须同时相同。"""

import unittest

import language_auto as auto
import language_pairs as study


class AutomaticExcerpt(unittest.TestCase):
    def test_earliest_failed_gate_and_identity(self):
        item = {
            "rank": 2,
            "digest": "a" * 64,
            "anchor": "L19",
            "title": 5,
            "body": 2,
            "weight": 0.2,
        }
        quote = {"sha": item["digest"], "anchor": "L19"}
        self.assertEqual(auto.stage(2, quote, [item], item), "picked")
        self.assertEqual(auto.stage(2, quote, [item], None), "outranked")
        self.assertEqual(auto.stage(1, quote, [item], item), "missing")
        self.assertEqual(
            auto.stage(2, quote | {"sha": "b" * 64}, [item], item), "missing"
        )
        self.assertEqual(
            auto.stage(2, quote | {"anchor": "L1"}, [item], item), "missing"
        )
        for label, changes in [
            ("title", {"title": -6, "body": -4}),
            ("body", {"body": -4}),
            ("combined", {"title": -3, "body": 0}),
        ]:
            self.assertEqual(auto.stage(2, quote, [item | changes], None), label)

    def test_schedule_keeps_failures_and_reuses_only_identical_inputs(self):
        jobs, stages = auto.plan()
        known = {study.fingerprint(x): x for x in study.experiment()}
        self.assertEqual(len(jobs), 30)
        self.assertEqual(len(stages), 14)
        self.assertEqual(sum(len(val) for val in stages.values()), 20)
        self.assertEqual(sum(bool(x["note"]) for x in jobs), 8)
        extra = auto.schedule()
        self.assertEqual(len(extra), 6)
        for item in extra:
            self.assertNotIn(study.fingerprint(item), known)
            self.assertEqual(
                known[study.fingerprint(item | {"note": ""})]["arm"], "short"
            )

    def test_offline_merge_keeps_the_two_denominators_separate(self):
        import language_report as report

        # 用真实题序和独立的模拟输出检验聚合逻辑，不需要旧本机模型的样本。
        cohort = [
            {
                "key": t["key"],
                "arm": t["arm"],
                "request": study.fingerprint(t),
                "mode": "chat",
                "event": "done",
                "code": "ok",
                "text": "计分用的独立样例",
            }
            for t in study.experiment()
        ]
        before = {
            "rows": cohort,
            "profile": {"model": study.MODEL, "server": "fixture"},
            "end": "fixed",
        }
        previous = {
            auto.uid(row): {"issue": "ok", "facts": "++", "why": "仅测试。"}
            for row in cohort
        }
        rows = [
            {
                "key": item["key"],
                "arm": "auto",
                "at": before["end"],
                "request": study.fingerprint(item),
                "event": "failure",
                "code": "incomplete",
                "mode": "chat",
                "text": "仅测试不完整输出是否保留在分母",
            }
            for item in auto.schedule()
        ]
        run = {"profile": before["profile"], "rows": rows, "end": before["end"]}
        marks = {
            auto.uid(r): {"facts": "--", "issue": "incomplete", "why": "仅测试。"}
            for r in rows
        }
        metrics = auto.score(before, run, previous, marks)
        self.assertEqual(metrics["errors"], 6)
        self.assertEqual(metrics["changes"]["short->auto"]["n"], 30)
        self.assertEqual(metrics["changes"]["auto_subset->archive"]["n"], 14)
        self.assertEqual(sum(metrics["counts"].values()), 20)
        self.assertEqual(metrics["sources"]["V4"], "archive")
        self.assertEqual(metrics["sources"]["D5"], "archive")
        self.assertEqual(metrics["sources"]["S4"], "auto")
        self.assertEqual(metrics["sources"]["L5"], "short")
        with self.assertRaises(ValueError):
            auto.score(before, run, previous, {})
        with self.assertRaises(ValueError):
            auto.score(before, run | {"rows": rows[1:]}, previous, marks)
        overview = report.auto_table(metrics)
        self.assertIn("/14", overview)
        self.assertIn("/30", overview)
        self.assertEqual(overview.count("→"), 3)
        self.assertIn("未展示", report.auto_lines(metrics))
        self.assertIn(
            "[D3](#d3) | 已选中 / 未展示 | 部分重合",
            report.auto_lines(metrics),
        )

    def test_mismatched_source_is_rejected(self):
        trace = {r["key"]: r for r in study.load(auto.PAGES)["rows"]}
        row = next(r for r in study.load(auto.PAGES)["rows"] if r["sources"])
        chosen = trace[row["key"]]
        self.assertEqual(auto.selected(row, chosen), row["sources"][0]["quote"])
        with self.assertRaises(ValueError):
            auto.selected(row | {"checks": [False]}, chosen)
        with self.assertRaises(ValueError):
            auto.selected(row | {"ids": ["fake"] * 10}, chosen)
        with self.assertRaises(ValueError):
            auto.selected(
                row | {"sources": [row["sources"][0] | {"quote": "替换"}]}, chosen
            )
