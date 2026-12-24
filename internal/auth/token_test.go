package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestSignAndParse(t *testing.T) {
	key := testKey(t)
	signed, err := signToken(key, typeAccess, 42, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	got, err := parseToken(&key.PublicKey, signed.value, typeAccess)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got.userID != 42 || got.id != signed.id {
		t.Fatalf("parsed %+v, want user 42 and jti %s", got, signed.id)
	}
}

func TestParseRejectsExpired(t *testing.T) {
	key := testKey(t)
	signed, err := signToken(key, typeAccess, 42, time.Now().Add(-accessTTL-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseToken(&key.PublicKey, signed.value, typeAccess); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired token: got %v, want ErrInvalidToken", err)
	}
}

func TestParseRejectsWrongType(t *testing.T) {
	key := testKey(t)
	refresh, err := signToken(key, typeRefresh, 42, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// refresh token 不能当 access token 用
	if _, err := parseToken(&key.PublicKey, refresh.value, typeAccess); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("refresh used as access: got %v, want ErrInvalidToken", err)
	}
}

func TestParseRejectsTampered(t *testing.T) {
	key := testKey(t)
	signed, err := signToken(key, typeAccess, 42, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	other, err := signToken(key, typeAccess, 1, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// 头部与签名来自用户 42 的令牌，载荷换成用户 1 的：签名对不上
	signedParts := strings.Split(signed.value, ".")
	otherParts := strings.Split(other.value, ".")
	tampered := signedParts[0] + "." + otherParts[1] + "." + signedParts[2]
	if _, err := parseToken(&key.PublicKey, tampered, typeAccess); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("tampered token: got %v, want ErrInvalidToken", err)
	}
}

func TestParseRejectsOtherKey(t *testing.T) {
	signed, err := signToken(testKey(t), typeAccess, 42, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseToken(&testKey(t).PublicKey, signed.value, typeAccess); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("token signed by another key: got %v, want ErrInvalidToken", err)
	}
}

// 算法混淆攻击：攻击者拿到公开的公钥，把它当 HMAC 密钥、用 HS256 签名伪造令牌。
func TestParseRejectsAlgorithmConfusion(t *testing.T) {
	key := testKey(t)
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	forged, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuer,
			Subject:   "1",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
		Type: typeAccess,
	}).SignedString(publicDER)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseToken(&key.PublicKey, forged, typeAccess); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("HS256 forged token: got %v, want ErrInvalidToken", err)
	}
}
