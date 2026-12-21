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
	HasPassport  bool      `gorm:"->" json:"hasPassport,omitempty"`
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

// ------------------------------------------------------------------------------
// PersonalEdit содержит изменяемые реквизиты человека без роли и пароля.
type PersonalEdit struct {
	FirstName  *string `json:"firstName" binding:"omitempty,max=100"`
	LastName   *string `json:"lastName" binding:"omitempty,max=100"`
	MiddleName *string `json:"middleName" binding:"omitempty,max=100"`
	Phone      *string `json:"phone"`
	Email      *string `json:"email" binding:"omitnil,omitzero,email,max=254"`
	BirthDate  *string `json:"birthDate"`
}

// ------------------------------------------------------------------------------
// Apply проверяет объединённый профиль с учётом возраста и обязательных полей.
func (e PersonalEdit) Apply(u *User, now time.Time) bool {
	if e.FirstName != nil {
		u.FirstName = strings.TrimSpace(*e.FirstName)
	}
	if e.LastName != nil {
		u.LastName = strings.TrimSpace(*e.LastName)
	}
	if e.MiddleName != nil {
		u.MiddleName = e.MiddleName
	}
	if e.Email != nil {
		u.Email = e.Email
	}
	if e.Phone != nil {
		u.Phone = *e.Phone
	}
	if e.BirthDate != nil {
		d, err := time.Parse(time.DateOnly, *e.BirthDate)
		if err != nil {
			return false
		}
		u.BirthDate = d
	}
	return u.CanRegister(now)
}

// ------------------------------------------------------------------------------
// Staff представляет доступный администратору профиль сотрудника.
type Staff struct {
	User
	Available  bool            `json:"available"`
	HourlyRate decimal.Decimal `json:"hourlyRate"`
}
