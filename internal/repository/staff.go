package repository

import (
	"context"
	"encoding/json"
	"errors"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// audited ограничивает действие инициатора одной транзакцией PostgreSQL.
func audited(ctx context.Context, db *gorm.DB, work func(*gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT set_config('app.actor',?,true)", identity.Initiator(ctx)).Error; err != nil {
			return err
		}
		return work(tx)
	})
}

// ------------------------------------------------------------------------------
// staffQuery объединяет только действующих сотрудников с их профилями.
func staffQuery(db *gorm.DB) *gorm.DB {
	return db.Table("users u").Select("u.id,u.role,u.first_name,u.last_name,u.middle_name,u.phone,u.email,u.birth_date,coalesce(g.available,d.available) AS available,coalesce(g.hourly_rate,d.hourly_rate) AS hourly_rate").
		Joins("LEFT JOIN guides g ON u.id=g.user_id").Joins("LEFT JOIN drivers d ON u.id=d.user_id").
		Where("u.deleted_at IS NULL AND u.role IN ('GUIDE','DRIVER')")
}

// ------------------------------------------------------------------------------
// Staff возвращает страницу справочника без паролей.
func (r *AuthRepository) Staff(ctx context.Context, id *uuid.UUID, offset, limit int) ([]identity.Staff, error) {
	rows := []identity.Staff{}
	q := staffQuery(r.db.WithContext(ctx))
	if id != nil {
		q = q.Where("u.id=?", *id)
	}
	err := q.Order("u.last_name,u.id").Limit(limit).Offset(offset).Find(&rows).Error
	if err == nil && id != nil && len(rows) == 0 {
		return nil, identity.ErrNotFound
	}
	return rows, err
}

// ------------------------------------------------------------------------------
// EditStaff блокирует ту же строку ресурса, что и при подборе экскурсии.
func (r *AuthRepository) EditStaff(ctx context.Context, id uuid.UUID, remove bool, apply func(*identity.Staff) error) (identity.Staff, error) {
	var item identity.Staff
	err := audited(ctx, r.db, func(tx *gorm.DB) error {
		err := staffQuery(tx).Clauses(clause.Locking{Strength: "UPDATE", Table: clause.Table{Name: "u"}}).Take(&item, "u.id=?", id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return identity.ErrNotFound
		}
		if err != nil {
			return err
		}
		table, column := "guides", "guide_id"
		if item.Role == identity.RoleDriver {
			table, column = "drivers", "driver_id"
		}
		if err = tx.Exec("SELECT user_id FROM "+table+" WHERE user_id=? FOR UPDATE", id).Error; err != nil {
			return err
		}
		before, err := json.Marshal(item)
		if err != nil {
			return err
		}
		if err = apply(&item); err != nil {
			return err
		}
		if !item.Available || remove {
			var ids []uuid.UUID
			if err = tx.Table("tours").Where(column+"=? AND deleted_at IS NULL AND status IN ?", id, []tour.Status{tour.Planned, tour.Running}).Pluck("id", &ids).Error; err != nil {
				return err
			}
			if len(ids) > 0 {
				return &identity.StaffBusy{TourIDs: ids}
			}
		}
		fields := map[string]any{"first_name": item.FirstName, "last_name": item.LastName, "middle_name": item.MiddleName, "phone": item.Phone, "email": item.Email, "birth_date": item.BirthDate}
		if remove {
			fields["deleted_at"] = gorm.Expr("now()")
			item.Available = false
			if err = tx.Exec("DELETE FROM sessions WHERE user_id=?", id).Error; err != nil {
				return err
			}
		}
		err = tx.Table("users").Where("id=?", id).Updates(fields).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return identity.ErrConflict
		}
		if err != nil {
			return err
		}
		if err = tx.Table(table).Where("user_id=?", id).Updates(map[string]any{"available": item.Available, "hourly_rate": item.HourlyRate}).Error; err != nil {
			return err
		}
		var after any
		if !remove {
			raw, err := json.Marshal(item)
			if err != nil {
				return err
			}
			after = string(raw)
		}
		return tx.Exec("INSERT INTO change_log(kind,object_id,previous,current_state) VALUES ('staff',?,?,?)", id.String(), string(before), after).Error
	})
	return item, err
}

// ------------------------------------------------------------------------------
// History находит также назначения, с которых ресурс уже снят.
func (r *AuthRepository) History(ctx context.Context, f identity.HistoryFilter, offset, limit int) ([]identity.Change, error) {
	items := []identity.Change{}
	q := r.db.WithContext(ctx).Table("change_log")
	if f.Kind != "" {
		q = q.Where("kind=?", f.Kind)
	}
	if f.ObjectID != "" {
		q = q.Where("object_id=?", f.ObjectID)
	}
	if f.TourID != nil {
		q = q.Where("tour_id=?", *f.TourID)
	}
	if f.Number > 0 {
		q = q.Where("contract_number=?", f.Number)
	}
	if f.ResourceID != nil {
		id := f.ResourceID.String()
		q = q.Where("kind='assignment' AND (? IN (previous->>'guide_id',previous->>'driver_id',previous->>'bus_id') OR ? IN (current_state->>'guide_id',current_state->>'driver_id',current_state->>'bus_id'))", id, id)
	}
	err := q.Order("id DESC").Limit(limit).Offset(offset).Find(&items).Error
	return items, err
}
