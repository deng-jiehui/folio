package safelog

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestLogDoesNotIncludeRequestOrProviderDetails(t *testing.T) {
	var b bytes.Buffer
	l := New(&b)
	l.Error("operation failed", "err", errors.New("failed ?X-Amz-Signature=not-a-real-key"), "title", "sensitive body", "token", "token-value", "target_id", 7)
	text := b.String()
	for _, raw := range []string{"Signature", "not-a-real-key", "sensitive body", "token-value"} {
		if strings.Contains(text, raw) {
			t.Error("日志包含敏感字段")
		}
	}
	if !strings.Contains(text, "target_id=7") || !strings.Contains(text, "error_type") {
		t.Error("缺少安全排错字段")
	}
}
