"""只复原试验用 API 源码，不动当前仓库。"""

import tempfile
import unittest
from pathlib import Path

import trial


class TrialTest(unittest.TestCase):
    def test_added_removed_changed_and_unchanged(self):
        with tempfile.TemporaryDirectory() as path:
            root = Path(path)
            now = root / "now"
            old = root / "old"
            for tree in (now, old):
                (tree / "internal/answer").mkdir(parents=True)
                (tree / "go.mod").write_bytes(b"module test\n")
                (tree / "internal/answer/omit_test.go").write_bytes(b"omit")
            (now / "internal/answer/new.go").write_bytes(b"new")
            (old / "internal/answer/old.go").write_bytes(b"old")
            (old / "internal/answer/chat.txt").write_bytes(b"old\r\n")
            (now / "internal/answer/chat.txt").write_bytes(b"new\n")
            plan = trial.capture(now, old)
            files = trial.materialize(now, plan)
            self.assertEqual(files, trial.inputs(old))
            self.assertEqual(len(files), 3)
            (now / "go.mod").write_bytes(b"module changed\n")
            with self.assertRaises(ValueError):
                trial.materialize(now, plan)

    def test_outside_path_rejected(self):
        self.assertFalse(trial.application("scripts/local.py"))
        self.assertFalse(trial.application("internal/../go.mod"))
        self.assertFalse(trial.application("internal/test/demo_test.go"))
        self.assertFalse(trial.application("internal/private.env"))
        self.assertTrue(trial.application("cmd/api/main.go"))
        self.assertTrue(trial.application("internal/answer/chat.txt"))
