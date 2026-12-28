"""核对已导入的公开样本 ID，保证文件不覆盖、只在回环请求。"""

import tempfile
import unittest
from pathlib import Path

import local


class LocalTests(unittest.TestCase):
    def test_source_id_matches_real_imported_record(self):
        row = {
            "site": "stackoverflow.com",
            "created": "2023-11-25T15:58:52.643Z",
            "parts": [{"id": 77548551}],
        }
        self.assertEqual(local.stable_id(row), "018c0734-88e3-76f0-b4cf-5d2e03a4e9d7")

    def test_output_does_not_overwrite_a_previous_run(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "test.json"
            local.save(path, {"trial": 1})
            with self.assertRaises(FileExistsError):
                local.save(path, {"trial": 2})
            self.assertEqual(local.load(path), {"trial": 1})

    def test_no_remote_or_admin_paths(self):
        for path in ["//host.example/api", "http://example/", "/_bulk", "/"]:
            with self.assertRaises(ValueError):
                local.request(path)
