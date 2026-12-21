package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"regexp"
	"strings"
	"time"

	"bambam/internal/domain/identity"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/bcrypt"
)

// ------------------------------------------------------------------------------
var (
	ErrInvalid      = errors.New("invalid account data")
	ErrUnauthorized = errors.New("invalid credentials or token")
	ErrForbidden    = errors.New("insufficient permissions")
	ErrConflict     = identity.ErrConflict
	seriesPattern   = regexp.MustCompile(`^[0-9]{4}$`)
	numberPattern   = regexp.MustCompile(`^[0-9]{6}$`)
	ratePattern     = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,2})?$`)
)

// ------------------------------------------------------------------------------
// AuthRepository описывает операции хранения, необходимые сервису авторизации.
type AuthRepository interface {
	EditStaffProfile(context.Context, identity.User, *string, *string, []byte, []byte) (identity.User, error)
	EditProfile(context.Context, uuid.UUID, func(*identity.Client) error) (identity.User, error)
	Staff(context.Context, *uuid.UUID, int, int) ([]identity.Staff, error)
	EditStaff(context.Context, uuid.UUID, bool, func(*identity.Staff) error) (identity.Staff, error)
	History(context.Context, identity.HistoryFilter, int, int) ([]identity.Change, error)
	CreateClient(context.Context, identity.Client) error
	CreateAdmin(context.Context, identity.Admin) error
	CreateGuide(context.Context, identity.Guide) error
	CreateDriver(context.Context, identity.Driver) error
	ByPhone(ctx context.Context, phone string) (identity.User, error)
	BySession(ctx context.Context, id, userID uuid.UUID) (identity.User, error)
	Start(context.Context, *identity.Session) error
	Rotate(ctx context.Context, id, oldID, newID uuid.UUID) error
	End(ctx context.Context, id uuid.UUID) error
}

// ------------------------------------------------------------------------------
// AuthService управляет регистрацией, проверкой учётных данных и сессиями пользователей.
type AuthService struct {
	repo     AuthRepository
	tokens   TokenManager
	passport cipher.AEAD
}

// ------------------------------------------------------------------------------
// NewAuthService подключает хранилище, менеджер токенов и шифрование паспортных данных.
func NewAuthService(r AuthRepository, tokens TokenManager, key []byte) (*AuthService, error) {
	if len(key) != 32 {
		return nil, errors.New("passport key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &AuthService{repo: r, tokens: tokens, passport: aead}, nil
}

// ------------------------------------------------------------------------------
// Account содержит общие данные для создания учётной записи любой роли.
type Account struct {
	LastName   string  `json:"lastName" binding:"required,max=100"`
	FirstName  string  `json:"firstName" binding:"required,max=100"`
	MiddleName *string `json:"middleName" binding:"omitempty,max=100"`
	BirthDate  string  `json:"birthDate" binding:"required"`
	Phone      string  `json:"phone" binding:"required"`
	Email      *string `json:"email" binding:"omitempty,email,max=254"`
	Password   string  `json:"password" binding:"required"`
}

// ------------------------------------------------------------------------------
// ClientInput дополняет данные регистрации клиента реквизитами паспорта.
type ClientInput struct {
	Account
	PassportSeries string `json:"passportSeries"`
	PassportNumber string `json:"passportNumber"`
}

// ------------------------------------------------------------------------------
// StaffInput задаёт роль, часовую ставку и доступность нового сотрудника.
type StaffInput struct {
	Account
	Role       identity.Role `json:"role"`
	HourlyRate string        `json:"hourlyRate"`
	Available  *bool         `json:"available"`
}

// ------------------------------------------------------------------------------
// user проверяет данные профиля, учитывает возраст клиента и хеширует пароль.
func (a Account) user(role identity.Role) (*identity.User, error) {
	birth, err := time.Parse(time.DateOnly, a.BirthDate)
	u := identity.User{ID: uuid.New(), Role: role, FirstName: strings.TrimSpace(a.FirstName), LastName: strings.TrimSpace(a.LastName),
		MiddleName: a.MiddleName, Phone: a.Phone, Email: a.Email, BirthDate: birth}
	if err != nil || !u.CanRegister(time.Now()) || len(a.Password) > 72 || len([]rune(a.Password)) < 8 {
		return nil, ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(a.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	u.PasswordHash = string(hash)
	return &u, nil
}

// ------------------------------------------------------------------------------
// Register создаёт профиль клиента и шифрует каждое паспортное поле перед сохранением.
func (s *AuthService) Register(ctx context.Context, in ClientInput) (*identity.User, error) {
	if !seriesPattern.MatchString(in.PassportSeries) || !numberPattern.MatchString(in.PassportNumber) {
		return nil, ErrInvalid
	}
	u, err := in.user(identity.RoleClient)
	if err != nil {
		return nil, err
	}
	client := identity.Client{User: *u,
		PassportSeries: s.passport.Seal(nil, nil, []byte(in.PassportSeries), []byte(u.ID.String()+":series")),
		PassportNumber: s.passport.Seal(nil, nil, []byte(in.PassportNumber), []byte(u.ID.String()+":number"))}
	return u, s.repo.CreateClient(ctx, client)
}

// ------------------------------------------------------------------------------
// CreateStaff проверяет права администратора и регистрирует гида или водителя.
func (s *AuthService) CreateStaff(ctx context.Context, actor identity.User, in StaffInput) (*identity.User, error) {
	if actor.Role != identity.RoleAdmin {
		return nil, ErrForbidden
	}
	if (in.Role != identity.RoleDriver && in.Role != identity.RoleGuide) || !ratePattern.MatchString(in.HourlyRate) || in.Available == nil {
		return nil, ErrInvalid
	}
	rate, err := decimal.NewFromString(in.HourlyRate)
	if err != nil {
		return nil, ErrInvalid
	}
	u, err := in.user(in.Role)
	if err != nil {
		return nil, err
	}
	if in.Role == identity.RoleDriver {
		driver := identity.Driver{User: *u, Available: *in.Available, HourlyRate: rate}
		return u, s.repo.CreateDriver(ctx, driver)
	}
	guide := identity.Guide{User: *u, Available: *in.Available, HourlyRate: rate}
	return u, s.repo.CreateGuide(ctx, guide)
}

// ------------------------------------------------------------------------------
// CreateAdmin создаёт администратора по запросу локальной команды.
func (s *AuthService) CreateAdmin(ctx context.Context, in Account) error {
	u, err := in.user(identity.RoleAdmin)
	if err != nil {
		return err
	}
	return s.repo.CreateAdmin(ctx, identity.Admin{User: *u})
}

// ------------------------------------------------------------------------------
// SealPassport шифрует исправленные паспортные поля с привязкой к владельцу.
func (s *AuthService) SealPassport(id uuid.UUID, series, number string) ([]byte, []byte, error) {
	if !seriesPattern.MatchString(series) || !numberPattern.MatchString(number) {
		return nil, nil, ErrInvalid
	}
	return s.passport.Seal(nil, nil, []byte(series), []byte(id.String()+":series")), s.passport.Seal(nil, nil, []byte(number), []byte(id.String()+":number")), nil
}

// ------------------------------------------------------------------------------
// ProfileEdit изменяет только личные данные владельца кабинета.
type ProfileEdit struct {
	identity.PersonalEdit
	PassportSeries *string `json:"passportSeries"`
	PassportNumber *string `json:"passportNumber"`
}

// ------------------------------------------------------------------------------
// EditProfile проверяет объединённые данные и шифрует новую пару реквизитов.
func (s *AuthService) EditProfile(ctx context.Context, u identity.User, in ProfileEdit) (identity.User, error) {
	if (in.PassportSeries == nil) != (in.PassportNumber == nil) {
		return identity.User{}, ErrInvalid
	}
	if u.Role != identity.RoleClient {
		contacts := identity.PersonalEdit{Phone: in.Phone, Email: in.Email}
		if in.PersonalEdit != contacts || in == (ProfileEdit{}) {
			return identity.User{}, ErrForbidden
		}
		if u.Role != identity.RoleGuide && u.Role != identity.RoleDriver && (u.Role != identity.RoleAdmin || in.PassportSeries != nil) {
			return identity.User{}, ErrForbidden
		}
		if !in.Apply(&u, time.Now()) {
			return identity.User{}, ErrInvalid
		}
		var series, number []byte
		if in.PassportSeries != nil {
			var err error
			series, number, err = s.SealPassport(u.ID, *in.PassportSeries, *in.PassportNumber)
			if err != nil {
				return identity.User{}, err
			}
		}
		return s.repo.EditStaffProfile(ctx, u, in.Phone, in.Email, series, number)
	}
	if in == (ProfileEdit{}) {
		return identity.User{}, ErrInvalid
	}
	return s.repo.EditProfile(ctx, u.ID, func(c *identity.Client) error {
		if !in.Apply(&c.User, time.Now()) {
			return ErrInvalid
		}
		if in.Email != nil && *in.Email == "" {
			c.Email = nil
		}
		if in.MiddleName != nil && strings.TrimSpace(*in.MiddleName) == "" {
			c.MiddleName = nil
		}
		if in.PassportSeries == nil {
			return nil
		}
		var err error
		c.PassportSeries, c.PassportNumber, err = s.SealPassport(u.ID, *in.PassportSeries, *in.PassportNumber)
		return err
	})
}
