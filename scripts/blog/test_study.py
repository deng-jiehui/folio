"""用纯内存夹具核对成对样本、缺证处理、乱序与逐题总计。"""

import tempfile
import unittest
from pathlib import Path

from blog_cases import ARMS, cases, pairs, search_cases
from rate import anonymous, grades
from runtime import sha
from summary_metrics import answers, search_metrics

# isort: split
from known import order_digest
from local import save


class Study(unittest.TestCase):
    def test_complete_offline_cycle(self):
        raw = {
            "rows": [],
            "elapsed_s": 300.0,
            "activity": {"limit": 6, "n": 292, "interval": 0.83, "peak": 1},
        }
        timing = {"limit": 6, "interval": 0.83, "observations": []}
        for i, (arm, q) in enumerate(pairs(cases())):
            refused = q.family == "unknown"
            timing["observations"].append(
                {"key": f"{arm}/{q.key}", "begin": 2 * i, "end": 2 * i + 1}
            )
            raw["rows"].append(
                {
                    "arm": arm,
                    "key": q.key,
                    "event": "done",
                    "code": "insufficient" if refused else "ok",
                    "mode": "chat",
                    "text": "" if refused else "测试回答 " + q.key,
                    "timings": {"model_calls": int(not refused), "searches": 1},
                    "prose_ms": None if refused else 700,
                    "source_ms": None,
                    "total_ms": 850,
                    "refs": (
                        [
                            {
                                "sha": sha(q.cluster),
                                "ok": True,
                                "quote": q.cluster,
                                "post": q.post,
                                "anchor": "L1",
                                "revision": 1,
                            }
                        ]
                        if q.post
                        else []
                    ),
                }
            )
        views = anonymous(raw)
        self.assertEqual(len(views["answers"]), 136)
        self.assertEqual(len(views["snippets"]), 66)
        self.assertTrue(all("arm" not in row for row in views["answers"].values()))
        notes = {
            "answers": {
                key: {"mark": "1" * len(v["facts"])}
                for key, v in views["answers"].items()
            },
            "snippets": {key: "10" for key in views["snippets"]},
        }
        with tempfile.TemporaryDirectory() as d:
            root = Path(d)
            save(root / "answers.json", raw)
            save(root / "activity.json", timing)
            save(root / "ratings.json", notes)
            table = answers(root, intervals=False)
        for group in ARMS:
            self.assertEqual(table["technical"][group]["strict"], 126)
            self.assertEqual(table["technical"][group]["grounded"], 126)
            self.assertEqual(table["unknown"][group]["strict"], 10)
            self.assertEqual(table["all"][group]["quality"]["4"], 136 / 146)
        bad = {**raw, "rows": raw["rows"][1:]}
        with self.assertRaises(ValueError):
            grades(bad, notes)
        raw["rows"][0]["text"] = "替换正文"
        raw["rows"][0]["code"] = "ok"
        raw["rows"][0]["timings"]["model_calls"] = 1
        with self.assertRaises(ValueError):
            grades(raw, notes)

    def test_full_rank_cycle_and_tamper(self):
        data = {k: [] for k in ARMS}
        for i, (arm, q) in enumerate(pairs(search_cases())):
            view = {
                "ms": 4,
                "rank": 1,
                "hits": 1,
                "order": order_digest([q.post]),
                "ranked": False,
            }
            data[arm].append(
                {
                    "key": q.key,
                    "sequence": i,
                    "items": [q.post],
                    "equal": True,
                    "first": view,
                    "repeat": dict(view),
                }
            )
        result = search_metrics(data, intervals=False)
        self.assertEqual(result["technical"]["before"]["hit5"], 126)
        self.assertEqual(result["transfer"]["after"]["ndcg10"], 1.0)
        data["after"][0]["first"]["rank"] = 3
        with self.assertRaises(ValueError):
            search_metrics(data, intervals=False)

    def test_shard_stats_reject_restart(self):
        from rank_experiment import difference

        before = {"hit_count": 10, "miss_count": 8, "query_total": 20}
        after = {"hit_count": 15, "miss_count": 13, "query_total": 22}
        self.assertEqual(difference(before, after)["hit_count"], 5)
        self.assertRaises(ValueError, difference, after, before)

    def test_live_probe_records_overlap_without_answer(self):
        from rank_experiment import transport_check

        result = transport_check(
            "mock", 0, clock=iter([101, 151]).__next__, reach=lambda _: True
        )
        self.assertTrue(result["ok"])
        self.assertEqual(result["begin_ms"], 101)
        self.assertEqual(result["end_ms"], 151)
        self.assertNotIn("host", result)
