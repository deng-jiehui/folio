"""核对打包边界与应用指纹，所有样例都在临时目录。"""

import tempfile
import unittest
from pathlib import Path
from zipfile import ZipFile

from release import build_archive, inventory, snapshot, version


class ReleaseTests(unittest.TestCase):
    def test_local_retrieval_fingerprint(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            target = root / "scripts/tech-community"
            target.mkdir(parents=True)
            for name in ("title_server.py", "multilingual.py", "test_multilingual.py"):
                (target / name).touch()
            self.assertEqual(
                sorted(version(root)["files"]),
                [
                    "scripts/tech-community/multilingual.py",
                    "scripts/tech-community/title_server.py",
                ],
            )

    def test_manuals_publish_markdown_and_relative_images(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            manuals = root / "docs/tech-community/manuals"
            proof = manuals.parent / "evidence"
            old = root / "docx/tech-community"
            for path in (manuals, proof, old):
                path.mkdir(parents=True)
            (manuals / "01-样例.md").write_text(
                "![首页](../evidence/home.png)", encoding="utf-8"
            )
            (proof / "home.png").write_bytes(b"png")
            (old / "01-样例.docx").touch()
            (manuals / "old.docx").touch()
            self.assertEqual(
                set(inventory(root)),
                {
                    "docs/tech-community/manuals/01-样例.md",
                    "docs/tech-community/evidence/home.png",
                },
            )

    def test_check_entire_project_readme(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            (root / "README.md").write_text(
                "# 小年书\n\n# Folio\n\n[旧版文档](docs/missing.md)\n",
                encoding="utf-8",
            )
            with self.assertRaisesRegex(ValueError, "docs/missing.md"):
                build_archive(root, root / "release.zip")

    def test_include_scale_tools_and_exclude_corpus(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            tools = root / "scripts/scale"
            tools.mkdir(parents=True)
            for name in ("run.ps1", "sources.jsonl", "fetch.py"):
                (tools / name).write_text("test", encoding="utf-8")
            (root / "tmp/scale-01/ready").mkdir(parents=True)
            (root / "tmp/scale-01/ready/001.jsonl").write_text("body", encoding="utf-8")
            self.assertEqual(
                sorted(version(root)["files"]),
                [
                    "scripts/scale/fetch.py",
                    "scripts/scale/run.ps1",
                    "scripts/scale/sources.jsonl",
                ],
            )
            self.assertNotIn("tmp/scale-01/ready/001.jsonl", inventory(root))

    def test_snapshot_excludes_raw_service_files(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp) / "source"
            proof = root / "docs/tech-community/evidence"
            proof.mkdir(parents=True)
            for name in (
                "local.yaml",
                "before.sql",
                "api-20261225160130.log",
                "session.json",
                "web.json",
                "verified.jsonl",
            ):
                (proof / name).write_text("test", encoding="utf-8")
            fresh = Path(temp) / "fresh"
            snapshot(root, fresh)
            self.assertEqual(
                inventory(fresh),
                ["docs/tech-community/evidence/verified.jsonl"],
            )
            with self.assertRaises(FileExistsError):
                snapshot(root, fresh)

    def test_prior_checksum_prevents_partial_delivery(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            target = root / "bundle.zip"
            previous = root / "bundle.zip.sha256"
            previous.write_bytes(b"first")
            with self.assertRaises(FileExistsError):
                build_archive(root, target)
            self.assertFalse(target.exists())
            self.assertEqual(previous.read_bytes(), b"first")

    def test_package_rejects_missing_or_filtered_evidence(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            folder = root / "docs/tech-community"
            proof = folder / "evidence"
            proof.mkdir(parents=True)
            guide = folder / "README.md"
            target = root / "bundle.zip"
            private = proof / "web-20261226123500.log"
            private.write_text("private", encoding="utf-8")
            for path in (
                "evidence/missing.json",
                "evidence/" + private.name,
                "../../tmp/hidden.txt",
            ):
                guide.write_text("[检查](" + path + ")", encoding="utf-8")
                with self.assertRaisesRegex(ValueError, "未入包"):
                    build_archive(root, target)
                self.assertFalse(target.exists())
            (proof / "ok.log").write_text("ok", encoding="utf-8")
            guide.write_text(
                "[证据](evidence/ok.log#L2) · [目录](evidence/) "
                "· [外部](https://example.test) · [本页](#title)",
                encoding="utf-8",
            )
            build_archive(root, target)
            self.assertTrue(target.exists())

    def test_package_excludes_local_state(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            public = {
                "go.mod",
                "web/src/main.ts",
                "docs/test.md",
                "internal/auth/rotate_refresh.lua",
            }
            private = {
                ".env",
                ".git/config",
                "tmp/project/before.sql",
                "web/node_modules/cache/index.js",
                "deploy/keys/private.pem",
                "web/dist/file.js",
                "web/.env.local",
                "configs/model.pem",
                "scripts/__pycache__/x.pyc",
                "unrelated.jpg",
                "docs/.env",
                "web/test-results/broken.png",
            }
            for name in public | private:
                target = root / name
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_text("test", encoding="utf-8")
            self.assertEqual(set(inventory(root)), public)
            old = version(root)
            (root / "docs/test.md").write_text("文字", encoding="utf-8")
            self.assertEqual(old, version(root))
            (root / "web/src/main.ts").write_text("变更", encoding="utf-8")
            self.assertNotEqual(old, version(root))
            target = root / "bundle.zip"
            build_archive(root, target)
            with ZipFile(target) as archive:
                self.assertEqual(set(archive.namelist()), public)
                self.assertIsNone(archive.testzip())
            with self.assertRaises(FileExistsError):
                build_archive(root, target)


if __name__ == "__main__":
    unittest.main()
