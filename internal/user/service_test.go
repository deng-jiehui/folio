package user

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRegisterRejectsPasswordOverBcryptLimit(t *testing.T) {
	// 25 个汉字是 75 字节，超过 bcrypt 的 72 字节；在访问数据库之前就被拒绝，所以不需要依赖
	svc := NewService(nil, nil)
	in := RegisterInput{Account: "a@example.com", Code: "123456", Password: strings.Repeat("密", 25), Nickname: "x"}
	if _, err := svc.Register(context.Background(), in); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("got %v, want ErrPasswordTooLong", err)
	}
}

func TestChangePasswordRejectsPasswordOverBcryptLimit(t *testing.T) {
	svc := NewService(nil, nil)
	if err := svc.ChangePassword(context.Background(), 1, "old-password", strings.Repeat("密", 25)); !errors.Is(err, ErrPasswordTooLong) {
		t.Fatalf("got %v, want ErrPasswordTooLong", err)
	}
}
