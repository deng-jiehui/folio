"""检查采集来源、日期、净字节、去重和安全边界。"""

import tempfile
import unittest
from pathlib import Path

from harvest import (
    Store,
    limit_link,
    paragraphs,
    parse_cn,
    parse_dev,
    recent,
    safe_text,
)


class DownloadTests(unittest.TestCase):
    def test_external_link(self):
        self.assertTrue(limit_link("dev", "https://dev.to/feed/hello_world"))
        self.assertTrue(limit_link("cn", "https://www.cnblogs.com/name/p/3123.html"))
        for url in [
            "https://dev.to@other.org/feed/tag",
            "https://dev.to/feed/test?url=other",
            "https://dev.to.evil.invalid/feed/a",
            "http://dev.to/feed/hello",
            "https://dev.to/feed/../private",
        ]:
            self.assertFalse(limit_link("dev", url))

    def test_clean_text(self):
        raw = "<article><p>原文 <a href='https://a'>内容</a></p><script>nope</script><ul><li><p>嵌套</p></li></ul><pre>first\n  next</pre></article>"
        self.assertEqual(
            paragraphs(raw),
            [
                {"text": "原文 内容", "code": False},
                {"text": "嵌套", "code": False},
                {"text": "first\n  next", "code": True},
            ],
        )
        self.assertNotIn("name@example.org", safe_text("mail name@example.org"))
        self.assertNotIn("topsecret", safe_text("api_key=topsecret"))

    def test_date(self):
        self.assertFalse(recent("2027-01-01T00:00:00Z"))
        self.assertFalse(recent("2020-01-01T00:00:00Z"))
        self.assertTrue(recent("2026-12-11T00:00:00Z"))

    def test_only_article_body(self):
        long = "数据库提供查询索引和高可用复制策略。" * 70
        data = f"""<title>其他</title><h1 id="cb_post_title_url">MySQL 查询计划</h1>
        <span id="post-date">2026-12-13 01:20</span>
        <div id="cnblogs_post_body"><p>{long}</p><pre>SELECT 1;</pre></div><p>评论</p>"""
        row = parse_cn(data.encode(), "https://www.cnblogs.com/demo/p/13")
        self.assertEqual(row["published"], "2026-12-12T17:20:00Z")
        self.assertNotIn("评论", str(row["blocks"]))
        self.assertEqual(row["bytes"], len(long.encode()) + 9)

    def test_invalid_xml(self):
        with self.assertRaises(ValueError):
            parse_dev(b'<!DOCTYPE root [<!ENTITY word "test">]><rss/>')

    def test_dedupe(self):
        row = {
            "source": "cn",
            "url": "https://www.cnblogs.com/a/p/1",
            "title": "example",
            "author": "a",
            "published": "2026-12-10T00:00:00Z",
            "tags": ["Go"],
            "bytes": 6,
            "blocks": [{"text": "测试", "code": False}],
        }
        with tempfile.TemporaryDirectory() as td:
            db = Store(Path(td) / "trial.sqlite")
            self.assertEqual(db.add(row), 6)
            self.assertEqual(db.add(row | {"url": row["url"] + "2"}), 0)
            self.assertEqual(db.add(row), 0)
            self.assertEqual(db.stats(), (1, 6))
            db.close()
