package identity

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
var (
	phonePattern = regexp.MustCompile(`^\+7[0-9]{10}$`)
	ErrConflict  = errors.New("phone already registered")
	ErrNotFound  = errors.New("user or session not found")
)

// ------------------------------------------------------------------------------
// Role определяет права пользователя в системе.
type Role string

// ------------------------------------------------------------------------------
// Роли пользователей личного кабинета.
const (
	RoleAdmin  Role = "ADMIN"
	RoleClient Role = "CLIENT"
	RoleGuide  Role = "GUIDE"
	RoleDriver Role = "DRIVER"
)

// ------------------------------------------------------------------------------
// User объединяет поля Person из UML и данные для входа.
type User struct {
	ID           uuid.UUID `json:"id"`
	Role         Role      `json:"role"`
	LastName     string    `json:"lastName"`
	FirstName    string    `json:"firstName"`
	MiddleName   *string   `json:"middleName,omitempty"`
	BirthDate    time.Time `json:"birthDate"`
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
	ID        uuid.UUID
	UserID    uuid.UUID
	RefreshID uuid.UUID
	ExpiresAt time.Time
}

// ------------------------------------------------------------------------------
// CanRegister проверяет профиль и возраст клиента на дату регистрации по Москве.
func (u User) CanRegister(now time.Time) bool {
	local := now.In(time.FixedZone("MSK", 3*3600))
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	if u.BirthDate.Year() < 1 || u.BirthDate.After(today) || strings.TrimSpace(u.FirstName) == "" || strings.TrimSpace(u.LastName) == "" || !phonePattern.MatchString(u.Phone) {
		return false
	}
	switch u.Role {
	case RoleClient:
		return !u.BirthDate.AddDate(18, 0, 0).After(today)
	case RoleAdmin, RoleDriver, RoleGuide:
		return true
	default:
		return false
	}
}
