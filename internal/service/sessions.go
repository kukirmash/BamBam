package service

import (
	"context"
	"errors"
	"time"

	"bambam/internal/domain/identity"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// ------------------------------------------------------------------------------
// sessionTTL ограничивает срок сессии с момента входа.
const sessionTTL = 30 * 24 * time.Hour

// ------------------------------------------------------------------------------
// TokenManager выпускает токены и раздельно проверяет их назначение.
type TokenManager interface {
	Issue(identity.Role, identity.Session) (identity.Tokens, error)
	VerifyAccess(string) (identity.TokenData, error)
	VerifyRefresh(string) (identity.TokenData, error)
}

// ------------------------------------------------------------------------------
// Principal содержит пользователя и идентификатор проверенной сессии.
type Principal struct {
	User      identity.User
	SessionID uuid.UUID
}

// ------------------------------------------------------------------------------
// Login проверяет телефон и пароль, открывает отдельную сессию и выдаёт токены.
func (s *AuthService) Login(ctx context.Context, phone, password string) (identity.Tokens, error) {
	u, err := s.repo.ByPhone(ctx, phone)
	if err != nil && !errors.Is(err, identity.ErrNotFound) {
		return identity.Tokens{}, err
	}
	hash := u.PasswordHash
	if err != nil {
		// Сохраняем стоимость проверки и для неизвестного телефона.
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || err != nil || len(password) > 72 {
		return identity.Tokens{}, ErrUnauthorized
	}
	session := identity.Session{ID: uuid.New(), UserID: u.ID, RefreshID: uuid.New(), ExpiresAt: time.Now().Add(sessionTTL)}
	tokens, err := s.tokens.Issue(u.Role, session)
	if err != nil {
		return identity.Tokens{}, err
	}
	return tokens, s.repo.Start(ctx, &session)
}

// ------------------------------------------------------------------------------
// sessionUser проверяет, что сессия действует и роль пользователя не изменилась.
func (s *AuthService) sessionUser(ctx context.Context, data identity.TokenData) (identity.User, error) {
	u, err := s.repo.BySession(ctx, data.SessionID, data.UserID)
	if errors.Is(err, identity.ErrNotFound) || err == nil && u.Role != data.Role {
		return identity.User{}, ErrUnauthorized
	}
	return u, err
}

// ------------------------------------------------------------------------------
// Authenticate определяет пользователя и сессию по токену доступа.
func (s *AuthService) Authenticate(ctx context.Context, raw string) (Principal, error) {
	c, err := s.tokens.VerifyAccess(raw)
	if err != nil {
		return Principal{}, ErrUnauthorized
	}
	u, err := s.sessionUser(ctx, c)
	return Principal{u, c.SessionID}, err
}

// ------------------------------------------------------------------------------
// Refresh обменивает refresh-токен на новую пару JWT без продления срока сессии.
func (s *AuthService) Refresh(ctx context.Context, raw string) (identity.Tokens, error) {
	c, err := s.tokens.VerifyRefresh(raw)
	if err != nil {
		return identity.Tokens{}, ErrUnauthorized
	}
	u, err := s.sessionUser(ctx, c)
	if err != nil {
		return identity.Tokens{}, err
	}
	session := identity.Session{ID: c.SessionID, UserID: u.ID, RefreshID: uuid.New(), ExpiresAt: c.ExpiresAt}
	tokens, err := s.tokens.Issue(u.Role, session)
	if err != nil {
		return identity.Tokens{}, err
	}
	err = s.repo.Rotate(ctx, c.SessionID, c.TokenID, session.RefreshID)
	if errors.Is(err, identity.ErrNotFound) {
		return identity.Tokens{}, ErrUnauthorized
	}
	return tokens, err
}

// ------------------------------------------------------------------------------
// Logout отзывает токены текущей сессии, сохраняя остальные входы пользователя.
func (s *AuthService) Logout(ctx context.Context, p Principal) error {
	return s.repo.End(ctx, p.SessionID)
}
