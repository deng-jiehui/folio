"""用微型矩阵验证分块检索，完整测试需使用标题服务的 Python 环境。"""

import importlib.util
import unittest


@unittest.skipUnless(importlib.util.find_spec("numpy"), "需要标题环境")
class ExactTest(unittest.TestCase):
    def test_oracle(self):
        import numpy as np
        from ann import exact

        rng = np.random.default_rng(309)
        samples = rng.standard_normal((901, 48)).astype("float32")
        queries = rng.standard_normal((15, 48)).astype("float32")
        expect = np.argsort(-(queries @ samples.T), axis=1)[:, :17]
        for block in [3, 17, 900, 1024]:
            np.testing.assert_array_equal(exact(samples, queries, 17, block), expect)

    def test_invalid(self):
        import numpy as np
        from ann import exact

        for k in [0, 3]:
            with self.assertRaises(ValueError):
                exact(np.eye(2), np.eye(2), k)
