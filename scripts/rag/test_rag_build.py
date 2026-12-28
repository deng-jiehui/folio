"""旧版重建只能用受指纹保护的文件，不能改动生产树。"""

import unittest
from pathlib import Path
from tempfile import TemporaryDirectory

from rag_build import mapping
from rag_trace import sha


class BuildTest(unittest.TestCase):
    def test_new_files_are_omitted_and_changes_are_recoverable(self):
        with TemporaryDirectory() as folder:
            root = Path(folder)
            unchanged = "internal/a.go"
            updated = "internal/b.go"
            added = "internal/c.go"
            (root / "internal").mkdir()
            for name, text in [(unchanged, "same"), (updated, "now"), (added, "new")]:
                (root / name).write_text(text, encoding="utf-8")
            files = {k: sha(root / k) for k in (unchanged, updated, added)}
            previous = {unchanged: b"same", updated: b"former"}
            paths = mapping(root, root / "copy", files, previous)
            self.assertNotIn(str(root / unchanged), paths)
            self.assertEqual(paths[str(root / added)], "")
            self.assertEqual(Path(paths[str(root / updated)]).read_bytes(), b"former")
            self.assertEqual((root / updated).read_bytes(), b"now")
            with self.assertRaises(ValueError):
                mapping(root, root / "next", files | {added: sha("changed")}, previous)
