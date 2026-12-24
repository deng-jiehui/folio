package user

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
)

// 集成测试连接 make deps-up 启动的依赖，以 FOLIO_INTEGRATION=1 门控。
// 每个测试使用随机生成的邮箱，互不干扰，也不需要清理数据。

func integrationDeps(t *testing.T) (*sqlx.DB, *redis.Client) {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	db, err := sqlx.Open("mysql", "folio:folio@tcp(127.0.0.1:3306)/folio?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() {
		_ = db.Close()
		_ = rdb.Close()
	})
	return db, rdb
}

func randomEmail() string {
	// 服务端会把邮箱转成小写，这里直接生成小写，测试里才能用同一个值查 Redis
	return fmt.Sprintf("it-%s@example.com", strings.ToLower(rand.Text()[:10]))
}

// storedCode 直接从 Redis 读取注册验证码。
func storedCode(t *testing.T, rdb *redis.Client, account string) string {
	t.Helper()
	codeKey, _, _ := codeKeys(account)
	code, err := rdb.HGet(context.Background(), codeKey, "code").Result()
	if err != nil {
		t.Fatalf("read stored code: %v", err)
	}
	return code
}

func TestSaveCodeCooldown(t *testing.T) {
	_, rdb := integrationDeps(t)
	ctx := context.Background()
	account := randomEmail()

	if err := saveCode(ctx, rdb, account, "111111"); err != nil {
		t.Fatalf("first save: %v", err)
	}
	if err := saveCode(ctx, rdb, account, "222222"); !errors.Is(err, ErrCodeCooldown) {
		t.Fatalf("second save within cooldown: got %v, want ErrCodeCooldown", err)
	}
}

func TestVerifyCode(t *testing.T) {
	_, rdb := integrationDeps(t)
	ctx := context.Background()
	account := randomEmail()

	if err := verifyCode(ctx, rdb, account, "123456"); !errors.Is(err, ErrCodeExpired) {
		t.Fatalf("verify before sending: got %v, want ErrCodeExpired", err)
	}

	if err := saveCode(ctx, rdb, account, "123456"); err != nil {
		t.Fatal(err)
	}
	if err := verifyCode(ctx, rdb, account, "000000"); !errors.Is(err, ErrCodeWrong) {
		t.Fatalf("wrong code: got %v, want ErrCodeWrong", err)
	}
	if err := verifyCode(ctx, rdb, account, "123456"); err != nil {
		t.Fatalf("right code: %v", err)
	}
	if err := verifyCode(ctx, rdb, account, "123456"); !errors.Is(err, ErrCodeExpired) {
		t.Fatalf("reuse code: got %v, want ErrCodeExpired", err)
	}
}

func TestVerifyCodeAttemptsExceeded(t *testing.T) {
	_, rdb := integrationDeps(t)
	ctx := context.Background()
	account := randomEmail()

	if err := saveCode(ctx, rdb, account, "123456"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i < codeMaxAttempts; i++ {
		if err := verifyCode(ctx, rdb, account, "000000"); !errors.Is(err, ErrCodeWrong) {
			t.Fatalf("attempt %d: got %v, want ErrCodeWrong", i, err)
		}
	}
	if err := verifyCode(ctx, rdb, account, "000000"); !errors.Is(err, ErrCodeAttemptsExceeded) {
		t.Fatalf("last attempt: got %v, want ErrCodeAttemptsExceeded", err)
	}
	// 次数用完后，即使输入正确也不再通过
	if err := verifyCode(ctx, rdb, account, "123456"); !errors.Is(err, ErrCodeExpired) {
		t.Fatalf("right code after exhausted: got %v, want ErrCodeExpired", err)
	}
}

func TestRegisterAndLogin(t *testing.T) {
	db, rdb := integrationDeps(t)
	ctx := context.Background()
	svc := NewService(db, rdb)
	email := randomEmail()

	if err := svc.SendCode(ctx, strings.ToUpper(email)); err != nil {
		t.Fatal(err)
	}
	u, err := svc.Register(ctx, RegisterInput{
		Account:  " " + strings.ToUpper(email) + " ",
		Code:     storedCode(t, rdb, email),
		Password: "correct-horse",
		Nickname: "tester",
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	// 已注册的账号再注册：在校验验证码之前就被拒绝
	if _, err := svc.Register(ctx, RegisterInput{Account: email, Code: "000000", Password: "x", Nickname: "x"}); !errors.Is(err, ErrAccountTaken) {
		t.Fatalf("register again: got %v, want ErrAccountTaken", err)
	}

	if u.Email != email {
		t.Fatalf("stored email = %q, want %q", u.Email, email)
	}
	got, err := svc.Authenticate(ctx, strings.ToUpper(email), "correct-horse")
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if got.ID != u.ID {
		t.Fatalf("authenticate returned user %d, want %d", got.ID, u.ID)
	}

	if _, err := svc.Authenticate(ctx, email, "wrong-password"); !errors.Is(err, ErrLoginPassword) {
		t.Fatalf("wrong password: got %v, want ErrLoginPassword", err)
	}
	if _, err := svc.Authenticate(ctx, randomEmail(), "correct-horse"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unknown account: got %v, want ErrUserNotFound", err)
	}
}

// registerTestUser 注册一个随机邮箱的用户，返回邮箱。
func registerTestUser(t *testing.T, svc *Service, rdb *redis.Client, password string) string {
	t.Helper()
	ctx := context.Background()
	email := randomEmail()
	if err := svc.SendCode(ctx, email); err != nil {
		t.Fatal(err)
	}
	in := RegisterInput{Account: email, Code: storedCode(t, rdb, email), Password: password, Nickname: "tester"}
	if _, err := svc.Register(ctx, in); err != nil {
		t.Fatalf("register: %v", err)
	}
	return email
}

func TestLoginLockedAfterFailures(t *testing.T) {
	db, rdb := integrationDeps(t)
	ctx := context.Background()
	svc := NewService(db, rdb)
	email := registerTestUser(t, svc, rdb, "correct-horse")

	for i := 1; i <= loginMaxAttempts; i++ {
		if _, err := svc.Authenticate(ctx, email, "wrong-password"); !errors.Is(err, ErrLoginPassword) {
			t.Fatalf("attempt %d: got %v, want ErrLoginPassword", i, err)
		}
		if i == 1 || i == loginMaxAttempts {
			want := 5 * time.Minute
			if i == loginMaxAttempts {
				want = time.Minute
			}
			ttl := rdb.TTL(ctx, loginAttemptsKey(email)).Val()
			if ttl < want-10*time.Second || ttl > want {
				t.Fatalf("attempt %d: ttl = %s, want about %s", i, ttl, want)
			}
		}
	}
	// 缩短剩余冷却时间，检查下一次请求不会重新开始计时。
	if err := rdb.Expire(ctx, loginAttemptsKey(email), 20*time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	// 次数用完后，即使密码正确也被拒绝
	if _, err := svc.Authenticate(ctx, email, "correct-horse"); !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("right password while locked: got %v, want ErrLoginLocked", err)
	}
	if ttl := rdb.TTL(ctx, loginAttemptsKey(email)).Val(); ttl <= 0 || ttl > 20*time.Second {
		t.Fatalf("unexpected cooldown after rejection: %s", ttl)
	}
}

func TestLoginSuccessResetsAttempts(t *testing.T) {
	db, rdb := integrationDeps(t)
	ctx := context.Background()
	svc := NewService(db, rdb)
	email := registerTestUser(t, svc, rdb, "correct-horse")

	for i := 1; i < loginMaxAttempts; i++ {
		if _, err := svc.Authenticate(ctx, email, "wrong-password"); !errors.Is(err, ErrLoginPassword) {
			t.Fatalf("attempt %d: got %v, want ErrLoginPassword", i, err)
		}
	}
	// 最后一次机会登录成功：计数清零，不会被锁定
	if _, err := svc.Authenticate(ctx, email, "correct-horse"); err != nil {
		t.Fatalf("right password on last attempt: %v", err)
	}
	if n := rdb.Exists(ctx, loginAttemptsKey(email)).Val(); n != 0 {
		t.Fatal("login attempts not reset after success")
	}
}

func TestLoginUnknownAccountNotCounted(t *testing.T) {
	db, rdb := integrationDeps(t)
	ctx := context.Background()
	svc := NewService(db, rdb)
	email := randomEmail() // 没有注册

	if _, err := svc.Authenticate(ctx, email, "any-password"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("unknown account: %v", err)
	}
	if n, err := rdb.Exists(ctx, loginAttemptsKey(email)).Result(); err != nil || n != 0 {
		t.Fatalf("unknown account counter: n=%d err=%v", n, err)
	}
}

func TestChangePassword(t *testing.T) {
	db, rdb := integrationDeps(t)
	ctx := context.Background()
	svc := NewService(db, rdb)
	email := registerTestUser(t, svc, rdb, "correct-horse")
	u, err := svc.Authenticate(ctx, email, "correct-horse")
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.ChangePassword(ctx, u.ID, "wrong-password", "battery-staple"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong old password: got %v, want ErrWrongPassword", err)
	}
	if err := svc.ChangePassword(ctx, u.ID, "correct-horse", "battery-staple"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	// 改密码成功后计数清零，旧密码失效，新密码可以登录
	if n := rdb.Exists(ctx, loginAttemptsKey(email)).Val(); n != 0 {
		t.Fatal("login attempts not reset after password change")
	}
	if _, err := svc.Authenticate(ctx, email, "correct-horse"); !errors.Is(err, ErrLoginPassword) {
		t.Fatalf("login with old password: got %v, want ErrLoginPassword", err)
	}
	if _, err := svc.Authenticate(ctx, email, "battery-staple"); err != nil {
		t.Fatalf("login with new password: %v", err)
	}
}

// 旧密码输错与登录失败共用计数：用完次数后改密码和登录都被锁定。
func TestChangePasswordSharesLoginAttempts(t *testing.T) {
	db, rdb := integrationDeps(t)
	ctx := context.Background()
	svc := NewService(db, rdb)
	email := registerTestUser(t, svc, rdb, "correct-horse")
	u, err := svc.Authenticate(ctx, email, "correct-horse")
	if err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= loginMaxAttempts; i++ {
		if err := svc.ChangePassword(ctx, u.ID, "wrong-password", "battery-staple"); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("attempt %d: got %v, want ErrWrongPassword", i, err)
		}
	}
	if err := svc.ChangePassword(ctx, u.ID, "correct-horse", "battery-staple"); !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("change password while locked: got %v, want ErrLoginLocked", err)
	}
	if _, err := svc.Authenticate(ctx, email, "correct-horse"); !errors.Is(err, ErrLoginLocked) {
		t.Fatalf("login while locked: got %v, want ErrLoginLocked", err)
	}
}

// 两次并发的资料修改各改一个字段：排队执行，后一次在前一次的结果上合并，两个字段都保留。
func TestUpdateProfileConcurrentKeepsBothFields(t *testing.T) {
	db, rdb := integrationDeps(t)
	ctx := context.Background()
	svc := NewService(db, rdb)
	email := registerTestUser(t, svc, rdb, "correct-horse")
	u, err := svc.Authenticate(ctx, email, "correct-horse")
	if err != nil {
		t.Fatal(err)
	}

	// 先锁住这一行，让两次修改都在等锁，再一起放行
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := lockUser(ctx, tx, u.ID); err != nil {
		t.Fatal(err)
	}

	nickname, bio := "新昵称", "新简介"
	done := make(chan error, 2)
	go func() {
		_, err := svc.UpdateProfile(ctx, u.ID, ProfileUpdate{Nickname: &nickname})
		done <- err
	}()
	go func() {
		_, err := svc.UpdateProfile(ctx, u.ID, ProfileUpdate{Bio: &bio})
		done <- err
	}()
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatalf("update profile: %v", err)
		}
	}

	got, err := svc.Get(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Nickname != nickname || got.Bio != bio {
		t.Fatalf("after concurrent updates: nickname %q bio %q, want %q %q", got.Nickname, got.Bio, nickname, bio)
	}
}
