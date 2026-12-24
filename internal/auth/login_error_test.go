package auth

import (
	"errors"
	"net/http"
	"testing"

	"folio/internal/httpx"
	"folio/internal/user"
)

func TestLoginErrors(t *testing.T) {
	for _, tc := range []struct {
		err     error
		status  int
		message string
	}{
		{user.ErrInvalidAccount, http.StatusBadRequest, "account must be an email address"},
		{user.ErrUserNotFound, http.StatusNotFound, "account not found"},
		{user.ErrLoginPassword, http.StatusUnauthorized, "incorrect password"},
		{user.ErrLoginLocked, http.StatusTooManyRequests, "too many password attempts, try again later"},
	} {
		var got *httpx.Error
		if !errors.As(toHTTPError(tc.err), &got) || got.Status != tc.status || got.Message != tc.message {
			t.Errorf("%v: got %+v, want %d %q", tc.err, got, tc.status, tc.message)
		}
	}
}
