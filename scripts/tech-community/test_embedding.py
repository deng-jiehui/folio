"""在真实本机模型上验证向量尺寸、归一化和相关性。"""

import os
import unittest
from pathlib import Path

import numpy as np
from embedding import Encoder


@unittest.skipUnless(os.getenv("XNS_BGE_DIR"), "未配置本机模型目录")
class EncoderTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.encoder = Encoder(Path(os.environ["XNS_BGE_DIR"]))

    def test_shape_and_similarity(self):
        question = self.encoder.encode("文件为什么会被跳过？", True)
        near = self.encoder.encode("查找文件时跳过了忽略目录。")
        far = self.encoder.encode("如何制作烤面包？")
        self.assertEqual(len(question), 512)
        self.assertAlmostEqual(np.linalg.norm(near), 1, places=5)
        self.assertGreater(np.dot(near, question), np.dot(far, question))

    def test_reject_invalid_input(self):
        for invalid in ["", None, ["q"], "x" * 1025]:
            with self.assertRaises(ValueError):
                self.encoder.encode(invalid)


if __name__ == "__main__":
    unittest.main()
