package service

import (
	"context"
	"errors"
	"time"

	"bambam/internal/model"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// ------------------------------------------------------------------------------
// sessionTTL ограничивает срок сессии с момента входа.
const sessionTTL = 30 * 24 * time.Hour

// ------------------------------------------------------------------------------
// TokenManager выпускает токены и раздельно проверяет их назначение.
type TokenManager interface {
	Issue(model.Role, model.Session) (model.Tokens, error)
	VerifyAccess(string) (model.TokenData, error)
	VerifyRefresh(string) (model.TokenData, error)
}

// ------------------------------------------------------------------------------
// Principal содержит пользователя и идентификатор проверенной сессии.
type Principal struct {
	User      model.User
	SessionID uuid.UUID
}

// ------------------------------------------------------------------------------
// Login проверяет телефон и пароль, открывает отдельную сессию и выдаёт токены.
func (s *AuthService) Login(ctx context.Context, phone, password string) (model.Tokens, error) {
	u, err := s.repo.ByPhone(ctx, phone)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return model.Tokens{}, err
	}
	hash := u.PasswordHash
	if err != nil {
		// Сохраняем стоимость проверки и для неизвестного телефона.
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || err != nil || len(password) > 72 {
		return model.Tokens{}, ErrUnauthorized
	}
	session := model.Session{ID: uuid.New(), UserID: u.ID, RefreshID: uuid.New(), ExpiresAt: time.Now().Add(sessionTTL)}
	tokens, err := s.tokens.Issue(u.Role, session)
	if err != nil {
		return model.Tokens{}, err
	}
	return tokens, s.repo.Start(ctx, &session)
}

// ------------------------------------------------------------------------------
// sessionUser проверяет, что сессия действует и роль пользователя не изменилась.
func (s *AuthService) sessionUser(ctx context.Context, data model.TokenData) (model.User, error) {
	u, err := s.repo.BySession(ctx, data.SessionID, data.UserID)
	if errors.Is(err, model.ErrNotFound) || err == nil && u.Role != data.Role {
		return model.User{}, ErrUnauthorized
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
func (s *AuthService) Refresh(ctx context.Context, raw string) (model.Tokens, error) {
	c, err := s.tokens.VerifyRefresh(raw)
	if err != nil {
		return model.Tokens{}, ErrUnauthorized
	}
	u, err := s.sessionUser(ctx, c)
	if err != nil {
		return model.Tokens{}, err
	}
	session := model.Session{ID: c.SessionID, UserID: u.ID, RefreshID: uuid.New(), ExpiresAt: c.ExpiresAt}
	tokens, err := s.tokens.Issue(u.Role, session)
	if err != nil {
		return model.Tokens{}, err
	}
	err = s.repo.Rotate(ctx, c.SessionID, c.TokenID, session.RefreshID)
	if errors.Is(err, model.ErrNotFound) {
		return model.Tokens{}, ErrUnauthorized
	}
	return tokens, err
}

// ------------------------------------------------------------------------------
// Logout отзывает токены текущей сессии, сохраняя остальные входы пользователя.
func (s *AuthService) Logout(ctx context.Context, p Principal) error {
	return s.repo.End(ctx, p.SessionID)
}
