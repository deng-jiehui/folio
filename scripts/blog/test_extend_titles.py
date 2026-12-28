"""扩展索引必须验证原快照和版本，不得改动旧向量。"""

import hashlib
import json
import tempfile
import unittest
from pathlib import Path

import extend_titles as ext


class ReuseTitles(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.old = Path(work.name) / "old"
        self.new = self.old.with_name("extended")
        self.old.mkdir()
        self.new.mkdir()
        self.first = b"first\n"
        self.keys = b"k" * 24
        self.vec = b"n" * (4 * ext.DIM)
        self.sha = hashlib.sha256(self.vec).hexdigest()
        cfg = {
            "batch": 64,
            "threads": 7,
            "schema": ext.SCHEMA,
            "block": 4096,
            "snapshot": hashlib.sha256(self.first).hexdigest(),
        }
        prog = {"rows": 1, "offset": len(self.first), "config": cfg, "done": True}
        ready = {
            "count": 1,
            "dim": ext.DIM,
            "model": ext.MODEL_SHA,
            "build": prog,
            "schema": ext.SCHEMA,
            "keys_sha": hashlib.sha256(self.keys).hexdigest(),
        }
        (self.old / "titles.jsonl").write_bytes(self.first)
        (self.old / "progress.json").write_text(json.dumps(prog))
        (self.old / "ready.json").write_text(json.dumps(ready))
        (self.old / "versions.bin").write_bytes(self.keys)
        (self.old / "vectors.f32").write_bytes(self.vec)
        (self.new / "titles.jsonl").write_bytes(self.first + b"new\n")

    def test_seed(self):
        report = ext.extend(self.old, self.new, self.sha)
        self.assertEqual(report["rows"], 1)
        self.assertEqual((self.new / "vectors.f32").read_bytes(), self.vec)
        data = json.loads((self.new / "progress.json").read_text())
        self.assertFalse(data.get("done"))
        self.assertEqual(
            data["config"]["snapshot"], ext.sha256(self.new / "titles.jsonl")
        )
        self.assertEqual(data["offset"], len(self.first))
        with self.assertRaises(FileExistsError):
            ext.extend(self.old, self.new, self.sha)
        (self.new / "versions.bin").write_bytes(b"not a hard link")
        self.assertEqual((self.old / "versions.bin").read_bytes(), self.keys)

    def test_reject_changed_snapshot(self):
        (self.new / "titles.jsonl").write_bytes(b"changed\nsecond\n")
        with self.assertRaises(ValueError):
            ext.extend(self.old, self.new, self.sha)
        self.assertFalse((self.new / "progress.json").exists())

    def test_reject_wrong_hash(self):
        with self.assertRaises(ValueError):
            ext.extend(self.old, self.new, "0" * 64)
        self.assertFalse((self.new / "progress.json").exists())

    def test_reject_wrong_size(self):
        (self.old / "versions.bin").write_bytes(b"other")
        with self.assertRaises(ValueError):
            ext.extend(self.old, self.new, self.sha)
        self.assertFalse((self.new / "versions.bin").exists())
