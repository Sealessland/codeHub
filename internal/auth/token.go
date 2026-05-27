package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"genie-edgecloud-platform/internal/apperr"
	"genie-edgecloud-platform/internal/core"
)

type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

type tokenHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type tokenClaims struct {
	Sub      string `json:"sub"`
	Username string `json:"username"`
	Role     string `json:"role"`
	IssuedAt int64  `json:"iat"`
	ExpireAt int64  `json:"exp"`
}

func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{
		secret: []byte(secret),
		ttl:    ttl,
	}
}

func (m *TokenManager) Issue(user core.User) (string, error) {
	headerBytes, err := json.Marshal(tokenHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	claimsBytes, err := json.Marshal(tokenClaims{
		Sub:      user.ID,
		Username: user.Username,
		Role:     user.Role,
		IssuedAt: now.Unix(),
		ExpireAt: now.Add(m.ttl).Unix(),
	})
	if err != nil {
		return "", err
	}
	unsigned := encodeSegment(headerBytes) + "." + encodeSegment(claimsBytes)
	signature := m.sign(unsigned)
	return unsigned + "." + encodeSegment(signature), nil
}

func (m *TokenManager) Parse(token string) (core.Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return core.Claims{}, apperr.Unauthorized("invalid token format")
	}
	unsigned := parts[0] + "." + parts[1]
	signature, err := decodeSegment(parts[2])
	if err != nil {
		return core.Claims{}, apperr.Unauthorized("invalid token signature")
	}
	if !hmac.Equal(signature, m.sign(unsigned)) {
		return core.Claims{}, apperr.Unauthorized("invalid token signature")
	}
	claimsBytes, err := decodeSegment(parts[1])
	if err != nil {
		return core.Claims{}, apperr.Unauthorized("invalid token claims")
	}
	var payload tokenClaims
	if err := json.Unmarshal(claimsBytes, &payload); err != nil {
		return core.Claims{}, apperr.Unauthorized("invalid token claims")
	}
	expiresAt := time.Unix(payload.ExpireAt, 0).UTC()
	if time.Now().UTC().After(expiresAt) {
		return core.Claims{}, apperr.Unauthorized("token expired")
	}
	return core.Claims{
		UserID:    payload.Sub,
		Username:  payload.Username,
		Role:      payload.Role,
		ExpiresAt: expiresAt,
	}, nil
}

func (m *TokenManager) sign(payload string) []byte {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(payload))
	return mac.Sum(nil)
}

func encodeSegment(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}

func decodeSegment(segment string) ([]byte, error) {
	data, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		return nil, fmt.Errorf("decode segment: %w", err)
	}
	return data, nil
}
