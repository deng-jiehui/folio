package user

import (
	"net/mail"
	"strings"
	"unicode/utf8"
)

// normalizeEmail 只接受纯邮箱地址，发码、注册和登录共用同一写法。
func normalizeEmail(input string) (string, error) {
	input = strings.TrimSpace(input)
	addr, err := mail.ParseAddress(input)
	if err != nil || addr.Address != input || utf8.RuneCountInString(input) > 128 {
		return "", ErrInvalidAccount
	}
	return strings.ToLower(input), nil
}
