"""旧版复现材料必须同时符合新旧文件摘要。"""

import unittest

import prior
from compare import sha


class RestoreTests(unittest.TestCase):
    def test_patch_is_directional_and_bound(self):
        new = b"one\r\ntwo\nthree"
        old = b"one\r\nfirst\nsecond\r\nthree\n"
        change = prior.difference(new, old)
        self.assertEqual(prior.restore(new, change, sha(old)), old)
        with self.assertRaises(ValueError):
            prior.restore(new + b"\n", change, sha(old))
        with self.assertRaises(ValueError):
            prior.restore(new, change, sha(new))

    def test_both_versions_must_match_their_manifest(self):
        prior_files = prior.manifest()
        frozen = prior.manifest(prior.RELEVANCE)
        self.assertEqual(len(frozen), 196)
        self.assertLess(prior_files.keys(), frozen.keys())
        name = "internal/answer/archive.go"
        raw = b"original\n"
        field = {name: sha(raw)}
        with self.assertRaises(ValueError):
            prior.recover(field, {name: b"wrong\n"}, {})
        changed = b"modified\n"
        patch = {name: prior.difference(changed, raw)}
        files = prior.recover(field, {name: changed}, patch)
        self.assertEqual(files, {name: raw})
        with self.assertRaises(ValueError):
            prior.recover({}, {name: changed}, patch)

    def test_paths_must_remain_within_the_snapshot(self):
        for key in (
            "../unknown",
            "/temp",
            "unknown",
            r"D:\\etc",
            "internal/../outside",
        ):
            with self.assertRaises(ValueError):
                prior.relative(key)
        self.assertEqual(
            prior.relative("cmd/api/main.go").as_posix(), "cmd/api/main.go"
        )
