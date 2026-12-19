package service

import (
	"context"
	"errors"
	"time"

	"bambam/internal/model"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// ------------------------------------------------------------------------------
const (
	issuer     = "bambam"
	accessTTL  = 15 * time.Minute
	sessionTTL = 30 * 24 * time.Hour
)

// ------------------------------------------------------------------------------
// Tokens содержит пару JWT для доступа к API и обновления сессии.
type Tokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// ------------------------------------------------------------------------------
// claims связывает JWT с пользователем, его ролью, сессией и назначением токена.
type claims struct {
	jwt.RegisteredClaims
	SessionID string     `json:"sid"`
	Kind      string     `json:"kind"`
	Role      model.Role `json:"role"`
}

// ------------------------------------------------------------------------------
// Principal содержит пользователя и идентификатор проверенной сессии.
type Principal struct {
	User      model.User
	SessionID string
}

// ------------------------------------------------------------------------------
// issue подписывает пару JWT и ограничивает срок действия обоих токенов сроком сессии.
func (s *Auth) issue(u model.User, session model.Session) (Tokens, error) {
	now := time.Now()
	expiry := now.Add(accessTTL)
	if expiry.After(session.ExpiresAt) {
		expiry = session.ExpiresAt
	}
	sign := func(kind, id string, end time.Time) (string, error) {
		c := claims{SessionID: session.ID, Role: u.Role, Kind: kind, RegisteredClaims: jwt.RegisteredClaims{
			Issuer: issuer, Subject: u.ID, ID: id, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(end),
		}}
		return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(s.secret)
	}
	access, err := sign("access", uuid.NewString(), expiry)
	if err != nil {
		return Tokens{}, err
	}
	refresh, err := sign("refresh", session.RefreshID, session.ExpiresAt)
	return Tokens{access, refresh}, err
}

// ------------------------------------------------------------------------------
// Login проверяет телефон и пароль, открывает отдельную сессию и выдаёт токены.
func (s *Auth) Login(ctx context.Context, phone, password string) (Tokens, error) {
	u, err := s.repo.ByPhone(ctx, phone)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return Tokens{}, err
	}
	hash := u.PasswordHash
	if err != nil {
		// Сохраняем стоимость проверки и для неизвестного телефона.
		hash = "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil || err != nil || len(password) > 72 {
		return Tokens{}, ErrUnauthorized
	}
	session := model.Session{ID: uuid.NewString(), UserID: u.ID, RefreshID: uuid.NewString(), ExpiresAt: time.Now().Add(sessionTTL)}
	tokens, err := s.issue(u, session)
	if err != nil {
		return Tokens{}, err
	}
	return tokens, s.repo.Start(ctx, &session)
}

// ------------------------------------------------------------------------------
// verify проверяет подпись, срок и назначение JWT, затем сверяет сессию и роль с данными в БД.
func (s *Auth) verify(ctx context.Context, raw, kind string) (model.User, claims, error) {
	var c claims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired(), jwt.WithStrictDecoding())
	if err != nil || c.Kind != kind || c.ID == "" || c.Subject == "" || c.SessionID == "" {
		return model.User{}, claims{}, ErrUnauthorized
	}
	u, err := s.repo.BySession(ctx, c.SessionID, c.Subject)
	if errors.Is(err, model.ErrNotFound) || err == nil && u.Role != c.Role {
		return model.User{}, claims{}, ErrUnauthorized
	}
	return u, c, err
}

// ------------------------------------------------------------------------------
// Authenticate определяет пользователя и сессию по токену доступа.
func (s *Auth) Authenticate(ctx context.Context, raw string) (Principal, error) {
	u, c, err := s.verify(ctx, raw, "access")
	return Principal{u, c.SessionID}, err
}

// ------------------------------------------------------------------------------
// Refresh обменивает refresh-токен на новую пару JWT без продления срока сессии.
func (s *Auth) Refresh(ctx context.Context, raw string) (Tokens, error) {
	u, c, err := s.verify(ctx, raw, "refresh")
	if err != nil {
		return Tokens{}, err
	}
	session := model.Session{ID: c.SessionID, UserID: u.ID, RefreshID: uuid.NewString(), ExpiresAt: c.ExpiresAt.Time}
	tokens, err := s.issue(u, session)
	if err != nil {
		return Tokens{}, err
	}
	err = s.repo.Rotate(ctx, c.SessionID, c.ID, session.RefreshID)
	if errors.Is(err, model.ErrNotFound) {
		return Tokens{}, ErrUnauthorized
	}
	return tokens, err
}

// ------------------------------------------------------------------------------
// Logout отзывает токены текущей сессии, сохраняя остальные входы пользователя.
func (s *Auth) Logout(ctx context.Context, p Principal) error {
	return s.repo.End(ctx, p.SessionID)
}
