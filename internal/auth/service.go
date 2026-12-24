// Package auth 实现 JWT 双令牌认证：签发、刷新（轮换）、登出与鉴权中间件（design/01-account.md）。
package auth

import (
	"context"
	"crypto/rsa"
	"fmt"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

// Service 签发与校验令牌，并维护 refresh token 白名单。
type Service struct {
	privateKey *rsa.PrivateKey
	publicKey  *rsa.PublicKey
	rdb        *redis.Client
}

// NewService 从 PEM 文件加载 RSA 密钥对。
func NewService(privateKeyPath, publicKeyPath string, rdb *redis.Client) (*Service, error) {
	privatePEM, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read private key (run make keys first): %w", err)
	}
	privateKey, err := jwt.ParseRSAPrivateKeyFromPEM(privatePEM)
	if err != nil {
		return nil, fmt.Errorf("parse private key: %w", err)
	}

	publicPEM, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read public key (run make keys first): %w", err)
	}
	publicKey, err := jwt.ParseRSAPublicKeyFromPEM(publicPEM)
	if err != nil {
		return nil, fmt.Errorf("parse public key: %w", err)
	}

	return &Service{privateKey: privateKey, publicKey: publicKey, rdb: rdb}, nil
}

// TokenPair 是返回给客户端的一对令牌。
type TokenPair struct {
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshToken     string    `json:"refresh_token"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

// IssueTokens 为刚登录的用户签发一对令牌，并把 refresh token 加入白名单（一次登录 = 一个会话）。
func (s *Service) IssueTokens(ctx context.Context, userID uint64) (TokenPair, error) {
	pair, refreshID, err := s.signPair(userID)
	if err != nil {
		return TokenPair{}, err
	}
	if err := addSession(ctx, s.rdb, userID, refreshID, pair.RefreshExpiresAt); err != nil {
		return TokenPair{}, err
	}
	return pair, nil
}

// Refresh 用 refresh token 换一对新令牌，旧的 refresh token 随即失效（轮换）。
// 旧令牌已经被用过时返回 ErrRefreshReused，并且该用户已全端下线。
func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	old, err := parseToken(s.publicKey, refreshToken, typeRefresh)
	if err != nil {
		return TokenPair{}, err
	}

	pair, newRefreshID, err := s.signPair(old.userID)
	if err != nil {
		return TokenPair{}, err
	}
	if err := rotateSession(ctx, s.rdb, old.userID, old.id, newRefreshID, pair.RefreshExpiresAt); err != nil {
		return TokenPair{}, err
	}
	return pair, nil
}

// Logout 让 refresh token 所在的设备下线。access token 是无状态的，会在 15 分钟内自然过期。
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	t, err := parseToken(s.publicKey, refreshToken, typeRefresh)
	if err != nil {
		return err
	}
	return removeSession(ctx, s.rdb, t.userID, t.id)
}

// LogoutAll 让用户的所有设备下线，用于改密码、发现异常登录等场景。重复调用是安全的。
func (s *Service) LogoutAll(ctx context.Context, userID uint64) error {
	return removeAllSessions(ctx, s.rdb, userID, time.Now())
}

// VerifyAccess 校验 access token 并返回用户 ID：签名、过期时间与类型，
// 以及它是不是在这个用户最近一次全端下线之时或之前签发的（是则拒绝）。
//
// 令牌无效时返回 ErrInvalidToken。查下线时间失败时返回其他错误、不放行：
// 否则 Redis 故障期间，已经全端下线（比如刚改过密码）的令牌又能用了。
func (s *Service) VerifyAccess(ctx context.Context, accessToken string) (uint64, error) {
	t, err := parseToken(s.publicKey, accessToken, typeAccess)
	if err != nil {
		return 0, err
	}

	revoked, err := revokedAt(ctx, s.rdb, t.userID)
	switch {
	case err != nil:
		// Redis 不可用：无法确认令牌没有被撤销，拒绝
		return 0, err
	case revoked.IsZero():
		// 最近没有全端下线过
	case !t.issuedAt.After(revoked):
		// 签发于全端下线之时或之前。iat 精确到秒，下线的同一秒内重新登录拿到的令牌也会被拒绝，可以忽略
		return 0, fmt.Errorf("%w: issued before logout-all", ErrInvalidToken)
	}
	return t.userID, nil
}

// signPair 签发一对令牌，同时返回 refresh token 的 jti。
func (s *Service) signPair(userID uint64) (TokenPair, string, error) {
	now := time.Now()
	access, err := signToken(s.privateKey, typeAccess, userID, now)
	if err != nil {
		return TokenPair{}, "", err
	}
	refresh, err := signToken(s.privateKey, typeRefresh, userID, now)
	if err != nil {
		return TokenPair{}, "", err
	}

	pair := TokenPair{
		AccessToken:      access.value,
		AccessExpiresAt:  access.expiresAt,
		RefreshToken:     refresh.value,
		RefreshExpiresAt: refresh.expiresAt,
	}
	return pair, refresh.id, nil
}
