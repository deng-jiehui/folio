package user

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	got, err := normalizeEmail(" Alice@Example.com ")
	if err != nil || got != "alice@example.com" {
		t.Fatalf("normalized email = %q, err = %v", got, err)
	}
	for _, input := range []string{"", "13800138000", "alice", `"Alice" <a@b.com>`} {
		if _, err := normalizeEmail(input); !errors.Is(err, ErrInvalidAccount) {
			t.Errorf("normalizeEmail(%q) error = %v, want ErrInvalidAccount", input, err)
		}
	}
}

func TestEmailLength(t *testing.T) {
	email := "林@" + strings.Repeat("a", 61) + "." + strings.Repeat("b", 60) + ".com"
	if _, err := normalizeEmail(email); err != nil {
		t.Fatalf("128 characters: %v", err)
	}
	if _, err := normalizeEmail("a" + email); !errors.Is(err, ErrInvalidAccount) {
		t.Fatalf("129 characters: %v", err)
	}
}

func TestRejectMobileAccount(t *testing.T) {
	svc := new(Service)
	const mobile = "13800138000"
	if err := svc.SendCode(t.Context(), mobile); !errors.Is(err, ErrInvalidAccount) {
		t.Fatalf("send code: %v", err)
	}
	if _, err := svc.Register(t.Context(), RegisterInput{Account: mobile}); !errors.Is(err, ErrInvalidAccount) {
		t.Fatalf("register: %v", err)
	}
	if _, err := svc.Authenticate(t.Context(), mobile, "password"); !errors.Is(err, ErrInvalidAccount) {
		t.Fatalf("login: %v", err)
	}
}
