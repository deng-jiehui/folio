// 只为本机原版基线演练的临时账号创建测试口令摘要，原版会把验证码写入日志。
package main

import (
	"fmt"
	"os"

	"golang.org/x/crypto/bcrypt"
)

func main() {
	password := os.Getenv("XNS_BASE_PASS")
	if len(password) != 32 {
		os.Exit(2)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		os.Exit(1)
	}
	fmt.Print(string(hash))
}
