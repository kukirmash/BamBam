package repository

import (
	"context"
	"errors"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// checkSeats запрещает удалить экскурсию с договорами или сократить лимит ниже занятого.
func checkSeats(tx *gorm.DB, id uuid.UUID, limit int32) error {
	var n int64
	table := "occupied_seats"
	if limit == 0 {
		table = "contracts"
	}
	if err := tx.Table(table).Where("tour_id=?", id).Count(&n).Error; err != nil {
		return err
	}
	if n > int64(limit) {
		return booking.Conflict("у экскурсии есть договоры, проверьте лимит мест или используйте отмену")
	}
	return nil
}

// ------------------------------------------------------------------------------
// settleTrip закрывает продажи и обрабатывает договоры под блокировкой экскурсии.
func settleTrip(tx *gorm.DB, s tour.State) error {
	if s.Status != tour.Cancelled && s.Status != tour.Running {
		return nil
	}
	var rows []contractRow
	q := tx.Table("contracts").Where("tour_id=? AND number IN (SELECT number FROM occupied_seats WHERE tour_id=?)", s.ID, s.ID)
	if s.Status == tour.Running {
		q = q.Where("document->>'status' <> ?", booking.Paid)
	}
	if err := q.Find(&rows).Error; err != nil {
		return err
	}
	reason := "Регистрация закрыта"
	if s.Reason != nil {
		reason = *s.Reason
	}
	now := time.Now().UTC()
	for i := range rows {
		row := &rows[i]
		row.Document.Expire(now)
		if row.Document.Status == booking.Expired {
			continue
		}
		if err := row.Document.Cancel(reason, now); err != nil {
			return err
		}
		if err := saveContract(tx, row); err != nil {
			return err
		}
	}
	if s.Status == tour.Cancelled {
		return nil
	}
	return tx.Exec(`INSERT INTO attendance(tour_id,client_id,guide_id,result,contract_number)
 SELECT tour_id,client_id,?,'Не явился',number FROM contracts WHERE tour_id=? AND document#>>'{ticket,status}'=?
 ON CONFLICT(tour_id,client_id) DO NOTHING`, s.GuideID, s.ID, booking.Active).Error
}

// ------------------------------------------------------------------------------
// Group показывает действующие билеты администратору и назначенному гиду.
func (r *BookingRepository) Group(ctx context.Context, id uuid.UUID, guide *uuid.UUID, query string) ([]tour.Participant, error) {
	items := []tour.Participant{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		item, err := findTour(tx.Clauses(clause.Locking{Strength: "SHARE"}), id)
		if err != nil {
			return err
		}
		if guide != nil && item.Snapshot().GuideID != *guide {
			return booking.ErrForbidden
		}
		q := tx.Table("contracts c").Select(`c.document#>>'{ticket,number}' AS number,c.document#>>'{ticket,name}' AS name,
 c.document#>>'{passenger,phone}' AS phone,coalesce(a.result,'Не проверен') AS attendance`).
			Joins("LEFT JOIN attendance a ON a.contract_number=c.number").Where("c.tour_id=? AND c.document#>>'{ticket,status}'=?", id, booking.Active)
		if query != "" {
			q = q.Where(`(strpos(lower(c.document#>>'{ticket,name}'),lower(?))>0 OR c.document#>>'{ticket,number}'=? OR c.document#>>'{ticket,qrCode}'=?)`, query, query, query)
		}
		return q.Order("c.number").Scan(&items).Error
	})
	return items, err
}

// ------------------------------------------------------------------------------
// CheckIn связывает подтверждение личности с действующим билетом и назначенным гидом.
func (r *BookingRepository) CheckIn(ctx context.Context, id, guide uuid.UUID, key string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		t, err := lockTrip(tx, id)
		if err != nil {
			return err
		}
		if t.GuideID != guide {
			return booking.ErrForbidden
		}
		if !t.Published || t.Status != tour.Planned || t.RegistrationClosedAt != nil {
			return booking.Conflict("регистрация закрыта")
		}
		var row contractRow
		err = tx.Table("contracts").Where("tour_id=? AND document#>>'{ticket,status}'=?", id, booking.Active).
			Where("(document#>>'{ticket,number}'=? OR document#>>'{ticket,qrCode}'=?)", key, key).Take(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return booking.Conflict("действующий билет не найден в группе")
		}
		if err != nil {
			return err
		}
		result := tx.Exec(`INSERT INTO attendance(tour_id,client_id,guide_id,result,contract_number)
 VALUES(?,?,?,'Присутствовал',?) ON CONFLICT DO NOTHING`, id, row.ClientID, guide, row.Number)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return booking.Conflict("билет уже отмечен")
		}
		return nil
	})
}

// ------------------------------------------------------------------------------
// Report дополняет итог экскурсии фактической явкой и журналом происшествий.
func (r *BookingRepository) Report(ctx context.Context, id uuid.UUID, guide *uuid.UUID) (tour.Report, error) {
	db := r.db.WithContext(ctx)
	t, err := findTour(db, id)
	if err != nil {
		return tour.Report{}, err
	}
	if guide != nil && t.Snapshot().GuideID != *guide {
		return tour.Report{}, booking.ErrForbidden
	}
	var row reportRow
	err = db.Table("tour_reports").Take(&row, "tour_id=?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return buildReport(db, t)
	}
	return row.Report, err
}

// ------------------------------------------------------------------------------
// reportRow хранит неизменяемую копию принятого отчёта.
type reportRow struct {
	TourID uuid.UUID
	Report tour.Report `gorm:"type:jsonb;serializer:json"`
}

// ------------------------------------------------------------------------------
// buildReport формирует снимок на момент приёма отчёта либо для старых экскурсий.
func buildReport(db *gorm.DB, t tour.Tour) (tour.Report, error) {
	id := t.Snapshot().ID
	report, err := t.Report()
	if err != nil {
		return tour.Report{}, err
	}
	var stats struct{ Present, Absent int }
	err = db.Table("attendance").Select("count(*) FILTER(WHERE result='Присутствовал') AS present,count(*) FILTER(WHERE result='Не явился') AS absent").Where("tour_id=?", id).Scan(&stats).Error
	if err != nil {
		return tour.Report{}, err
	}
	report.Present, report.Absent = stats.Present, stats.Absent
	err = db.Table("incidents").Select("id,occurred_at,description,decision").Where("tour_id=? AND deleted_at IS NULL", id).Order("occurred_at,id").Find(&report.Incidents).Error
	return report, err
}
