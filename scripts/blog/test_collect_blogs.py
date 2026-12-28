"""种子和待抓地址不得跳到未授权站点。"""

import unittest

from collect_blogs import cn_feed, cn_index, dev_seeds


class QueueTest(unittest.TestCase):
    def test_public_feed(self):
        item = {
            "published_at": "2026-11-01T07:00:00Z",
            "title": "Go HTTP connection pooling",
            "user": {"username": "sample"},
            "reading_time_minutes": 14,
            "tag_list": ["go"],
        }
        rows = list(dev_seeds([item, item | {"user": {"username": "bad.host/user"}}]))
        self.assertEqual(len(rows), 1)
        self.assertEqual(rows[0][0], "https://dev.to/feed/sample")

    def test_chinese_date_filter(self):
        feed = b"""<feed xmlns="http://www.w3.org/2005/Atom">
        <entry><title>Python async HTTP</title><id>https://www.cnblogs.com/demo/p/52</id><published>2026-12-01T00:00:00Z</published></entry>
        <entry><title>Python async HTTP</title><id>https://www.cnblogs.com/demo/p/51</id><published>2023-12-01T00:00:00Z</published></entry></feed>"""
        self.assertEqual(
            [v[0] for v in cn_feed(feed)], ["https://www.cnblogs.com/demo/p/52"]
        )

    def test_limit_author_page(self):
        from collect_blogs import author_entries

        data = b"""<urlset>
        <url><loc>https://www.cnblogs.com/a/p/428</loc><lastmod>2026-12-22T09:00:00Z</lastmod></url>
        <url><loc>https://www.cnblogs.com/a/p/421</loc><lastmod>2025-12-22T09:00:00Z</lastmod></url>
        <url><loc>https://www.cnblogs.com/b/p/45</loc><lastmod>2026-11-11T09:00:00Z</lastmod></url></urlset>"""
        rows = list(author_entries(data, "https://www.cnblogs.com/a/sitemap.xml"))
        self.assertEqual([x for x, _ in rows], ["https://www.cnblogs.com/a/p/428"])

    def test_recent_authors(self):
        raw = b"""<sitemapindex><sitemap><loc>https://www.cnblogs.com/a/sitemap.xml</loc>
        <lastmod>2026-12-13T00:00:00Z</lastmod></sitemap></sitemapindex>"""
        self.assertEqual(
            next(iter(cn_index(raw)))[0], "https://www.cnblogs.com/a/sitemap.xml"
        )

    def test_seed_maps_only_follow_public_links(self):
        from collect_blogs import dev_maps

        data = b"""<sitemapindex>
          <sitemap><loc>https://dev.to/sitemap-posts-10.xml</loc></sitemap>
          <sitemap><loc>https://other.example/sitemap-posts-13.xml</loc></sitemap>
          <sitemap><loc>https://dev.to/sitemap-posts-2.xml</loc></sitemap>
          <sitemap><loc>https://dev.to/sitemap-index.xml</loc></sitemap>
        </sitemapindex>"""
        self.assertEqual(
            [link for link, _ in dev_maps(data, 1)],
            ["https://dev.to/sitemap-posts-10.xml"],
        )
        self.assertEqual(len(list(dev_maps(data, 10))), 2)

    def test_expanded_discovery_is_bounded(self):
        from collect_blogs import discovery
        from harvest import limit_link

        entries = list(discovery((7, 180)))
        self.assertEqual(len(entries), 35)
        self.assertTrue(all(limit_link("dev", q) for q, _ in entries))
        self.assertTrue(all("page=31" not in q for q, _ in entries))
        self.assertEqual(len({q for q, _ in entries}), 35)

    def test_tech_sections_stay_within_first_pages(self):
        from collect_blogs import sections
        from harvest import limit_link

        pages = list(sections())
        self.assertIn("tag=linux", " ".join(p for p, _ in pages))
        self.assertLessEqual(len(pages), 60)
        for url, _ in pages:
            self.assertTrue(limit_link("dev", url))
            self.assertFalse(limit_link("dev", url + "&anything=1"))
            self.assertFalse(limit_link("dev", url.replace("tag=", "tag=../")))

    def test_additional_sections_are_disjoint(self):
        from collect_blogs import extra_sections, sections
        from harvest import limit_link

        original = {url for url, _ in sections()}
        more = list(extra_sections())
        self.assertEqual(len(more), 24)
        self.assertTrue(
            all(limit_link("dev", url) and url not in original for url, _ in more)
        )
        self.assertEqual(len({url for url, _ in more}), len(more))

    def test_long_form_section_coverage(self):
        from collect_blogs import extra_sections, focused_sections, sections
        from harvest import limit_link

        usual = {url for url, _ in [*sections(), *extra_sections()]}
        new = list(focused_sections())
        self.assertEqual(len(new), 32)
        self.assertTrue(
            all(limit_link("dev", url) and url not in usual for url, _ in new)
        )
        self.assertTrue(all(url.endswith("page=1") for url, _ in new))

    def test_prioritize_authors_with_multiple_technical_posts(self):
        from collect_blogs import parse

        data = b"""<urlset>
            <url><loc>https://dev.to/alpha/data-structures-in-python</loc></url>
            <url><loc>https://dev.to/beta/linux-commands</loc></url>
            <url><loc>https://dev.to/beta/how-linux-works</loc></url>
            <url><loc>https://dev.to/beta/how-linux-works</loc></url>
            <url><loc>https://example.test/beta/java-language</loc></url>
        </urlset>"""
        entries, _ = parse("dev", "https://dev.to/sitemap-posts-10.xml", data)
        scores = dict(entries)
        self.assertEqual(len(entries), 2)
        self.assertGreater(
            scores["https://dev.to/feed/beta"], scores["https://dev.to/feed/alpha"]
        )
