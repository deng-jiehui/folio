import copy
import unittest

import check_results
import scores


class IntegrityTests(unittest.TestCase):
    def test_locations_must_match_query_order_and_frequency(self):
        info = scores.dataset("language")
        pool = scores.dataset("pool")
        check_results.locations(info, pool["cases"])
        altered = copy.deepcopy(info)
        altered["rows"][0]["id"] = "invalid"
        with self.assertRaises(ValueError):
            check_results.locations(altered, pool["cases"])
        info["counts"]["body"] += 1
        with self.assertRaises(ValueError):
            check_results.locations(info, pool["cases"])

    def test_cannot_lose_or_change_citation(self):
        record = check_results.read("credits")
        check_results.credits(record)
        key = next(iter(record["citations"]))
        record["citations"][key]["quote_sha"] = ""
        with self.assertRaises(ValueError):
            check_results.credits(record)
        del record["citations"][key]
        with self.assertRaises(ValueError):
            check_results.credits(record)

    def test_new_run_must_be_evaluated_from_its_own_directory(self):
        from pathlib import Path
        from tempfile import TemporaryDirectory

        import blend
        import performance

        with TemporaryDirectory() as path:
            for fn in (performance.analyze, blend.analyze):
                with self.assertRaises(FileNotFoundError):
                    fn(Path(path))

    def test_new_run_detects_rank_and_highlight_drift(self):
        pages = scores.dataset("pages-after")
        known = scores.dataset("known-after")
        pool = scores.dataset("pool-after")
        current = check_results.recheck(known, pages, pool)
        self.assertEqual(current["same_ranked_pages"], 3000)
        pages["rows"][0]["sha"] = "changed"
        known["rows"][0]["title"]["order"] = "changed"
        delta = check_results.recheck(known, pages, pool)
        self.assertEqual(delta["same_responses"], 262)
        self.assertEqual(delta["same_ranked_pages"], 2999)

    def test_empty_examples_match_both_runs_and_control(self):
        case = check_results.read("empty")
        self.assertEqual(check_results.empty_results(case), 2)
        for alteration in (
            {"phrase": "错词"},
            {"input_id": -1},
            {"positive_tokens": []},
            {"runs": ["blend-3a-50"]},
            {"sample_index": -1},
        ):
            with self.assertRaises(ValueError):
                check_results.empty_results({**case, **alteration})

    def test_rerun_code_has_exact_second_capture_and_same_observations(self):
        replayed = check_results.read("execution-after")
        check_results.code_rerun(replayed)
        replayed["capture"] = check_results.read("execution")["capture"]
        with self.assertRaises(ValueError):
            check_results.code_rerun(replayed)
