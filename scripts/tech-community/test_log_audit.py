"""核对脱敏检查器不会把命中的内容写回报告。"""

import json
import tempfile
import unittest
from pathlib import Path

from log_audit import audit, inspect_text


class LogAuditTests(unittest.TestCase):
    def test_patterns_and_body(self):
        sample = (
            "测试用的合成正文和问题 abc@example.test "
            "Authorization: Bearer example-value "
            "?X-Amz-Signature=example-signed-link dev_code=123456"
        )
        result = inspect_text(sample, ["测试用的合成正文和问题"])
        self.assertCountEqual(
            result, ["合成原文", "邮箱", "认证凭据", "签名地址", "验证码"]
        )
        self.assertNotIn("example", json.dumps(result))

    def test_conversation_credential(self):
        result = inspect_text('{"continuation":"opaque-test-value"}', [])
        self.assertEqual(result, ["认证凭据"])
        self.assertNotIn("opaque", json.dumps(result))

    def test_only_registered_app_logs(self):
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            app = root / "tmp/xnsdemo1"
            app.mkdir(parents=True)
            (app / "private.pem").write_text("dev_code=123456")
            (app / "api-01.log").write_text("route=/api/v1/search status=200")
            (app / "worker-01.err").write_text("route=unavailable")
            out = audit(root, "xnsdemo1", [])
            self.assertEqual(out["files"], 2)
            self.assertEqual(out["flags"], {})
            with self.assertRaises(ValueError):
                audit(root, "../outside", [])
            with self.assertRaises(ValueError):
                audit(root, "xnsdemo2", [])


if __name__ == "__main__":
    unittest.main()
