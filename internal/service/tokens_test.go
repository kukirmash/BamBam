package service

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"bambam/internal/model"
)

// ------------------------------------------------------------------------------
// TestRejectInvalidJWTBeforeDatabase проверяет отклонение недействительных JWT до обращения к репозиторию.
func TestRejectInvalidJWTBeforeDatabase(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	passport := bytes.Repeat([]byte{2}, 32)
	auth, err := New(nil, key, passport)
	if err != nil {
		t.Fatal(err)
	}
	other, err := New(nil, bytes.Repeat([]byte{3}, 32), passport)
	if err != nil {
		t.Fatal(err)
	}
	issue := func(s *Auth, ttl time.Duration) Tokens {
		pair, err := s.issue(model.User{ID: "test", Role: model.RoleAdmin}, model.Session{ID: "session", RefreshID: "rotation", ExpiresAt: time.Now().Add(ttl)})
		if err != nil {
			t.Fatal(err)
		}
		return pair
	}
	valid := issue(auth, time.Hour)
	expired := issue(auth, -time.Hour)
	forged := issue(other, time.Hour)
	for _, raw := range []string{"", expired.AccessToken, forged.AccessToken, valid.RefreshToken} {
		if _, err := auth.Authenticate(t.Context(), raw); !errors.Is(err, ErrUnauthorized) {
			t.Fatal("unexpected access authorization")
		}
	}
	for _, raw := range []string{"", expired.RefreshToken, forged.RefreshToken, valid.AccessToken} {
		if _, err := auth.Refresh(t.Context(), raw); !errors.Is(err, ErrUnauthorized) {
			t.Fatal("unexpected refresh authorization")
		}
	}
}
