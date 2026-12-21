package service

import (
	"context"
	"time"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// TourRepository сохраняет экскурсию и назначения в одной транзакции.
type TourRepository interface {
	Preview(context.Context, uuid.UUID, tour.Plan) (tour.Plan, error)
	Create(context.Context, tour.Plan) (tour.Tour, error)
	Get(context.Context, uuid.UUID) (tour.Tour, error)
	List(context.Context, tour.Filter, int, int) ([]tour.Tour, error)
	Reschedule(context.Context, uuid.UUID, func(tour.Plan) (tour.Plan, error)) (tour.Tour, error)
	ChangeStatus(context.Context, uuid.UUID, func(*tour.Tour) error) error
	Delete(context.Context, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// TourService координирует планирование и команды гида.
type TourService struct{ repo TourRepository }

// ------------------------------------------------------------------------------
// NewTourService подключает хранилище расписания.
func NewTourService(repo TourRepository) *TourService { return &TourService{repo: repo} }

// ------------------------------------------------------------------------------
// TourInput не содержит статуса и фактических данных о ходе программы.
type TourInput struct {
	RouteID        *uuid.UUID       `json:"routeId"`
	MeetingPointID *uuid.UUID       `json:"meetingPointId"`
	StartsAt       *time.Time       `json:"startsAt"`
	EndsAt         *time.Time       `json:"endsAt"`
	Price          *decimal.Decimal `json:"price"`
	SeatLimit      *int32           `json:"seatLimit"`
	GuideID        *uuid.UUID       `json:"guideId"`
	DriverID       *uuid.UUID       `json:"driverId"`
	BusID          *uuid.UUID       `json:"busId"`
	PickupPlace    *string          `json:"pickupPlace"`
	PickupAt       *time.Time       `json:"pickupAt"`
}

// ------------------------------------------------------------------------------
// plan объединяет PATCH с текущей карточкой. Для POST и PUT используется пустой план.
func (in TourInput) plan(p tour.Plan) (tour.Plan, error) {
	if in == (TourInput{}) {
		return p, tour.Invalid("Передайте параметры экскурсии")
	}
	if in.RouteID != nil {
		p.RouteID = *in.RouteID
	}
	if in.MeetingPointID != nil {
		p.MeetingPointID = *in.MeetingPointID
	}
	if in.StartsAt != nil {
		p.StartsAt = in.StartsAt.UTC().Truncate(time.Microsecond)
	}
	if in.EndsAt != nil {
		p.EndsAt = in.EndsAt.UTC().Truncate(time.Microsecond)
	}
	if in.Price != nil {
		p.Price = *in.Price
	}
	if in.SeatLimit != nil {
		p.SeatLimit = *in.SeatLimit
	}
	if in.GuideID != nil {
		if *in.GuideID == uuid.Nil {
			return p, tour.Invalid("Пустой UUID гида")
		}
		p.GuideID = *in.GuideID
	}
	if in.DriverID != nil {
		p.DriverID = in.DriverID
	}
	if in.BusID != nil {
		p.BusID = in.BusID
	}
	if in.PickupPlace != nil {
		p.PickupPlace = in.PickupPlace
	}
	if in.PickupAt != nil {
		at := in.PickupAt.UTC().Truncate(time.Microsecond)
		p.PickupAt = &at
	}
	return p, p.Validate()
}

// ------------------------------------------------------------------------------
// Create планирует экскурсию по команде администратора.
func (s *TourService) Create(ctx context.Context, actor identity.User, in TourInput) (tour.Tour, error) {
	if actor.Role != identity.RoleAdmin {
		return tour.Tour{}, ErrForbidden
	}
	plan, err := in.plan(tour.Plan{})
	if err != nil {
		return tour.Tour{}, err
	}
	return s.repo.Create(ctx, plan)
}

// ------------------------------------------------------------------------------
// Get возвращает полную карточку администратору.
func (s *TourService) Get(ctx context.Context, actor identity.User, id uuid.UUID) (tour.Tour, error) {
	if actor.Role != identity.RoleAdmin {
		return tour.Tour{}, ErrForbidden
	}
	return s.repo.Get(ctx, id)
}

// ------------------------------------------------------------------------------
// List выдаёт администратору расписание с фильтрами и пагинацией.
func (s *TourService) List(ctx context.Context, actor identity.User, f tour.Filter, page, limit int) ([]tour.Tour, error) {
	if actor.Role != identity.RoleAdmin {
		return nil, ErrForbidden
	}
	return s.repo.List(ctx, f, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Update повторно проверяет ресурсы при любом изменении плана.
func (s *TourService) Update(ctx context.Context, actor identity.User, id uuid.UUID, in TourInput, replace bool) (tour.Tour, error) {
	if actor.Role != identity.RoleAdmin {
		return tour.Tour{}, ErrForbidden
	}
	return s.repo.Reschedule(ctx, id, func(p tour.Plan) (tour.Plan, error) {
		if replace {
			p = tour.Plan{}
		}
		return in.plan(p)
	})
}

// ------------------------------------------------------------------------------
// Delete разрешает архивировать экскурсию только администратору.
func (s *TourService) Delete(ctx context.Context, actor identity.User, id uuid.UUID) error {
	if actor.Role != identity.RoleAdmin {
		return ErrForbidden
	}
	return s.repo.Delete(ctx, id)
}

// ------------------------------------------------------------------------------
// StatusInput принимает команду смены состояния и сведения об итоге программы.
type StatusInput struct {
	Status     tour.Status `json:"status"`
	Reason     string      `json:"reason"`
	Deviations string      `json:"deviations"`
}

// ------------------------------------------------------------------------------
// ChangeStatus сверяет роль и назначение под блокировкой актуальной экскурсии.
func (s *TourService) ChangeStatus(ctx context.Context, actor identity.User, id uuid.UUID, in StatusInput) error {
	if actor.Role != identity.RoleAdmin && actor.Role != identity.RoleGuide {
		return ErrForbidden
	}
	if in.Status == tour.Cancelled && actor.Role != identity.RoleAdmin {
		return ErrForbidden
	}
	if actor.Role == identity.RoleAdmin && in.Status != tour.Cancelled {
		return ErrForbidden
	}
	return s.repo.ChangeStatus(ctx, id, func(t *tour.Tour) error {
		now := time.Now().UTC().Truncate(time.Microsecond)
		switch in.Status {
		case tour.Cancelled:
			if in.Deviations != "" {
				return tour.Invalid("При отмене укажите только причину")
			}
			return t.Cancel(in.Reason)
		case tour.Running:
			if in.Reason != "" || in.Deviations != "" {
				return tour.Invalid("При начале укажите только статус")
			}
			return t.Start(actor.ID, now)
		case tour.Completed, tour.Interrupted:
			return t.Finish(actor.ID, in.Status, in.Reason, in.Deviations, now)
		default:
			return tour.Invalid("Неизвестный целевой статус")
		}
	})
}

// ------------------------------------------------------------------------------
// Approve привязывает решение к сотруднику текущей сессии.
func (s *TourService) Approve(ctx context.Context, u identity.User, id uuid.UUID, accept bool) error {
	if u.Role != identity.RoleGuide && u.Role != identity.RoleDriver {
		return ErrForbidden
	}
	return s.repo.ChangeStatus(ctx, id, func(t *tour.Tour) error { return t.Approve(u.ID, accept) })
}

// ------------------------------------------------------------------------------
// Preview проверяет полный план до создания или замены экскурсии.
func (s *TourService) Preview(ctx context.Context, u identity.User, id uuid.UUID, in TourInput) (tour.Plan, error) {
	if u.Role != identity.RoleAdmin {
		return tour.Plan{}, ErrForbidden
	}
	p, err := in.plan(tour.Plan{})
	if err != nil {
		return tour.Plan{}, err
	}
	return s.repo.Preview(ctx, id, p)
}
