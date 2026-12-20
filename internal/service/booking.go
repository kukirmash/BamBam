package service

import (
	"context"
	"strings"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// BookingRepository объединяет транзакции договора и чтение группы выезда.
type BookingRepository interface {
	Departure(context.Context, uuid.UUID, uuid.UUID) (booking.Departure, error)
	MarkAllRead(context.Context, uuid.UUID) error
	Remind(context.Context, uuid.UUID) (int64, error)
	UnreadCount(context.Context, uuid.UUID) (int64, error)
	MarkRead(context.Context, uuid.UUID, string) error
	Notices(context.Context, uuid.UUID, int, int) ([]booking.Notice, error)
	Departures(context.Context, uuid.UUID, int, int) ([]booking.Departure, error)
	Catalog(context.Context, booking.Search, int, int) (booking.Catalog, error)
	Assignments(context.Context, identity.User, *uuid.UUID, *time.Time, *time.Time, int, int) ([]booking.Assignment, error)
	Reserve(context.Context, uuid.UUID, uuid.UUID) (booking.Contract, error)
	Get(context.Context, int64) (booking.Contract, error)
	List(context.Context, *uuid.UUID, *uuid.UUID, int, int) ([]booking.Contract, error)
	Change(context.Context, int64, bool, func(*booking.Contract, tour.State, *identity.Client) error) (booking.Contract, error)
	Requests(context.Context, bool, int, int) ([]booking.Request, error)
	Result(context.Context, uuid.UUID, booking.Result) error
	Group(context.Context, uuid.UUID, *uuid.UUID, string) ([]tour.Participant, error)
	CheckIn(context.Context, uuid.UUID, uuid.UUID, string) error
	Report(context.Context, uuid.UUID, *uuid.UUID) (tour.Report, error)
}

// ------------------------------------------------------------------------------
// BookingService координирует оформление, расчёты и предъявление билетов.
type BookingService struct {
	repo       BookingRepository
	vault      PassportVault
	manualBank bool
}

// ------------------------------------------------------------------------------
// PassportVault ограничивает доступ к шифрованию паспортных данных.
type PassportVault interface {
	SealPassport(uuid.UUID, string, string) ([]byte, []byte, error)
}

// ------------------------------------------------------------------------------
// NewBookingService подключает репозиторий договоров.
func NewBookingService(repo BookingRepository, vault PassportVault) *BookingService {
	return &BookingService{repo: repo, vault: vault}
}

// ------------------------------------------------------------------------------
// Reserve создаёт один проект на пользователя текущей сессии.
func (s *BookingService) Reserve(ctx context.Context, u identity.User, trip uuid.UUID) (booking.Contract, error) {
	if u.Role != identity.RoleClient {
		return booking.Contract{}, ErrForbidden
	}
	if trip == uuid.Nil {
		return booking.Contract{}, booking.ErrInput
	}
	return s.repo.Reserve(ctx, u.ID, trip)
}

// ------------------------------------------------------------------------------
// Get проверяет право на карточку и все вложенные документы.
func (s *BookingService) Get(ctx context.Context, u identity.User, n int64) (booking.Contract, error) {
	c, err := s.repo.Get(ctx, n)
	if err != nil {
		return booking.Contract{}, err
	}
	if u.Role != identity.RoleAdmin && (u.Role != identity.RoleClient || u.ID != c.ClientID) {
		return booking.Contract{}, ErrForbidden
	}
	return c, nil
}

// ------------------------------------------------------------------------------
// List ограничивает личный кабинет договорами владельца.
func (s *BookingService) List(ctx context.Context, u identity.User, trip *uuid.UUID, page, limit int) ([]booking.Contract, error) {
	var client *uuid.UUID
	switch u.Role {
	case identity.RoleClient:
		client = &u.ID
	case identity.RoleAdmin:
	default:
		return nil, ErrForbidden
	}
	return s.repo.List(ctx, client, trip, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// ContractCommand определяет действие по маршруту HTTP и его аргументы.
type ContractCommand struct {
	MockResult string `json:"mockResult"`
	identity.PersonalEdit
	PassportSeries string          `json:"passportSeries"`
	PassportNumber string          `json:"passportNumber"`
	Action         string          `json:"-"`
	Version        int             `json:"version"`
	Amount         decimal.Decimal `json:"amount"`
	Reason         string          `json:"reason"`
	RefundID       uuid.UUID       `json:"refundId"`
}

// ------------------------------------------------------------------------------
// Execute проверяет владельца и состояние выезда внутри транзакции.
func (s *BookingService) Execute(ctx context.Context, u identity.User, n int64, cmd ContractCommand) (booking.Contract, error) {
	if cmd.Action == "retry" {
		if u.Role != identity.RoleAdmin {
			return booking.Contract{}, ErrForbidden
		}
	} else if u.Role != identity.RoleClient {
		return booking.Contract{}, ErrForbidden
	}
	return s.repo.Change(ctx, n, cmd.Action == "revise", func(c *booking.Contract, t tour.State, profile *identity.Client) error {
		now := time.Now().UTC()
		if cmd.Action == "retry" {
			return c.RetryRefund(cmd.RefundID, now)
		}
		if c.ClientID != u.ID {
			return ErrForbidden
		}
		if cmd.Action == "cancel" && c.CancellationReason != "" {
			return nil
		}
		if t.Status != tour.Planned || !now.Before(t.StartsAt) {
			return booking.Conflict("выезд отменён либо наступило время начала")
		}
		switch cmd.Action {
		case "revise":
			if cmd.PersonalEdit == (identity.PersonalEdit{}) && cmd.PassportSeries == "" && cmd.PassportNumber == "" {
				return booking.ErrInput
			}
			if err := c.Correct(profile.User, cmd.Version, cmd.PersonalEdit, now); err != nil {
				return err
			}
			if cmd.PassportSeries != "" || cmd.PassportNumber != "" {
				series, number, err := s.vault.SealPassport(u.ID, cmd.PassportSeries, cmd.PassportNumber)
				if err != nil {
					return err
				}
				profile.PassportSeries, profile.PassportNumber = series, number
			}
			return nil
		case "sign":
			return c.Sign(cmd.Version, now)
		case "payments":
			before := len(c.Payments)
			if err := c.Pay(cmd.Amount, now); err != nil {
				return err
			}
			if len(c.Payments) > before && !s.manualBank {
				switch cmd.MockResult {
				case "", "approved":
					c.Payments[before].Simulation = "approved"
				case "declined":
					c.Payments[before].Simulation = "declined"
				default:
					return booking.ErrInput
				}
			}
			return nil
		case "cancel":
			return c.Cancel(cmd.Reason, now)
		default:
			return booking.ErrInput
		}
	})
}

// ------------------------------------------------------------------------------
// Requests отдаёт ожидающие запросы банковскому адаптеру.
func (s *BookingService) Requests(ctx context.Context, page, limit int) ([]booking.Request, error) {
	return s.repo.Requests(ctx, false, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Issues показывает администратору спорные операции и отказы по возвратам.
func (s *BookingService) Issues(ctx context.Context, u identity.User, page, limit int) ([]booking.Request, error) {
	if u.Role != identity.RoleAdmin {
		return nil, ErrForbidden
	}
	return s.repo.Requests(ctx, true, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Result передаёт ответ аутентифицированного банка на проверку агрегату.
func (s *BookingService) Result(ctx context.Context, id uuid.UUID, in booking.Result) error {
	if in.RequestID == uuid.Nil || len(in.BankCode) > 200 {
		return booking.ErrInput
	}
	return s.repo.Result(ctx, id, in)
}

// ------------------------------------------------------------------------------
// Group ограничивает гида его выездом и открывает администратору чтение явки.
func (s *BookingService) Group(ctx context.Context, u identity.User, id uuid.UUID, query string) ([]tour.Participant, error) {
	var guide *uuid.UUID
	switch u.Role {
	case identity.RoleGuide:
		guide = &u.ID
	case identity.RoleAdmin:
	default:
		return nil, ErrForbidden
	}
	return s.repo.Group(ctx, id, guide, strings.TrimSpace(query))
}

// ------------------------------------------------------------------------------
// CheckIn требует явного подтверждения личности участника гидом.
func (s *BookingService) CheckIn(ctx context.Context, u identity.User, id uuid.UUID, key string, confirmed bool) error {
	if u.Role != identity.RoleGuide {
		return ErrForbidden
	}
	if !confirmed || strings.TrimSpace(key) == "" {
		return booking.ErrInput
	}
	return s.repo.CheckIn(ctx, id, u.ID, strings.TrimSpace(key))
}

// ------------------------------------------------------------------------------
// Report разрешает чтение администратору и автору отчёта.
func (s *BookingService) Report(ctx context.Context, u identity.User, id uuid.UUID) (tour.Report, error) {
	switch u.Role {
	case identity.RoleAdmin:
		return s.repo.Report(ctx, id, nil)
	case identity.RoleGuide:
		return s.repo.Report(ctx, id, &u.ID)
	default:
		return tour.Report{}, ErrForbidden
	}
}

// ------------------------------------------------------------------------------
// Catalog открывает клиенту доступные выезды и их цены.
func (s *BookingService) Catalog(ctx context.Context, u identity.User, f booking.Search, page, limit int) (booking.Catalog, error) {
	if u.Role != identity.RoleClient {
		return booking.Catalog{}, ErrForbidden
	}
	if err := f.Validate(); err != nil {
		return booking.Catalog{}, err
	}
	return s.repo.Catalog(ctx, f, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Assignments возвращает личное расписание и начисления за выбранный период.
func (s *BookingService) Assignments(ctx context.Context, u identity.User, from, to *time.Time, page, limit int) ([]booking.Assignment, error) {
	if u.Role != identity.RoleGuide && u.Role != identity.RoleDriver {
		return nil, ErrForbidden
	}
	if from != nil && to != nil && !from.Before(*to) {
		return nil, booking.ErrInput
	}
	return s.repo.Assignments(ctx, u, nil, from, to, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Notices показывает получателю только его уведомления и напоминания.
func (s *BookingService) Notices(ctx context.Context, u identity.User, page, limit int) ([]booking.Notice, error) {
	if u.ID == uuid.Nil {
		return nil, ErrForbidden
	}
	return s.repo.Notices(ctx, u.ID, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// ManualBank оставляет запросы в очереди для сценарных тестов банковского адаптера.
func (s *BookingService) ManualBank() *BookingService { s.manualBank = true; return s }

// ------------------------------------------------------------------------------
// MarkRead помечает сообщение текущего получателя прочитанным.
func (s *BookingService) MarkRead(ctx context.Context, u identity.User, key string) error {
	return s.repo.MarkRead(ctx, u.ID, key)
}

// ------------------------------------------------------------------------------
// Departures выдаёт только собственные выезды клиента.
func (s *BookingService) Departures(ctx context.Context, u identity.User, page, limit int) ([]booking.Departure, error) {
	if u.Role != identity.RoleClient {
		return nil, ErrForbidden
	}
	return s.repo.Departures(ctx, u.ID, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Departure запрашивает клиентскую карточку с проверкой доступа в выборке.
func (s *BookingService) Departure(ctx context.Context, u identity.User, id uuid.UUID) (booking.Departure, error) {
	if u.Role != identity.RoleClient {
		return booking.Departure{}, ErrForbidden
	}
	return s.repo.Departure(ctx, u.ID, id)
}

// ------------------------------------------------------------------------------
// Assignment возвращает только собственное задание сотрудника.
func (s *BookingService) Assignment(ctx context.Context, u identity.User, id uuid.UUID) (booking.Assignment, error) {
	if u.Role != identity.RoleGuide && u.Role != identity.RoleDriver {
		return booking.Assignment{}, ErrForbidden
	}
	rows, err := s.repo.Assignments(ctx, u, &id, nil, nil, 0, 1)
	if err != nil {
		return booking.Assignment{}, err
	}
	if len(rows) == 0 {
		return booking.Assignment{}, tour.ErrTourNotFound
	}
	return rows[0], nil
}

// ------------------------------------------------------------------------------
// MarkAllRead отмечает сообщения владельца сессии.
func (s *BookingService) MarkAllRead(ctx context.Context, u identity.User) error {
	return s.repo.MarkAllRead(ctx, u.ID)
}

// ------------------------------------------------------------------------------
// UnreadCount считает непрочитанные сообщения владельца сессии.
func (s *BookingService) UnreadCount(ctx context.Context, u identity.User) (int64, error) {
	return s.repo.UnreadCount(ctx, u.ID)
}

// ------------------------------------------------------------------------------
// Remind разрешает ручную рассылку администратору.
func (s *BookingService) Remind(ctx context.Context, u identity.User, id uuid.UUID) (int64, error) {
	if u.Role != identity.RoleAdmin {
		return 0, ErrForbidden
	}
	return s.repo.Remind(ctx, id)
}

// ContractDocument получает актуальное расписание только после проверки доступа к договору.
// Участник и сумма берутся из версии договора, а не из текущего профиля и каталога.
func (s *BookingService) ContractDocument(ctx context.Context, u identity.User, n int64) (booking.Contract, booking.Departure, error) {
	c, err := s.Get(ctx, u, n)
	if err != nil {
		return booking.Contract{}, booking.Departure{}, err
	}
	trip, err := s.repo.Departure(ctx, c.ClientID, c.TourID)
	return c, trip, err
}
