package auth

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"

	"folio/internal/httpx"
	"folio/internal/user"
)

// 集成测试连接本地 Redis，改密测试还要连接 MySQL。
// 每个测试使用随机的用户 ID，互不干扰。

func integrationService(t *testing.T) *Service {
	t.Helper()
	if os.Getenv("FOLIO_INTEGRATION") != "1" {
		t.Skip("set FOLIO_INTEGRATION=1 to run integration tests")
	}
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	t.Cleanup(func() { _ = rdb.Close() })

	key := testKey(t)
	return &Service{privateKey: key, publicKey: &key.PublicKey, rdb: rdb}
}

func randomUserID() uint64 {
	return 1_000_000_000 + rand.Uint64N(1_000_000_000)
}

func TestPasswordChangedButLogoutFailed(t *testing.T) {
	svc := integrationService(t)
	ctx := t.Context()
	db, err := sqlx.Open("mysql", "folio:folio@tcp(127.0.0.1:3306)/folio?parseTime=true&loc=UTC")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	hash, err := bcrypt.GenerateFromPassword([]byte("old-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	res, err := db.ExecContext(ctx, "INSERT INTO users(email,password_hash,nickname) VALUES(CONCAT(UUID(), '@example.com'), ?, 'tester')", hash)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = db.ExecContext(ctx, "DELETE FROM users WHERE id=?", id) }()
	users := user.NewService(db, svc.rdb)
	// 密码核对使用正常的 Redis 连接，仅让全端下线失败。
	closed := redis.NewClient(&redis.Options{Addr: "127.0.0.1:6379"})
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(&Service{rdb: closed}, users)
	router := gin.New()
	router.POST("/password", func(c *gin.Context) { httpx.SetUserID(c, uint64(id)) }, h.changePassword)
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/password", strings.NewReader(`{"old_password":"old-password","new_password":"new-password"}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var response struct{ Code string }
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || rec.Code != http.StatusServiceUnavailable || response.Code != httpx.CodePasswordChangedLogoutFailed {
		t.Fatalf("未返回改密成功后的下线错误：%d %s", rec.Code, rec.Body)
	}
	u, err := users.Get(ctx, uint64(id))
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte("new-password")) != nil {
		t.Fatalf("新密码应已生效，错误 %v", err)
	}
}

func TestRefreshRotates(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	userID := randomUserID()

	first, err := svc.IssueTokens(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}

	got, err := svc.VerifyAccess(ctx, second.AccessToken)
	if err != nil || got != userID {
		t.Fatalf("verify new access token: user %d, err %v", got, err)
	}
	if _, err := svc.Refresh(ctx, second.RefreshToken); err != nil {
		t.Fatalf("refresh with the new refresh token: %v", err)
	}
}

// 已经轮换掉的 refresh token 再次使用：判定为泄露，该用户所有设备下线。
func TestRefreshReuseRevokesAllSessions(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	userID := randomUserID()

	phone, err := svc.IssueTokens(ctx, userID) // 设备一
	if err != nil {
		t.Fatal(err)
	}
	laptop, err := svc.IssueTokens(ctx, userID) // 设备二
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Refresh(ctx, phone.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx, phone.RefreshToken); !errors.Is(err, ErrRefreshReused) {
		t.Fatalf("reuse rotated token: got %v, want ErrRefreshReused", err)
	}
	// 另一台设备也被下线
	if _, err := svc.Refresh(ctx, laptop.RefreshToken); !errors.Is(err, ErrRefreshReused) {
		t.Fatalf("other device after reuse: got %v, want ErrRefreshReused", err)
	}
	// 已经签发的 access token 也立即失效
	if _, err := svc.VerifyAccess(ctx, laptop.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("access token after reuse: got %v, want ErrInvalidToken", err)
	}
}

func TestLogout(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	userID := randomUserID()

	phone, err := svc.IssueTokens(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	laptop, err := svc.IssueTokens(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.Logout(ctx, phone.RefreshToken); err != nil {
		t.Fatalf("logout: %v", err)
	}
	// 只有登出的设备失效，另一台设备不受影响
	if _, err := svc.Refresh(ctx, laptop.RefreshToken); err != nil {
		t.Fatalf("other device after logout: %v", err)
	}
}

func TestLogoutAll(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	userID := randomUserID()

	tokens, err := svc.IssueTokens(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.LogoutAll(ctx, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx, tokens.RefreshToken); err == nil {
		t.Fatal("refresh after logout-all succeeded, want error")
	}
	// 下线前签发的 access token 立即失效
	if _, err := svc.VerifyAccess(ctx, tokens.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("access token after logout-all: err = %v, want ErrInvalidToken", err)
	}
	// 下线时间的 key 与 access token 同时过期
	if ttl := svc.rdb.TTL(ctx, revokedKey(userID)).Val(); ttl < accessTTL-time.Minute || ttl > accessTTL {
		t.Fatalf("logout-all time ttl = %s, want about %s", ttl, accessTTL)
	}

	// 下线之后重新登录拿到的令牌可以用。iat 精确到秒，等到下一秒再登录
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	again, err := svc.IssueTokens(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.VerifyAccess(ctx, again.AccessToken); err != nil || got != userID {
		t.Fatalf("access token after re-login: user %d, err %v", got, err)
	}
	if _, err := svc.Refresh(ctx, again.RefreshToken); err != nil {
		t.Fatalf("refresh after re-login: %v", err)
	}

	// 别的用户不受影响
	other, err := svc.IssueTokens(ctx, randomUserID())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.VerifyAccess(ctx, other.AccessToken); err != nil {
		t.Fatalf("other user's access token: %v", err)
	}
}

// 白名单的结构：每个用户一个 ZSet，成员是 jti、分数是过期时间，key 随写入续期；
// 新登录时清理已过期的成员；全端下线删除整个集合。
func TestSessionKeys(t *testing.T) {
	svc := integrationService(t)
	ctx := context.Background()
	userID := randomUserID()
	key := sessionsKey(userID)

	var refreshIDs []string
	var expiresAt []time.Time
	for range 2 {
		pair, err := svc.IssueTokens(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		tok, err := parseToken(svc.publicKey, pair.RefreshToken, typeRefresh)
		if err != nil {
			t.Fatal(err)
		}
		refreshIDs = append(refreshIDs, tok.id)
		expiresAt = append(expiresAt, pair.RefreshExpiresAt)
	}
	if n := svc.rdb.ZCard(ctx, key).Val(); n != 2 {
		t.Fatalf("sessions has %d members, want 2", n)
	}
	if score := svc.rdb.ZScore(ctx, key, refreshIDs[0]).Val(); int64(score) != expiresAt[0].Unix() {
		t.Fatalf("score = %v, want refresh expiry %d", score, expiresAt[0].Unix())
	}
	if ttl := svc.rdb.TTL(ctx, key).Val(); ttl < refreshTTL-time.Minute {
		t.Fatalf("sessions ttl = %s, want about %s", ttl, refreshTTL)
	}

	// 第一个令牌过期（把它的分数改到过去模拟）；再登录一次时，它被清理
	svc.rdb.ZAdd(ctx, key, redis.Z{Score: float64(time.Now().Add(-time.Second).Unix()), Member: refreshIDs[0]})
	if _, err := svc.IssueTokens(ctx, userID); err != nil {
		t.Fatal(err)
	}
	if err := svc.rdb.ZScore(ctx, key, refreshIDs[0]).Err(); !errors.Is(err, redis.Nil) {
		t.Fatalf("expired jti not pruned: err = %v", err)
	}
	if n := svc.rdb.ZCard(ctx, key).Val(); n != 2 {
		t.Fatalf("sessions has %d members after pruning, want 2", n)
	}

	if err := svc.LogoutAll(ctx, userID); err != nil {
		t.Fatal(err)
	}
	if n := svc.rdb.Exists(ctx, key).Val(); n != 0 {
		t.Fatal("sessions key left after logout-all")
	}
}
