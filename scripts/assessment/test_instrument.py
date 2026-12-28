import unittest

import instrument

needs_history = unittest.skipUnless(
    (instrument.ROOT / ".git").exists(), "仅 Git 仓库可还原历史版本"
)


class OverlayTests(unittest.TestCase):
    def test_reject_ambiguous_replacements(self):
        for text in ("none", "x x"):
            with self.assertRaises(ValueError):
                instrument.change(text, "x", "y")
        self.assertEqual(instrument.change("o x", "x", "y"), "o y")

    def test_observation_is_not_part_of_normal_build(self):
        files = instrument.sources("current", False)
        self.assertEqual(files, {})
        observed = instrument.sources("current", True)
        self.assertIn("trace.Begin", observed["internal/search/handler.go"])
        self.assertIn("trace.Pool", observed["internal/post/feed.go"])
        self.assertIn("trace.Missing", observed["internal/feed/service.go"])
        self.assertIn("trace.Took", observed["internal/search/service.go"])
        self.assertIn("X-Lab-Us", observed["scripts/scale/bench/workload.go"])
        self.assertNotIn("X-Lab-Us", instrument.read("internal/search/handler.go"))

    @needs_history
    def test_each_experiment_changes_only_one_factor(self):
        for option in ("baseline", "totals", "cache", "both", "nohighlight"):
            files = instrument.sources(option, False)
            dsl = files["internal/search/service.go"].split("func latestQuery", 1)[0]
            pair = files["internal/search/pair.go"]
            self.assertEqual("RequestCache:" in pair, option in ("cache", "both"))
            self.assertEqual("track_total_hits" in dsl, option in ("totals", "both"))
            self.assertEqual(
                'delete(query, "highlight")' in pair, option == "nohighlight"
            )

    @needs_history
    def test_historical_search_does_not_compile_the_new_ranking_path(self):
        if not (instrument.ROOT / "internal/search/titles.go").exists():
            self.skipTest("早期版本没有标题索引")
        files = instrument.sources("baseline", True)
        self.assertEqual(files["internal/search/titles.go"].strip(), "package search")
        self.assertNotIn("resp.ranking", files["internal/search/candidates.go"])
        self.assertNotIn("selection.TitleRanked", files["internal/answer/engine.go"])

    @needs_history
    def test_connection_experiments(self):
        for v in ("transport", "drain", "sqlidle", "ports"):
            files = instrument.sources(v, False)
            infra = files["internal/infra/deps.go"]
            util = files["internal/esutil/esutil.go"]
            self.assertEqual(
                "MaxIdleConnsPerHost" in infra, v in ("transport", "ports")
            )
            self.assertEqual("io.Copy(io.Discard" in util, v in ("drain", "ports"))
            self.assertEqual(
                "SetMaxIdleConns(cfg.MySQL.MaxOpenConns)" in infra,
                v in ("sqlidle", "ports"),
            )

    @needs_history
    def test_legacy_config_is_pinned_to_original_ten_idle_connections(self):
        files = instrument.sources("baseline", False)
        self.assertIn("SetMaxIdleConns(10)", files["internal/infra/deps.go"])
        self.assertNotIn("highlightCache", files["internal/search/service.go"])

    def test_wider_pool_changes_only_pool_limits(self):
        files = instrument.sources("pool40", False)
        self.assertEqual(list(files), [instrument.INFRA])
        src = files[instrument.INFRA]
        self.assertIn("db.SetMaxOpenConns(40)", src)
        self.assertIn("db.SetMaxIdleConns(40)", src)
