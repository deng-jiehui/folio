"""确认采集清单与落盘文件的统计口径一致。"""

import unittest

from corpus import summarize


class CorpusTest(unittest.TestCase):
    def test_excludes_storage_and_metadata(self):
        rows = [
            {
                "posts": 4,
                "answers": 6,
                "size": 5000,
                "text_bytes": 1000,
                "source": {"size": 430},
            },
            {
                "posts": 5,
                "answers": 4,
                "size": 4500,
                "text_bytes": 980,
                "source": {"size": 510},
            },
        ]
        stats = summarize(rows)
        self.assertEqual(stats["files"], 2)
        self.assertEqual(stats["download_bytes"], 940)
        self.assertEqual(stats["clean_text_bytes"], 1980)
        self.assertEqual(stats["stage_bytes"], 9500)
        self.assertEqual(stats["questions"], 9)
        self.assertEqual(stats["answers"], 10)


if __name__ == "__main__":
    unittest.main()
