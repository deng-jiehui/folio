package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// 令牌的有效期（design/01-account.md）。
const (
	accessTTL  = 15 * time.Minute
	refreshTTL = 7 * 24 * time.Hour
)

const issuer = "folio"

// tokenType 区分两种令牌，防止把 refresh token 当 access token 用（反之亦然）。
type tokenType string

const (
	typeAccess  tokenType = "access"
	typeRefresh tokenType = "refresh"
)

// claims 是令牌的载荷：标准字段（sub 用户 ID、jti 令牌 ID、iat、exp、iss）加上令牌类型。
type claims struct {
	jwt.RegisteredClaims
	Type tokenType `json:"typ"`
}

// signedToken 是签好的令牌及其关键信息。
type signedToken struct {
	value     string
	id        string // jti
	expiresAt time.Time
}

// signToken 用私钥按 RS256 签发一个令牌。
func signToken(key *rsa.PrivateKey, typ tokenType, userID uint64, now time.Time) (signedToken, error) {
	var ttl time.Duration
	switch typ {
	case typeAccess:
		ttl = accessTTL
	case typeRefresh:
		ttl = refreshTTL
	}

	id := rand.Text() // 128 位随机数的 base32 编码
	expiresAt := now.Add(ttl)
	c := claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   strconv.FormatUint(userID, 10),
			ID:        id,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
		Type: typ,
	}

	value, err := jwt.NewWithClaims(jwt.SigningMethodRS256, c).SignedString(key)
	if err != nil {
		return signedToken{}, fmt.Errorf("sign %s token: %w", typ, err)
	}
	return signedToken{value: value, id: id, expiresAt: expiresAt}, nil
}

// parsedToken 是校验通过的令牌中业务需要的信息。
type parsedToken struct {
	userID   uint64
	id       string    // jti
	issuedAt time.Time // iat，用来判断令牌是否签发于全端下线之前
}

// parseToken 用公钥校验令牌，并要求它是 want 类型。
// 签名、算法、签发者、过期时间、类型任何一项不符都返回 ErrInvalidToken。
//
// 只接受 RS256：如果按令牌头里声明的算法校验，攻击者可以把算法改成 HS256、
// 用公开的公钥当 HMAC 密钥伪造签名（算法混淆攻击）。
func parseToken(key *rsa.PublicKey, value string, want tokenType) (parsedToken, error) {
	var c claims
	_, err := jwt.ParseWithClaims(value, &c,
		func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return parsedToken{}, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if c.Type != want {
		return parsedToken{}, fmt.Errorf("%w: want %s token, got %q", ErrInvalidToken, want, c.Type)
	}

	userID, err := strconv.ParseUint(c.Subject, 10, 64)
	if err != nil {
		return parsedToken{}, fmt.Errorf("%w: bad subject %q", ErrInvalidToken, c.Subject)
	}
	if c.IssuedAt == nil {
		return parsedToken{}, fmt.Errorf("%w: missing iat", ErrInvalidToken)
	}
	return parsedToken{userID: userID, id: c.ID, issuedAt: c.IssuedAt.Time}, nil
}
