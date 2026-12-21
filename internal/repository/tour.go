package repository

import (
	"context"
	"errors"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/catalog"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// TourRepository хранит расписание экскурсий и резервирует ресурсы при планировании.
type TourRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewTourRepository подключает расписание к PostgreSQL.
func NewTourRepository(db *gorm.DB) *TourRepository { return &TourRepository{db: db} }

// ------------------------------------------------------------------------------
// findTour загружает актуальное состояние экскурсии, исключая архив.
func findTour(db *gorm.DB, id uuid.UUID) (tour.Tour, error) {
	var state tour.State
	err := db.Table("tours").Where("deleted_at IS NULL").Take(&state, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tour.Tour{}, tour.ErrTourNotFound
	}
	if err != nil {
		return tour.Tour{}, err
	}
	return tour.Restore(state), nil
}

// ------------------------------------------------------------------------------
// Get возвращает карточку одной экскурсии.
func (r *TourRepository) Get(ctx context.Context, id uuid.UUID) (tour.Tour, error) {
	return findTour(r.db.WithContext(ctx), id)
}

// ------------------------------------------------------------------------------
// List применяет фильтры до пагинации и сортирует экскурсии по времени начала.
func (r *TourRepository) List(ctx context.Context, f tour.Filter, offset, limit int) ([]tour.Tour, error) {
	q := r.db.WithContext(ctx).Table("tours").Where("deleted_at IS NULL")
	if f.GuideID != nil {
		q = q.Where("guide_id = ?", *f.GuideID)
	}
	if f.DriverID != nil {
		q = q.Where("driver_id = ?", *f.DriverID)
	}
	if f.BusID != nil {
		q = q.Where("bus_id = ?", *f.BusID)
	}
	if f.RouteID != nil {
		q = q.Where("route_id = ?", *f.RouteID)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.From != nil {
		q = q.Where("starts_at >= ?", *f.From)
	}
	if f.To != nil {
		q = q.Where("starts_at < ?", *f.To)
	}
	var rows []tour.State
	if err := q.Order("starts_at,id").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]tour.Tour, len(rows))
	for i, state := range rows {
		items[i] = tour.Restore(state)
	}
	return items, nil
}

// ------------------------------------------------------------------------------
// resource задаёт имена таблицы и ключей только из доверенного набора.
type resource struct{ table, key, column, label string }

// ------------------------------------------------------------------------------
// Ресурсы блокируются всегда в порядке гид, водитель, автобус.
var (
	guideResource  = resource{"guides", "user_id", "guide_id", "гид"}
	driverResource = resource{"drivers", "user_id", "driver_id", "водитель"}
	busResource    = resource{"buses", "id", "bus_id", "автобус"}
)

// ------------------------------------------------------------------------------
// reserve выбирает свободный ресурс и блокирует его до фиксации плана.
// Повторная проверка отдельным запросом видит назначения, зафиксированные за время ожидания.
func (res resource) reserve(tx *gorm.DB, id uuid.UUID, p tour.Plan, requested *uuid.UUID) (uuid.UUID, error) {
	where := "r.available AND NOT EXISTS (SELECT 1 FROM tours t WHERE t." + res.column + " = r." + res.key + `
 AND t.id <> ? AND t.deleted_at IS NULL AND t.status IN ('Запланирована','Проводится')
 AND t.starts_at < ? AND t.ends_at > ?)`
	args := []any{id, p.EndsAt, p.StartsAt}
	if requested != nil {
		where += " AND r." + res.key + " = ?"
		args = append(args, *requested)
	}
	order := "r." + res.key
	if res == busResource {
		where += " AND r.deleted_at IS NULL AND r.capacity >= ?"
		args = append(args, p.SeatLimit)
		order = "r.capacity, r.id"
	} else if requested == nil {
		local := p.StartsAt.In(time.FixedZone("MSK", 3*3600))
		start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
		end := start.AddDate(0, 0, 1)
		order = `COALESCE((SELECT SUM(LEAST(t.ends_at,?) - GREATEST(t.starts_at,?))
 FROM tours t WHERE t.` + res.column + ` = r.user_id AND t.id <> ? AND t.deleted_at IS NULL
 AND t.status <> 'Отменена' AND t.starts_at < ? AND t.ends_at > ?), interval '0'),r.user_id`
		args = append(args, end, start, id, end, start)
	}
	query := "SELECT r." + res.key + " AS chosen FROM " + res.table + " r WHERE " + where + " ORDER BY " + order + " LIMIT 1 FOR UPDATE OF r"
	for {
		var row struct{ Chosen uuid.UUID }
		result := tx.Raw(query, args...).Scan(&row)
		if result.Error != nil {
			return uuid.Nil, result.Error
		}
		if result.RowsAffected == 0 {
			return uuid.Nil, &tour.Shortage{Resource: res.label, Start: p.StartsAt, End: p.EndsAt}
		}
		var conflicts int64
		err := tx.Table("tours").Where(res.column+" = ? AND id <> ? AND deleted_at IS NULL", row.Chosen, id).
			Where("status IN ? AND starts_at < ? AND ends_at > ?", []tour.Status{tour.Planned, tour.Running}, p.EndsAt, p.StartsAt).Count(&conflicts).Error
		if err != nil {
			return uuid.Nil, err
		}
		if conflicts == 0 {
			return row.Chosen, nil
		}
		if requested != nil {
			return uuid.Nil, &tour.Shortage{Resource: res.label, Start: p.StartsAt, End: p.EndsAt}
		}
	}
}

// ------------------------------------------------------------------------------
// schedule проверяет действующий маршрут и подтверждает назначения в одной транзакции.
func schedule(tx *gorm.DB, id uuid.UUID, p tour.Plan) (tour.Tour, error) {
	var route struct{ Format catalog.RouteFormat }
	err := tx.Table("routes").Select("format").Clauses(clause.Locking{Strength: "SHARE"}).Take(&route, "id = ? AND deleted_at IS NULL", p.RouteID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tour.Tour{}, tour.Invalid("Маршрут не найден")
	}
	if err != nil {
		return tour.Tour{}, err
	}
	if err = p.CheckFormat(route.Format); err != nil {
		return tour.Tour{}, err
	}
	var found bool
	if err = tx.Raw("SELECT EXISTS(SELECT 1 FROM points WHERE id=?)", p.MeetingPointID).Scan(&found).Error; err != nil {
		return tour.Tour{}, err
	}
	if !found {
		return tour.Tour{}, tour.Invalid("Место встречи не найдено")
	}
	var guide *uuid.UUID
	if p.GuideID != uuid.Nil {
		guide = &p.GuideID
	}
	p.GuideID, err = guideResource.reserve(tx, id, p, guide)
	if err != nil {
		return tour.Tour{}, err
	}
	if route.Format == catalog.RouteBus {
		driver, err := driverResource.reserve(tx, id, p, p.DriverID)
		if err != nil {
			return tour.Tour{}, err
		}
		bus, err := busResource.reserve(tx, id, p, p.BusID)
		if err != nil {
			return tour.Tour{}, err
		}
		p.DriverID = &driver
		p.BusID = &bus
	}
	return tour.Schedule(id, p, route.Format)
}

// ------------------------------------------------------------------------------
// saveTour записывает план и назначения вместе, включая обнуление необязательных полей.
func saveTour(tx *gorm.DB, item tour.Tour, create bool) error {
	state := item.Snapshot()
	q := tx.Table("tours")
	var err error
	if create {
		err = q.Create(&state).Error
	} else {
		err = q.Where("id = ?", state.ID).Select("*").Omit("id").Updates(&state).Error
	}
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return tour.Invalid("Место сбора не найдено")
	}
	if err != nil {
		return err
	}
	return scheduleStaff(tx, state)
}

// ------------------------------------------------------------------------------
// Create публикует только укомплектованную экскурсию.
func (r *TourRepository) Create(ctx context.Context, p tour.Plan) (tour.Tour, error) {
	var result tour.Tour
	err := audited(ctx, r.db, func(tx *gorm.DB) error {
		item, err := schedule(tx, uuid.New(), p)
		if err != nil {
			return err
		}
		result = item
		if err = saveTour(tx, item, true); err != nil {
			return err
		}
		return notifyStaff(tx, item.Snapshot(), "Назначена новая экскурсия. Подтвердите участие.")
	})
	return result, err
}

// ------------------------------------------------------------------------------
// Reschedule сохраняет новый план после проверки доступности всех ресурсов.
func (r *TourRepository) Reschedule(ctx context.Context, id uuid.UUID, prepare func(tour.Plan) (tour.Plan, error)) (tour.Tour, error) {
	var result tour.Tour
	err := audited(ctx, r.db, func(tx *gorm.DB) error {
		old, err := findTour(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if err = old.CanReschedule(); err != nil {
			return err
		}
		plan, err := prepare(old.Snapshot().Plan)
		if err != nil {
			return err
		}
		if err = checkSeats(tx, id, plan.SeatLimit); err != nil {
			return err
		}
		result, err = schedule(tx, id, plan)
		if err != nil {
			return err
		}
		if !result.KeepApprovals(old.Snapshot()) {
			var held int64
			if err = tx.Table("occupied_seats").Where("tour_id=?", id).Count(&held).Error; err != nil {
				return err
			}
			if held > 0 {
				return booking.Conflict("у экскурсии есть действующие договоры, смена задания требует повторного согласования")
			}
		}
		if err = saveTour(tx, result, false); err != nil {
			return err
		}
		before, after := old.Snapshot(), result.Snapshot()
		if before.GuideID != after.GuideID {
			if err = notify(tx, uuid.NewString(), before.GuideID, id, "Назначение гида снято."); err != nil {
				return err
			}
		}
		if before.DriverID != nil && (after.DriverID == nil || *before.DriverID != *after.DriverID) {
			if err = notify(tx, uuid.NewString(), *before.DriverID, id, "Назначение водителя снято."); err != nil {
				return err
			}
		}
		return notifyStaff(tx, result.Snapshot(), "План экскурсии обновлён.")
	})
	return result, err
}

// ------------------------------------------------------------------------------
// ChangeStatus защищает переход от конкурирующих команд и замены гида.
func (r *TourRepository) ChangeStatus(ctx context.Context, id uuid.UUID, change func(*tour.Tour) error) error {
	return audited(ctx, r.db, func(tx *gorm.DB) error {
		item, err := findTour(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		before := item.Snapshot()
		if err = change(&item); err != nil {
			return err
		}
		after := item.Snapshot()
		if after.Status == tour.Planned {
			if before.GuideApproval == after.GuideApproval && before.DriverApproval == after.DriverApproval {
				return nil
			}
			msg := "Решение по назначению изменено."
			if after.GuideApproval == "declined" || after.DriverApproval == "declined" {
				msg = "Сотрудник отказался от экскурсии. Требуется замена."
			}
			if after.Published {
				msg = "Состав согласован. Продажи открыты."
				if err = notifyStaff(tx, after, msg); err != nil {
					return err
				}
			}
			if err = notifyAdmins(tx, id, msg); err != nil {
				return err
			}
		}
		if item.Snapshot().Status == tour.Completed {
			var stopped int64
			if err = tx.Table("incidents").Where("tour_id=? AND deleted_at IS NULL AND decision=?", id, tour.Stop).Count(&stopped).Error; err != nil {
				return err
			}
			if stopped > 0 {
				return tour.ErrTransition
			}
		}
		if err = settleTrip(tx, item.Snapshot()); err != nil {
			return err
		}
		if err = saveTour(tx, item, false); err != nil {
			return err
		}
		state := item.Snapshot()
		if state.Status == tour.Completed || state.Status == tour.Interrupted {
			report, err := buildReport(tx, item)
			if err != nil {
				return err
			}
			return tx.Table("tour_reports").Create(&reportRow{TourID: id, Report: report}).Error
		}
		if state.Status == tour.Cancelled {
			return notifyStaff(tx, state, "Экскурсия отменена. "+*state.Reason)
		}
		return nil
	})
}

// ------------------------------------------------------------------------------
// Delete архивирует экскурсию, сохраняя ссылки из журнала происшествий.
func (r *TourRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return audited(ctx, r.db, func(tx *gorm.DB) error {
		item, err := findTour(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if err = item.CanDelete(); err != nil {
			return err
		}
		if err = checkSeats(tx, id, 0); err != nil {
			return err
		}
		if err = tx.Exec("DELETE FROM notifications WHERE tour_id=? AND event_key LIKE 'reminder-%'", id).Error; err != nil {
			return err
		}
		return tx.Table("tours").Where("id = ?", id).Update("deleted_at", gorm.Expr("now()")).Error
	})
}

// ------------------------------------------------------------------------------
// Preview использует подбор расписания без сохранения экскурсии и назначений.
func (r *TourRepository) Preview(ctx context.Context, id uuid.UUID, p tour.Plan) (tour.Plan, error) {
	var plan tour.Plan
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if id == uuid.Nil {
			id = uuid.New()
		} else {
			old, err := findTour(tx, id)
			if err != nil {
				return err
			}
			if err = old.CanReschedule(); err != nil {
				return err
			}
			if err = checkSeats(tx, id, p.SeatLimit); err != nil {
				return err
			}
		}
		item, err := schedule(tx, id, p)
		if err != nil {
			return err
		}
		plan = item.Snapshot().Plan
		return nil
	})
	return plan, err
}
