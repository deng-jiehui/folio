"""验证公开博客中作者、时间、正文与推广内容的分离。"""

import unittest

from collect_blogs import parse
from freeze import accepted
from harvest import limit_link


class OpenBlogTest(unittest.TestCase):
    def setUp(self):
        self.url = "https://my.oschina.net/sample/blog/128977"
        self.article = f"""# Redis 缓存消息时间测量

> Source: {self.url}

**[开发者甲](https://my.oschina.net/sample) · 2026-12-12 08:23**

Tags: `redis`, `go`

这是一个重复的开头...

### 如何测量 Redis 的数据结构

{"Redis 缓存结构与数据库的性能比较，开发人员可以自己测量。" * 32}

![图片](https://sample.example/b.png)

```go
result := db.Query()
```
"""

    def test_blog(self):
        request = self.url + ".html.md"
        self.assertTrue(limit_link("osc", request))
        links, records = parse("osc", request, self.article.encode())
        self.assertFalse(links)
        row = records[0]
        self.assertEqual(row["url"], self.url)
        self.assertEqual(row["published"], "2026-12-12T00:23:00Z")
        self.assertEqual(row["author"], "开发者甲")
        self.assertTrue(accepted(row))
        self.assertTrue(row["blocks"][-1]["code"])
        self.assertNotIn("重复的开头", str(row["blocks"]))
        self.assertNotIn("https:", str(row["blocks"]))

    def test_incomplete_and_spam(self):
        for raw in (
            self.article.replace("/128977", "/13682"),
            self.article + "\nwww.xxx.biz/aa.shtml " * 10,
            self.article.replace("2026-12", "2021-12"),
            self.article.replace("缓存消息时间测量", "火热招商加盟"),
        ):
            _, records = parse("osc", self.url + ".html.md", raw.encode())
            self.assertFalse(records)

    def test_excludes_non_blog(self):
        root = "https://my.oschina.net/sitemap.xml"
        data = b"""<sitemapindex>
            <sitemap><loc>https://my.oschina.net/sitemap-blogs-1.xml?page=2</loc></sitemap>
            <sitemap><loc>https://my.oschina.net/sitemap-tweets.xml?page=1</loc></sitemap>
        </sitemapindex>"""
        links, _ = parse("osc", root, data)
        self.assertEqual(
            links[0][0], "https://my.oschina.net/sitemap-blogs-1.xml?page=2"
        )
        self.assertEqual(len(links), 1)
