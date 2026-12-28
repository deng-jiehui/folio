"""跨语言标题召回的编码、公开快照及兼容性测试。"""

import os
import tempfile
import unittest
from pathlib import Path

from multilingual import Encoder, decode_row, encode_rows, sha256, verify


class SnapshotTest(unittest.TestCase):
    def test_validation(self):
        key = "0123456789abcdef" * 2
        row = f'["{key}", 2, "How to use tcp?", ["TCP", "tcp", "网络"]]'
        self.assertEqual(
            decode_row(row),
            (bytes.fromhex(key), 2, "How to use tcp? TCP 网络"),
        )
        for bad in (
            row.replace(key, "invalid"),
            row.replace(" 2,", " 0,"),
            row.replace("TCP", ""),
            row.replace(" 2,", " true,"),
        ):
            with self.assertRaises(ValueError):
                decode_row(bad)

    def test_integrity(self):
        with tempfile.TemporaryDirectory() as directory:
            file = Path(directory) / "data"
            file.write_bytes(b"data")
            fingerprint = sha256(file)
            verify(file, fingerprint)
            file.write_bytes(b"DATA")
            with self.assertRaises(ValueError):
                verify(file, fingerprint)

    @unittest.skipUnless(os.getenv("E5_EXPERIMENT"), "需要本地 E5")
    def test_real_encoder(self):
        import numpy as np

        encoder = Encoder(Path(os.environ["E5_EXPERIMENT"]), 4)
        cases = [
            "Sending email from an application",
            "How to sort a Python list",
            "What is a compiler and how does it work?",
        ]
        vectors = encode_rows(encoder, cases, 2)
        self.assertEqual(vectors.shape, (3, 384))
        np.testing.assert_allclose(np.linalg.norm(vectors, axis=1), 1, atol=1e-5)
        q = encoder.encode(["Python 列表如何排序"], query=True)
        self.assertEqual(np.argmax(vectors @ q.T), 1)


class BuildTest(unittest.TestCase):
    def test_snapshot(self):
        from build_titles import export_stream

        line = b'["0123456789abcdef0123456789abcdef",1,"Title",[]]\n'
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "titles"
            with self.assertRaises(ValueError):
                export_stream([line, line], path, expected=2)
            self.assertFalse(path.exists())
            with self.assertRaises(ValueError):
                export_stream([line], path, expected=2)
            self.assertEqual(export_stream([line], path, expected=1), 1)
            self.assertEqual(path.read_bytes(), line)

    @unittest.skipUnless(os.getenv("E5_EXPERIMENT"), "需要本地 E5")
    def test_resume(self):
        from build_titles import make_vectors

        with tempfile.TemporaryDirectory() as directory:
            index = Path(directory)
            path = index / "titles.jsonl"
            path.write_bytes(b'["0123456789abcdef0123456789abcdef",1,"Title",[]]\n')
            make_vectors(index, Path(os.environ["E5_EXPERIMENT"]), 2, 4)
            data = index / "vectors.f32"
            self.assertEqual(data.stat().st_size, 384 * 4)
            first = data.read_bytes()
            with data.open("ab") as file:
                file.write(b"partial")
            make_vectors(index, Path(os.environ["E5_EXPERIMENT"]), 2, 4)
            self.assertEqual(data.read_bytes(), first)
            path.write_bytes(path.read_bytes().replace(b"Title", b"Other"))
            with self.assertRaises(ValueError):
                make_vectors(index, Path(os.environ["E5_EXPERIMENT"]), 2, 4)


@unittest.skipUnless(os.getenv("E5_EXPERIMENT"), "需要本地 E5 与 Faiss")
class TitleIndexTest(unittest.TestCase):
    def test_publish(self):
        from build_titles import make_vectors
        from title_index import TitleIndex, publish

        with tempfile.TemporaryDirectory() as directory:
            folder = Path(directory)
            model = Path(os.environ["E5_EXPERIMENT"])
            source = folder / "titles.jsonl"
            source.write_text(
                '["0123456789abcdef0123456789abcdef",1,"CSS border radius",[]]\n'
                '["f123456789abcdef0123456789abcdef",2,"How to print HTML in Firefox",[]]\n',
                encoding="utf-8",
            )
            with self.assertRaises(ValueError):
                publish(folder, 2)
            make_vectors(folder, model, 2, 2)
            publish(folder, 2)
            catalog = TitleIndex(folder, model)
            hits = catalog.related("火狐浏览器打印网页")
            self.assertEqual(len(hits), 2)
            self.assertEqual(hits[0]["revision"], 2)
            self.assertEqual(hits[0]["id"], "f1234567-89ab-cdef-0123-456789abcdef")
            self.assertGreater(hits[0]["score"], hits[1]["score"])
            for bad in ("", " " * 10, [], "e" * 1025):
                with self.assertRaises(ValueError):
                    catalog.related(bad)
            (folder / "versions.bin").write_bytes(b"truncated")
            with self.assertRaises(ValueError):
                TitleIndex(folder, model)


class CrossTest(unittest.TestCase):
    @unittest.skipUnless(os.getenv("CE_EXPERIMENT"), "需要本机交叉编码器")
    def test_pair_scoring(self):
        from cross_encoder import CrossEncoder

        model = CrossEncoder(Path(os.environ["CE_EXPERIMENT"]))
        scores = model.rank(
            "怎么打印 PDF 文件？",
            [
                "How to list browser cookies",
                "How to print a PDF document",
                "Remote file synchronization",
            ],
        )
        self.assertGreater(scores[1], max(scores[0], scores[2]) + 1)
        with self.assertRaises(ValueError):
            model.rank("q", ["a"] * 120)
        with self.assertRaises(ValueError):
            model.rank("b", [""])

    def test_language_and_topic(self):
        from cross_encoder import domain, enrich

        self.assertEqual(domain("remote git branch"), "git")
        self.assertEqual(domain("staging working directory changes"), "git")
        self.assertEqual(domain("css element container"), "css")
        self.assertEqual(domain("java channel close"), "java")
        self.assertEqual(domain("container image build"), "docker")
        self.assertEqual(domain("api response"), "")
        self.assertNotIn("sql", enrich("列出所有文件", "file").lower())
        self.assertIn("property", enrich("对象是否有属性", "object"))
        self.assertIn("stream", enrich("读入一个输入流", "read"))
        self.assertLessEqual(len(enrich("输入流" * 400, "long " * 44)), 240)

    def test_reciprocal_boost(self):
        from cross_encoder import Neighbor, combined

        key = ("key", 1)
        kw = Neighbor(key, 1)
        dense = Neighbor(key, 0, 1)
        low = Neighbor(key, 17)
        self.assertGreater(combined(kw, -4, 2, True), combined(dense, -4, 2, True))
        self.assertGreater(combined(kw, -4, 2, True), combined(low, -4, 2, True))
        self.assertGreater(combined(kw, -4, 2, True), combined(kw, -4, 2, False))
        self.assertGreater(combined(dense, 5, 8, True), combined(kw, -4, 2, True))

    def test_dual_excerpt(self):
        from title_server import Reranker

        class Pair:
            def rank(self, query, texts):
                if "脚本" in query:
                    return [0.2, 0.5]
                return [4, -6]

        service = Reranker(None, Pair())
        texts = ["script file", "database"]
        left, right = service.rank("脚本放在哪里", "script", texts)
        self.assertGreater(left, 0.2)
        self.assertLess(right, -2.5)
        self.assertEqual(service.rank("script location", "", texts), [4, -6])
        self.assertRaises(ValueError, service.rank, "查询", "x" * 300, texts)

    def test_join(self):
        from cross_encoder import merge

        a = {"id": "first", "revision": 3}
        b = {"id": "second", "revision": 4}
        c = {"id": "third", "revision": 7}
        duplicate = {**c, "revision": 6}
        order = merge([a, c], [b, a, duplicate])
        self.assertEqual(order[0].key, ("first", 3))
        self.assertEqual(len(order), 4)
        self.assertEqual(order[0].dense, 2)
        self.assertEqual(order[0].keyword, 1)


@unittest.skipUnless(
    os.getenv("CE_EXPERIMENT") and os.getenv("E5_EXPERIMENT"), "需要两个本地编码器"
)
class CatalogTest(unittest.TestCase):
    def test_ranking_and_revision(self):
        from build_titles import make_vectors
        from cross_encoder import CrossEncoder
        from title_index import TitleIndex, publish
        from title_server import Reranker

        with tempfile.TemporaryDirectory() as directory:
            folder = Path(directory)
            e5 = Path(os.environ["E5_EXPERIMENT"])
            source = folder / "titles.jsonl"
            source.write_text(
                '["00000000000000000000000000000001",1,"How to sort dictionaries",[]]\n'
                '["10000000000000000000000000000002",2,"Create a web server",[]]\n'
                '["f0000000000000000000000000000003",1,"How to print a PDF file",[]]\n',
                encoding="utf-8",
            )
            make_vectors(folder, e5, 2, 4)
            publish(folder, 2)
            ix = TitleIndex(folder, e5)
            ranker = Reranker(ix, CrossEncoder(Path(os.environ["CE_EXPERIMENT"])))
            key = "f0000000-0000-0000-0000-000000000003"
            self.assertEqual(ix.read_titles([(key, 2)]), [None])
            self.assertEqual(ix.read_titles([(key, 1)]), ["How to print a PDF file"])
            hits = ranker.related("如何打印 PDF 文件？", "PDF print file", [])
            self.assertEqual(hits[0]["id"], key)
            self.assertTrue(all(h["revision"] == 1 for h in hits if h["id"] == key))
            with self.assertRaises(ValueError):
                ranker.related("", "", [{"id": key, "revision": 1}])
            with self.assertRaises(ValueError):
                ranker.related("排序", "", [{"id": key, "revision": False}])


class WeightsTest(unittest.TestCase):
    def test_fetch_is_explicit(self):
        from retrieval_models import checked

        with tempfile.TemporaryDirectory() as folder:
            file = Path(folder) / "weight"
            with self.assertRaises(FileNotFoundError):
                checked(file, "https://example.org", "bad", fetch=False)
            file.write_bytes(b"preserved")
            with self.assertRaises(ValueError):
                checked(file, "https://example.org", "bad", fetch=True)
            self.assertEqual(file.read_bytes(), b"preserved")


class AlignmentTest(unittest.TestCase):
    def test_reject_lookup_which_loses_a_candidate(self):
        from title_server import Reranker

        class PartialIndex:
            @staticmethod
            def related(text):
                return [{"id": "00000000-0000-4000-8000-000000000001", "revision": 1}]

            @staticmethod
            def read_titles(keys):
                return []

        with self.assertRaises(ValueError):
            Reranker(PartialIndex(), None).related("怎样打印到文件", "", [])

    def test_reject_unequal_neighbor_arrays(self):
        from unittest.mock import Mock

        from title_index import TitleIndex

        index = Mock(count=1)
        index.index.search.return_value = ([[]], [[0]])
        with self.assertRaises(ValueError):
            TitleIndex.related(index, "查询示例")
