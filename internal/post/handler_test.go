package post

import (
	"errors"
	"net/http"
	"testing"

	"folio/internal/httpx"
)

func TestPostConflictMessages(t *testing.T) {
	for _, tc := range []struct {
		err     error
		message string
	}{
		{ErrEditConflict, "edit version changed or no pending edit; reload the edit"},
		{ErrTrashConflict, "post state changed; refresh the trash list and try again"},
	} {
		err := toHTTPError(tc.err)
		var got *httpx.Error
		if !errors.As(err, &got) || got.Status != http.StatusConflict || got.Code != httpx.CodeConflict || got.Message != tc.message {
			t.Errorf("%v 的冲突响应不符合预期：%v", tc.err, err)
		}
	}
}
