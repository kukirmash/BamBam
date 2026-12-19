package model

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
var (
	ErrConflict = errors.New("phone already registered")
	ErrNotFound = errors.New("user or session not found")
)

// ------------------------------------------------------------------------------
// Role определяет права пользователя в системе.
type Role string

// ------------------------------------------------------------------------------

const (
	RoleAdmin  Role = "ADMIN"
	RoleClient Role = "CLIENT"
	RoleGuide  Role = "GUIDE"
	RoleDriver Role = "DRIVER"
)

// ------------------------------------------------------------------------------
// User объединяет поля Person из UML и данные для входа.
type User struct {
	ID           uuid.UUID `json:"id" gorm:"primaryKey;type:uuid"`
	Role         Role      `json:"role"`
	LastName     string    `json:"lastName"`
	FirstName    string    `json:"firstName"`
	MiddleName   *string   `json:"middleName,omitempty"`
	BirthDate    time.Time `json:"birthDate" gorm:"type:date"`
	Phone        string    `json:"phone"`
	Email        *string   `json:"email,omitempty"`
	PasswordHash string    `json:"-"`
}

// ------------------------------------------------------------------------------
// Client хранит профиль клиента и зашифрованные серию и номер паспорта.
type Client struct {
	User
	PassportSeries []byte `json:"-"`
	PassportNumber []byte `json:"-"`
}

// ------------------------------------------------------------------------------
// Admin представляет администратора с общими полями учётной записи.
type Admin struct {
	User
}

// ------------------------------------------------------------------------------
// Guide дополняет данные пользователя сведениями о доступности и часовой ставке гида.
type Guide struct {
	User
	Available  bool
	HourlyRate decimal.Decimal
}

// ------------------------------------------------------------------------------
// Driver дополняет данные пользователя сведениями о доступности и часовой ставке водителя.
type Driver struct {
	User
	Available  bool
	HourlyRate decimal.Decimal
}

// ------------------------------------------------------------------------------
// Session связывает отдельный вход пользователя с текущим refresh-токеном и сроком действия сессии.
type Session struct {
	ID        uuid.UUID `gorm:"primaryKey;type:uuid"`
	UserID    uuid.UUID `gorm:"type:uuid"`
	RefreshID uuid.UUID `gorm:"type:uuid"`
	ExpiresAt time.Time
}
