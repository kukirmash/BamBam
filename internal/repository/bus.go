package repository

import (
	"context"
	"errors"

	"bambam/internal/domain/fleet"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// BusRepository преобразует состояние автобуса в запись PostgreSQL.
type BusRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewBusRepository связывает автопарк с базой данных.
func NewBusRepository(db *gorm.DB) *BusRepository { return &BusRepository{db: db} }

// ------------------------------------------------------------------------------
// Create сохраняет автобус и сообщает о повторной регистрации госномера.
func (r *BusRepository) Create(ctx context.Context, b fleet.Bus) error {
	if b.ID() == uuid.Nil {
		return fleet.ErrInvalidID
	}
	err := r.db.WithContext(ctx).Table("buses").Create(map[string]any{
		"id": b.ID(), "plate": b.Plate(), "capacity": b.Capacity(), "available": b.Available(),
	}).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return fleet.ErrDuplicatePlate
	}
	return err
}

// ------------------------------------------------------------------------------
// busRow представляет строку справочника автобусов в PostgreSQL.
type busRow struct {
	ID        uuid.UUID
	Plate     string
	Capacity  int32
	Available bool
}

// ------------------------------------------------------------------------------
// findBus загружает действующую карточку с возможностью блокировки на запись.
func findBus(db *gorm.DB, id uuid.UUID) (fleet.Bus, error) {
	var row busRow
	err := db.Table("buses").Take(&row, "id = ? AND deleted_at IS NULL", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fleet.Bus{}, fleet.ErrBusNotFound
	}
	if err != nil {
		return fleet.Bus{}, err
	}
	return fleet.RestoreBus(row.ID, row.Plate, row.Capacity, row.Available)
}

// ------------------------------------------------------------------------------
// Get возвращает автобус по UUID.
func (r *BusRepository) Get(ctx context.Context, id uuid.UUID) (fleet.Bus, error) {
	return findBus(r.db.WithContext(ctx), id)
}

// ------------------------------------------------------------------------------
// List возвращает автобусы по госномеру, включая временно недоступные.
func (r *BusRepository) List(ctx context.Context, offset, limit int) ([]fleet.Bus, error) {
	var rows []busRow
	if err := r.db.WithContext(ctx).Table("buses").Where("deleted_at IS NULL").Order("plate,id").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]fleet.Bus, 0, len(rows))
	for _, row := range rows {
		b, err := fleet.RestoreBus(row.ID, row.Plate, row.Capacity, row.Available)
		if err != nil {
			return nil, err
		}
		items = append(items, b)
	}
	return items, nil
}

// ------------------------------------------------------------------------------
// changeBus блокирует карточку и проверяет действующие экскурсии перед записью истории.
func (r *BusRepository) changeBus(ctx context.Context, id uuid.UUID, apply func(fleet.Bus) (fleet.Bus, error), remove bool) (fleet.Bus, error) {
	var result fleet.Bus
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		b, err := findBus(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		result, err = apply(b)
		if err != nil {
			return err
		}
		var ids []uuid.UUID
		err = tx.Table("tours").Where("deleted_at IS NULL AND bus_id = ? AND status NOT IN ? AND (ends_at > now() OR status = ?)", id, []string{"Отменена", "Проведена", "Прервана"}, "Проводится").
			Where("seat_limit > ? OR NOT ?", result.Capacity(), result.Available()).Order("id").Pluck("id", &ids).Error
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			return &fleet.BusInUse{TourIDs: ids}
		}
		if err = tx.Exec("INSERT INTO bus_history(bus_id,previous) SELECT id,to_jsonb(b) FROM buses b WHERE id = ?", id).Error; err != nil {
			return err
		}
		fields := map[string]any{"plate": result.Plate(), "capacity": result.Capacity(), "available": result.Available()}
		if remove {
			fields["deleted_at"] = gorm.Expr("now()")
		}
		err = tx.Table("buses").Where("id = ?", id).Updates(fields).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return fleet.ErrDuplicatePlate
		}
		return err
	})
	return result, err
}

// ------------------------------------------------------------------------------
// Update атомарно изменяет характеристики и сохраняет предыдущую версию.
func (r *BusRepository) Update(ctx context.Context, id uuid.UUID, apply func(fleet.Bus) (fleet.Bus, error)) (fleet.Bus, error) {
	return r.changeBus(ctx, id, apply, false)
}

// ------------------------------------------------------------------------------
// Delete архивирует автобус без потери связей с прошлыми экскурсиями.
func (r *BusRepository) Delete(ctx context.Context, id uuid.UUID) error {
	_, err := r.changeBus(ctx, id, func(b fleet.Bus) (fleet.Bus, error) { b.SetAvailable(false); return b, nil }, true)
	return err
}
