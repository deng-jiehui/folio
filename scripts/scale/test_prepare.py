"""归档只取正文，不能把 HTML、评论、引用字段和清洗标记算成额外样本。"""

import unittest

import prepare


def record(post_id, body):
    return {
        "Id": post_id,
        "OwnerUserId": 7,
        "UserDisplayName": "ABC",
        "ContentLicense": "CC BY-SA 4.0",
        "Body": body,
        "PostTypeId": 1,
        "CreationDate": "2019-03-04T15:04:05.123Z",
        "Title": "How does A &amp; B work?",
        "Tags": "<go><git>",
        "Comments": [{"Text": "not indexed"}],
        "ThreadText": "ignored",
    }


class PrepareTests(unittest.TestCase):
    def test_parts(self):
        q = record(
            3,
            "<p>Example &lt;tag&gt;</p><pre><code>a &gt; b\n"
            "    print(a)</code></pre><img src='https://test'>",
        )
        q["Answers"] = [
            dict(record(5, "B"), PostTypeId=2, ParentId=3, Score=1),
            dict(record(4, "C"), PostTypeId=2, ParentId=3, IsAccepted=True),
            dict(record(6, "D"), PostTypeId=2, ParentId=88),
            dict(record(8, "E"), PostTypeId=2, ParentId=3, ContentLicense=""),
        ]
        row = prepare.thread(q, "stackoverflow.com")
        self.assertEqual(row["title"], "How does A & B work?")
        self.assertEqual(row["tags"], ["go", "git"])
        self.assertEqual([p["id"] for p in row["parts"]], [3, 4, 5])
        self.assertEqual(
            row["parts"][0]["blocks"],
            [
                {"text": "Example <tag>", "code": False},
                {"text": "a > b\n    print(a)", "code": True},
            ],
        )
        self.assertNotIn("not indexed", str(row))
        self.assertNotIn("https://test", str(row))

    def test_unsafe(self):
        q = record(
            3,
            "<script>evil</script><p>hello user@abc.com "
            "https://fake.test/path?pass=secret</p>"
            "<pre>password='ABCDEF'\n10.20.30.40</pre>",
        )
        item = str(prepare.thread(q, "stackoverflow.com"))
        for raw in ("evil", "user@abc", "pass=secret", "ABCDEF", "10.20.30"):
            self.assertNotIn(raw, item)
        self.assertIn("hello", item)
        q["Body"] = "-----BEGIN PRIVATE KEY-----"
        self.assertIsNone(prepare.thread(q, "stackoverflow.com"))

    def test_invalid(self):
        for data in (
            {"Id": 0},
            {"Body": ""},
            {"ContentLicense": "unknown"},
            {"PostTypeId": 2},
            {"Title": "   "},
        ):
            self.assertIsNone(
                prepare.thread(
                    dict(record(1, "body"), **data), "stackoverflow.com"
                )
            )


if __name__ == "__main__":
    unittest.main()
