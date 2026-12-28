"""冻结语料必须按净字节统计，不能靠重复段落、标题和来源填满目标。"""

import json
import tempfile
import unittest
from pathlib import Path

from freeze import accepted, export
from harvest import Store


def example(seq, stamp):
    text = f"Python 工程中处理读超时的数据样例 {seq}。" * 55
    return {
        "source": "cn",
        "url": f"https://www.cnblogs.com/blog/p/{seq}",
        "author": "example",
        "title": f"Python 的请求超时 {seq}",
        "published": stamp,
        "tags": ["python"],
        "bytes": len(text.encode()),
        "blocks": [{"text": text, "code": False}],
    }


class FreezeTest(unittest.TestCase):
    def test_export_order_and_dates(self):
        with tempfile.TemporaryDirectory() as name:
            root = Path(name)
            db = Store(root / "cn.sqlite")
            for k in (2, 4, 1, 3):
                db.add(example(k, f"2026-12-0{k}T04:15:13Z"))
            db.add(example(5, "2024-12-03T04:00:00Z"))
            db.close()
            path = root / "blog.jsonl"
            report = export(root, path, 3000)
            items = [json.loads(line) for line in path.read_text("utf8").splitlines()]
            self.assertEqual([t["url"].split("/")[-1] for t in items], ["4", "3"])
            self.assertEqual(report["text_bytes"], sum(x["bytes"] for x in items))
            self.assertGreater(path.stat().st_size, report["text_bytes"])
            self.assertRaises(FileExistsError, export, root, path, 2400)

    def test_no_padding_if_input_is_insufficient(self):
        with tempfile.TemporaryDirectory() as name:
            root = Path(name)
            db = Store(root / "cn.sqlite")
            db.add(example(1, "2026-11-01T08:30:00Z"))
            db.close()
            self.assertRaises(ValueError, export, root, root / "invalid.jsonl", 80000)
            self.assertFalse((root / "invalid.jsonl").exists())

    def test_disallow_ad_and_truncated_article(self):
        sample = example(1, "2026-12-08T18:00:00Z")
        self.assertFalse(
            accepted(sample | {"title": "VPS Price Comparison and affiliate links"})
        )
        self.assertFalse(accepted(sample | {"bytes": 0}))
        self.assertTrue(accepted(sample))

    def test_reject_promos_and_retired_generated_results(self):
        sample = example(1, "2026-12-03T01:11:32Z")
        for title in [
            "Public email list by industry in Python",
            "Qwen3.5-4B 评测复盘",
            "用户画像名单批发推荐",
            "作业代写 免定金",
        ]:
            self.assertFalse(accepted(sample | {"title": title}), title)

    def test_language_from_body_without_container_false_positive(self):
        from freeze import labels

        content = "Python 的容器语义与类型协议。Python 程序中通过魔术方法支持下标。"
        item = {
            "title": "容器协议如何工作",
            "tags": [],
            "blocks": [{"text": content, "code": False}],
        }
        tags = labels(item)
        self.assertIn("python", tags)
        self.assertNotIn("docker", tags)
        item["title"] = "使用 Docker 启动容器"
        self.assertEqual(labels(item)[0], "docker")

    def test_mentions_of_ai_do_not_make_an_ad_technical(self):
        base = example(1, "2026-12-03T01:11:32Z")
        for title in (
            "尼龙扎带如何比价",
            "快递偏远附加费",
            "企业即时聊天软件选购",
            "AI 教材生成工具推荐",
        ):
            text = "现在可以用 AI 来开发这些工作流，已经大大提高效率和口碑。" * 55
            sample = base | {
                "title": title,
                "tags": ["ai"],
                "blocks": [{"text": text, "code": False}],
                "bytes": len(text.encode()),
            }
            self.assertFalse(accepted(sample), title)
        plain = (
            "缓存未命中时向后端数据库读取记录。分区路由失败时，排查连接池的超时。" * 45
        )
        sample = base | {
            "title": "如何定位服务抖动",
            "tags": [],
            "blocks": [{"text": plain, "code": False}],
            "bytes": len(plain.encode()),
        }
        self.assertTrue(accepted(sample))
