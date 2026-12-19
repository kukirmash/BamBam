package token

import (
	"bytes"
	"errors"
	"time"

	"bambam/internal/domain/identity"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// Параметры подписи и назначения токенов.
const (
	issuer      = "bambam"
	accessTTL   = 15 * time.Minute
	accessKind  = "access"
	refreshKind = "refresh"
)

// ------------------------------------------------------------------------------
// JWTManager подписывает и проверяет JWT без обращения к базе данных.
type JWTManager struct {
	secret []byte
}

// ------------------------------------------------------------------------------
// NewJWTManager проверяет длину ключа и сохраняет его собственную копию.
func NewJWTManager(secret []byte) (*JWTManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT signing key must be at least 32 bytes")
	}
	return &JWTManager{secret: bytes.Clone(secret)}, nil
}

// ------------------------------------------------------------------------------
// claims дополняет стандартные поля JWT ролью, идентификатором сессии и типом токена.
type claims struct {
	jwt.RegisteredClaims
	SessionID uuid.UUID     `json:"sid"`
	Kind      string        `json:"kind"`
	Role      identity.Role `json:"role"`
}

// ------------------------------------------------------------------------------
// Issue выпускает пару токенов со сроком действия в пределах текущей сессии.
func (m *JWTManager) Issue(role identity.Role, session identity.Session) (identity.Tokens, error) {
	if session.ID == uuid.Nil || session.UserID == uuid.Nil || session.RefreshID == uuid.Nil {
		return identity.Tokens{}, errors.New("missing session identifiers")
	}
	now := time.Now()
	expiry := now.Add(accessTTL)
	if expiry.After(session.ExpiresAt) {
		expiry = session.ExpiresAt
	}
	sign := func(kind string, id uuid.UUID, end time.Time) (string, error) {
		c := claims{SessionID: session.ID, Role: role, Kind: kind, RegisteredClaims: jwt.RegisteredClaims{
			Issuer: issuer, Subject: session.UserID.String(), ID: id.String(), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(end),
		}}
		return jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString(m.secret)
	}
	access, err := sign(accessKind, uuid.New(), expiry)
	if err != nil {
		return identity.Tokens{}, err
	}
	refresh, err := sign(refreshKind, session.RefreshID, session.ExpiresAt)
	if err != nil {
		return identity.Tokens{}, err
	}
	return identity.Tokens{AccessToken: access, RefreshToken: refresh}, nil
}

// ------------------------------------------------------------------------------
// VerifyAccess принимает только токены доступа.
func (m *JWTManager) VerifyAccess(raw string) (identity.TokenData, error) {
	return m.verify(raw, accessKind)
}

// ------------------------------------------------------------------------------
// VerifyRefresh принимает только токены обновления.
func (m *JWTManager) VerifyRefresh(raw string) (identity.TokenData, error) {
	return m.verify(raw, refreshKind)
}

// ------------------------------------------------------------------------------
// verify проверяет алгоритм, подпись, издателя, срок действия и обязательные поля.
func (m *JWTManager) verify(raw, kind string) (identity.TokenData, error) {
	var c claims
	_, err := jwt.ParseWithClaims(raw, &c, func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(issuer), jwt.WithExpirationRequired(), jwt.WithStrictDecoding())
	if err != nil || c.Kind != kind || c.SessionID == uuid.Nil || c.Role == "" {
		return identity.TokenData{}, errors.New("invalid JWT")
	}
	userID, userErr := uuid.Parse(c.Subject)
	tokenID, tokenErr := uuid.Parse(c.ID)
	if userErr != nil || tokenErr != nil || userID == uuid.Nil || tokenID == uuid.Nil {
		return identity.TokenData{}, errors.New("invalid JWT identifiers")
	}
	return identity.TokenData{UserID: userID, Role: c.Role, SessionID: c.SessionID, TokenID: tokenID, ExpiresAt: c.ExpiresAt.Time}, nil
}
