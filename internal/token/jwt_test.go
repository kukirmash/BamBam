package token

import (
	"bytes"
	"testing"
	"time"

	"bambam/internal/domain/identity"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestRejectInvalidJWT проверяет подпись, срок действия и назначение токена.
func TestRejectInvalidJWT(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)

	auth, err := NewJWTManager(key)
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewJWTManager(bytes.Repeat([]byte{3}, 32))
	if err != nil {
		t.Fatal(err)
	}
	userID, sessionID, refreshID := uuid.New(), uuid.New(), uuid.New()
	issue := func(s *JWTManager, ttl time.Duration) identity.Tokens {
		pair, err := s.Issue(identity.RoleAdmin, identity.Session{UserID: userID, ID: sessionID, RefreshID: refreshID, ExpiresAt: time.Now().Add(ttl)})
		if err != nil {
			t.Fatal(err)
		}
		return pair
	}
	valid := issue(auth, time.Hour)
	access, err := auth.VerifyAccess(valid.AccessToken)
	if err != nil || access.Role != identity.RoleAdmin || access.UserID != userID || access.SessionID != sessionID {
		t.Fatal("invalid access data")
	}
	refresh, err := auth.VerifyRefresh(valid.RefreshToken)
	if err != nil || refresh.TokenID != refreshID || !refresh.ExpiresAt.After(access.ExpiresAt) {
		t.Fatal("invalid refresh data")
	}
	expired := issue(auth, -time.Hour)
	forged := issue(other, time.Hour)
	for _, raw := range []string{"", expired.AccessToken, forged.AccessToken, valid.RefreshToken} {
		if _, err := auth.VerifyAccess(raw); err == nil {
			t.Fatal("unexpected access authorization")
		}
	}
	for _, raw := range []string{"", expired.RefreshToken, forged.RefreshToken, valid.AccessToken} {
		if _, err := auth.VerifyRefresh(raw); err == nil {
			t.Fatal("unexpected refresh authorization")
		}
	}
}

// ------------------------------------------------------------------------------
// TestLegacyJWT проверяет чтение прежних строковых полей и отклонение неверных UUID.
func TestLegacyJWT(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	manager, err := NewJWTManager(key)
	if err != nil {
		t.Fatal(err)
	}
	userID, sessionID, tokenID := uuid.New(), uuid.New(), uuid.New()
	fields := jwt.MapClaims{"sub": userID.String(), "sid": sessionID.String(), "jti": tokenID.String(),
		"kind": "access", "role": "ADMIN", "iss": "bambam", "exp": time.Now().Add(time.Hour).Unix()}
	sign := func() string {
		raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, fields).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	data, err := manager.VerifyAccess(sign())
	if err != nil || data.UserID != userID || data.SessionID != sessionID || data.TokenID != tokenID {
		t.Fatal("legacy JWT", err)
	}
	for _, name := range []string{"sub", "sid", "jti"} {
		original := fields[name]
		for _, invalid := range []string{"invalid", uuid.Nil.String()} {
			fields[name] = invalid
			if _, err := manager.VerifyAccess(sign()); err == nil {
				t.Errorf("accepted invalid %s", name)
			}
		}
		fields[name] = original
	}
}
