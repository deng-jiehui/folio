"""对月度原始问答的父子关系和跨月边界做回归检查。"""

import unittest
from datetime import datetime

import fetch
import monthly
import pyarrow as pa


class MonthTests(unittest.TestCase):
    def test_rows(self):
        raw = [
            (2, 101, 100, 0),
            (1, 100, 0, 101),
            (2, 102, 90, 0),
            (1, 104, 0, 0),
            (5, 105, 0, 0),
        ]
        records = [
            dict(
                PostTypeId=kind,
                Id=post,
                ParentId=str(pid),
                AcceptedAnswerId=accepted,
                Body="hello",
                Title="question",
                OwnerDisplayName="",
                OwnerUserId=1,
                Score=2,
                Tags="|python|linux|",
                ContentLicense="CC BY-SA 4.0",
                CreationDate=datetime(2024, 3, 31, 23, 59, 59),
            )
            for kind, post, pid, accepted in raw
        ]

        class FakeTable:
            @staticmethod
            def iter_batches(size, columns, **kwargs):
                table = pa.Table.from_pylist(records).select(columns)
                return table.to_batches(max_chunksize=2)

        items = list(monthly.questions(FakeTable()))
        self.assertEqual([x["Id"] for x in items], [100, 104])
        self.assertEqual(items[0]["Tags"], "<python><linux>")
        self.assertEqual(items[0]["CreationDate"], "2024-03-31T23:59:59.000Z")
        self.assertTrue(items[0]["Answers"][0]["IsAccepted"])
        self.assertEqual(items[0]["Answers"][0]["ParentId"], 100)
        self.assertEqual(len(items[0]["Answers"]), 1)
        self.assertFalse(items[1]["Answers"])

    def test_month_whitelist(self):
        self.assertTrue(
            fetch.is_month("stackoverflow.com/by_month/202401.parquet")
        )
        for path in [
            "../by_month/202401.parquet",
            "evil.com/by_month/202401.parquet",
            "stackoverflow.com/by_month/202413.parquet",
        ]:
            self.assertFalse(fetch.is_month(path))


if __name__ == "__main__":
    unittest.main()
