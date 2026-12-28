"""基线与优化版比较需要覆盖所有对外字段。"""

import unittest

import snapshot


class PageTests(unittest.TestCase):
    def test_stable_for_key_order_sensitive_to_full_page(self):
        data = {"next_cursor": "2", "items": [{"id": "a", "title": "旧"}]}
        same = dict(reversed(list(data.items())))
        self.assertEqual(snapshot.digest(data), snapshot.digest(same))
        self.assertNotEqual(
            snapshot.digest(data), snapshot.digest({**data, "next_cursor": "3"})
        )
        other = {"next_cursor": "2", "items": [{"id": "a", "title": "新"}]}
        self.assertNotEqual(snapshot.digest(data), snapshot.digest(other))

    def test_include_both_pages_and_filters(self):
        seen = []

        def get(q, **kwargs):
            seen.append((q, kwargs))
            return {"next_cursor": "C", "items": []}

        rows = snapshot.pages([("go", "工具")], get)
        self.assertEqual(len(rows), 2)
        self.assertEqual(seen[-1][1], {"cursor": "C", "tag": "工具"})

    def test_warmup_cannot_hide_a_changed_highlight(self):
        requests = []

        def changed(*args, **kwargs):
            requests.append(1)
            return {"items": [{"highlight": str(len(requests))}]}

        with self.assertRaises(ValueError):
            snapshot.pages([("word", "")], changed, repeat=True)
        self.assertEqual(len(requests), 2)
