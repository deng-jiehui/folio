"""模拟断点续传和校验错误，测试不联网。"""

import hashlib
import tempfile
import unittest
from pathlib import Path
from unittest.mock import MagicMock

import fetch


class DownloadTests(unittest.TestCase):
    def setUp(self):
        self.work = tempfile.TemporaryDirectory()
        self.addCleanup(self.work.cleanup)
        self.session = MagicMock()
        self.entry = {
            "path": fetch.sources()[0]["path"],
            "sha256": hashlib.sha256(b"abcdef").hexdigest(),
            "size": 6,
        }
        self.path = Path(self.work.name) / "test.parquet"
        self.part = self.path.with_suffix(".parquet.part")
        self.part.write_bytes(b"abc")
        self.res = self.session.get.return_value.__enter__.return_value
        self.res.status_code = 206
        self.res.url = "https://us.aws.cdn.hf.co/ok"
        self.res.headers = {"Content-Range": "bytes 3-5/6"}
        self.res.iter_content.return_value = [b"def"]

    def test_resume_and_reuse(self):
        fetch.transfer(self.session, self.entry, self.path)
        self.assertEqual(self.path.read_bytes(), b"abcdef")
        headers = self.session.get.call_args.kwargs["headers"]
        self.assertEqual(headers["Range"], "bytes=3-")
        fetch.transfer(self.session, self.entry, self.path)
        self.assertEqual(self.session.get.call_count, 1)

    def test_bad_range(self):
        self.res.headers["Content-Range"] = "bytes 0-2/6"
        with self.assertRaises(ValueError):
            fetch.transfer(self.session, self.entry, self.path)
        self.assertEqual(self.part.read_bytes(), b"abc")
        self.assertFalse(self.path.exists())

    def test_ignore_range(self):
        self.res.status_code = 200
        self.res.iter_content.return_value = [b"abcdef"]
        fetch.transfer(self.session, self.entry, self.path)
        self.assertEqual(self.path.read_bytes(), b"abcdef")

    def test_bad_hash(self):
        self.res.iter_content.return_value = [b"xxx"]
        with self.assertRaises(ValueError):
            fetch.transfer(self.session, self.entry, self.path)
        self.assertFalse(self.path.exists())

    def test_reject_broken_local(self):
        self.path.write_bytes(b"error!")
        with self.assertRaises(ValueError):
            fetch.transfer(self.session, self.entry, self.path)
        self.assertEqual(self.path.read_bytes(), b"error!")


if __name__ == "__main__":
    unittest.main()
