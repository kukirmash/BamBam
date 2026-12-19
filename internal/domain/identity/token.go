package identity

import (
	"time"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// Tokens содержит пару токенов для доступа к API и обновления сессии.
type Tokens struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

// ------------------------------------------------------------------------------
// TokenData связывает токен с пользователем и сессией без привязки к формату JWT.
type TokenData struct {
	UserID    uuid.UUID
	Role      Role
	SessionID uuid.UUID
	TokenID   uuid.UUID
	ExpiresAt time.Time
}
