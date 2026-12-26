"""不同分片的长尾压测词必须去重、可复算。"""

import json
import tempfile
import unittest
from pathlib import Path

from stress import sample, select_phrases


class StressTest(unittest.TestCase):
    def test_selects_unique_phrases(self):
        titles = [
            "短题",
            "a single ignored word appears",
            "unix command line tools example",
            "command LINE tools example",
            "nginx server how to handle timeout",
        ]
        seen = {"single ignored word appears"}
        self.assertEqual(
            select_phrases(titles, seen, 2),
            ["command line tools example", "server how handle timeout"],
        )
        self.assertEqual(len(seen), 3)

    def test_disjoint_across_files_and_old_queries(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "ready").mkdir()
            for i in (1, 2):
                rows = [
                    "linux lock out user",
                    "the selected first title",
                    "the selected second title",
                ]
                f = root / "ready" / f"{i:03}.jsonl"
                f.write_text(
                    "".join(json.dumps({"title": t}) + "\n" for t in rows),
                    "utf-8",
                )
            seen = {"linux lock out user"}
            self.assertEqual(
                sample(root, 2, 1, seen),
                ["the selected first title", "the selected second title"],
            )
            self.assertEqual(len(seen), 3)

    def test_rejects_short_set(self):
        with self.assertRaises(ValueError):
            select_phrases(["only two"], set(), 3)


if __name__ == "__main__":
    unittest.main()
