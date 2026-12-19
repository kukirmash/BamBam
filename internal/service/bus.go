package service

import (
	"context"

	"bambam/internal/domain/fleet"
	"bambam/internal/domain/identity"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// BusRepository хранит агрегаты автопарка.
type BusRepository interface {
	Create(context.Context, fleet.Bus) error
	Get(context.Context, uuid.UUID) (fleet.Bus, error)
	List(context.Context, int, int) ([]fleet.Bus, error)
	Update(context.Context, uuid.UUID, func(fleet.Bus) (fleet.Bus, error)) (fleet.Bus, error)
	Delete(context.Context, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// BusService координирует регистрацию автобусов в бюро.
type BusService struct{ repo BusRepository }

// ------------------------------------------------------------------------------
// NewBusService передаёт сервису хранилище автопарка.
func NewBusService(repo BusRepository) *BusService { return &BusService{repo: repo} }

// ------------------------------------------------------------------------------
// Register разрешает администратору зарегистрировать автобус с проверенными характеристиками.
func (s *BusService) Register(ctx context.Context, actor identity.User, plate string, capacity int32, available bool) (fleet.Bus, error) {
	if actor.Role != identity.RoleAdmin {
		return fleet.Bus{}, ErrForbidden
	}
	bus, err := fleet.NewBus(plate, capacity, available)
	if err != nil {
		return fleet.Bus{}, err
	}
	if err = s.repo.Create(ctx, bus); err != nil {
		return fleet.Bus{}, err
	}
	return bus, nil
}

// ------------------------------------------------------------------------------
// BusInput отличает пропущенные поля от нулевой вместимости и признака false.
type BusInput struct {
	Plate     *string `json:"plate"`
	Capacity  *int32  `json:"capacity"`
	Available *bool   `json:"available"`
}

// ------------------------------------------------------------------------------
// Create проверяет полноту карточки перед регистрацией автобуса.
func (s *BusService) Create(ctx context.Context, actor identity.User, in BusInput) (fleet.Bus, error) {
	if actor.Role != identity.RoleAdmin {
		return fleet.Bus{}, ErrForbidden
	}
	if in.Plate == nil || in.Capacity == nil || in.Available == nil {
		return fleet.Bus{}, fleet.ErrInvalidBus
	}
	return s.Register(ctx, actor, *in.Plate, *in.Capacity, *in.Available)
}

// ------------------------------------------------------------------------------
// Get возвращает администратору карточку автобуса.
func (s *BusService) Get(ctx context.Context, actor identity.User, id uuid.UUID) (fleet.Bus, error) {
	if actor.Role != identity.RoleAdmin {
		return fleet.Bus{}, ErrForbidden
	}
	return s.repo.Get(ctx, id)
}

// ------------------------------------------------------------------------------
// List выдаёт страницу автопарка администратору.
func (s *BusService) List(ctx context.Context, actor identity.User, page, limit int) ([]fleet.Bus, error) {
	if actor.Role != identity.RoleAdmin {
		return nil, ErrForbidden
	}
	return s.repo.List(ctx, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Update проверяет итоговые характеристики автобуса с учётом метода PUT или PATCH.
func (s *BusService) Update(ctx context.Context, actor identity.User, id uuid.UUID, in BusInput, replace bool) (fleet.Bus, error) {
	if actor.Role != identity.RoleAdmin {
		return fleet.Bus{}, ErrForbidden
	}
	if in == (BusInput{}) || replace && (in.Plate == nil || in.Capacity == nil || in.Available == nil) {
		return fleet.Bus{}, fleet.ErrInvalidBus
	}
	return s.repo.Update(ctx, id, func(b fleet.Bus) (fleet.Bus, error) {
		plate, capacity, available := b.Plate(), b.Capacity(), b.Available()
		if in.Plate != nil {
			plate = *in.Plate
		}
		if in.Capacity != nil {
			capacity = *in.Capacity
		}
		if in.Available != nil {
			available = *in.Available
		}
		return fleet.RestoreBus(id, plate, capacity, available)
	})
}

// ------------------------------------------------------------------------------
// Delete разрешает администратору убрать автобус из справочника.
func (s *BusService) Delete(ctx context.Context, actor identity.User, id uuid.UUID) error {
	if actor.Role != identity.RoleAdmin {
		return ErrForbidden
	}
	return s.repo.Delete(ctx, id)
}
