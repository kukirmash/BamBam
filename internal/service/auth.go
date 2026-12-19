package service

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"regexp"
	"strings"
	"time"

	"bambam/internal/model"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/bcrypt"
)

// ------------------------------------------------------------------------------
var (
	ErrInvalid      = errors.New("invalid account data")
	ErrUnauthorized = errors.New("invalid credentials or token")
	ErrForbidden    = errors.New("insufficient permissions")
	ErrConflict     = model.ErrConflict
	phonePattern    = regexp.MustCompile(`^\+7[0-9]{10}$`)
	seriesPattern   = regexp.MustCompile(`^[0-9]{4}$`)
	numberPattern   = regexp.MustCompile(`^[0-9]{6}$`)
	ratePattern     = regexp.MustCompile(`^[0-9]{1,10}(\.[0-9]{1,2})?$`)
)

// ------------------------------------------------------------------------------
// AuthRepository описывает операции хранения, необходимые сервису авторизации.
type AuthRepository interface {
	CreateClient(context.Context, model.Client) error
	CreateAdmin(context.Context, model.Admin) error
	CreateGuide(context.Context, model.Guide) error
	CreateDriver(context.Context, model.Driver) error
	ByPhone(ctx context.Context, phone string) (model.User, error)
	BySession(ctx context.Context, id, userID uuid.UUID) (model.User, error)
	Start(context.Context, *model.Session) error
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
	Role       model.Role `json:"role"`
	HourlyRate string     `json:"hourlyRate"`
	Available  *bool      `json:"available"`
}

// ------------------------------------------------------------------------------
// user проверяет данные профиля, учитывает возраст клиента и хеширует пароль.
func (a Account) user(role model.Role) (*model.User, error) {
	birth, err := time.Parse(time.DateOnly, a.BirthDate)
	now := time.Now().In(time.FixedZone("MSK", 3*3600))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	first, last := strings.TrimSpace(a.FirstName), strings.TrimSpace(a.LastName)
	if err != nil || birth.Year() < 1 || birth.After(today) || role == model.RoleClient && birth.AddDate(18, 0, 0).After(today) ||
		first == "" || last == "" || !phonePattern.MatchString(a.Phone) || len(a.Password) > 72 || len([]rune(a.Password)) < 8 {
		return nil, ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(a.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &model.User{ID: uuid.New(), Role: role, FirstName: first, LastName: last, MiddleName: a.MiddleName,
		Phone: a.Phone, Email: a.Email, BirthDate: birth, PasswordHash: string(hash)}, nil
}

// ------------------------------------------------------------------------------
// Register создаёт профиль клиента и шифрует каждое паспортное поле перед сохранением.
func (s *AuthService) Register(ctx context.Context, in ClientInput) (*model.User, error) {
	if !seriesPattern.MatchString(in.PassportSeries) || !numberPattern.MatchString(in.PassportNumber) {
		return nil, ErrInvalid
	}
	u, err := in.user(model.RoleClient)
	if err != nil {
		return nil, err
	}
	client := model.Client{User: *u,
		PassportSeries: s.passport.Seal(nil, nil, []byte(in.PassportSeries), []byte(u.ID.String()+":series")),
		PassportNumber: s.passport.Seal(nil, nil, []byte(in.PassportNumber), []byte(u.ID.String()+":number"))}
	return u, s.repo.CreateClient(ctx, client)
}

// ------------------------------------------------------------------------------
// CreateStaff проверяет права администратора и регистрирует гида или водителя.
func (s *AuthService) CreateStaff(ctx context.Context, actor model.User, in StaffInput) (*model.User, error) {
	if actor.Role != model.RoleAdmin {
		return nil, ErrForbidden
	}
	if (in.Role != model.RoleDriver && in.Role != model.RoleGuide) || !ratePattern.MatchString(in.HourlyRate) || in.Available == nil {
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
	if in.Role == model.RoleDriver {
		driver := model.Driver{User: *u, Available: *in.Available, HourlyRate: rate}
		return u, s.repo.CreateDriver(ctx, driver)
	}
	guide := model.Guide{User: *u, Available: *in.Available, HourlyRate: rate}
	return u, s.repo.CreateGuide(ctx, guide)
}

// ------------------------------------------------------------------------------
// CreateAdmin создаёт администратора по запросу локальной команды.
func (s *AuthService) CreateAdmin(ctx context.Context, in Account) error {
	u, err := in.user(model.RoleAdmin)
	if err != nil {
		return err
	}
	return s.repo.CreateAdmin(ctx, model.Admin{User: *u})
}
