package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Tokens struct {
	key      []byte
	lifetime time.Duration
}

func NewTokens(key string, lifetime time.Duration) *Tokens { return &Tokens{[]byte(key), lifetime} }
func (t *Tokens) Issue(user int64) (string, error) {
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{Issuer: "go-boilerplate", Subject: strconv.FormatInt(user, 10),
		Audience: jwt.ClaimStrings{"go-boilerplate-api"}, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(t.lifetime))}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(t.key)
}
func (t *Tokens) Verify(raw string) (int64, error) {
	claims := new(jwt.RegisteredClaims)
	_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("go-boilerplate"), jwt.WithAudience("go-boilerplate-api"),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id < 1 || claims.IssuedAt == nil {
		return 0, errors.New("invalid token claims")
	}
	return id, nil
}
func RandomToken() (string, error) {
	data := make([]byte, 32)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(data), nil
}
func RefreshHash(raw string) ([]byte, bool) {
	if len(raw) != 43 {
		return nil, false
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || len(data) != 32 {
		return nil, false
	}
	hash := sha256.Sum256(data)
	return hash[:], true
}
