package repository

import (
	"context"
	"fmt"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ------------------------------------------------------------------------------
// notify сохраняет сообщение единожды при повторном ответе банка.
func notify(tx *gorm.DB, key string, user, trip uuid.UUID, message string) error {
	return tx.Exec("INSERT INTO notifications(event_key,user_id,tour_id,message) VALUES (?,?,?,?) ON CONFLICT DO NOTHING", key, user, trip, message).Error
}

// ------------------------------------------------------------------------------
// notifyStaff уведомляет назначенных сотрудников о смене задания.
func notifyStaff(tx *gorm.DB, s tour.State, message string) error {
	if err := notify(tx, uuid.NewString(), s.GuideID, s.ID, message); err != nil {
		return err
	}
	if s.DriverID != nil {
		return notify(tx, uuid.NewString(), *s.DriverID, s.ID, message)
	}
	return nil
}

// ------------------------------------------------------------------------------
// notifyContract сообщает владельцу договора об отмене и результате возврата.
func notifyContract(tx *gorm.DB, c booking.Contract) error {
	if c.Ticket != nil {
		if c.Ticket.Status == booking.Active {
			if err := scheduleTickets(tx, c.TourID, c.Number); err != nil {
				return err
			}
		} else if err := tx.Exec("DELETE FROM notifications WHERE event_key=?", fmt.Sprintf("reminder-ticket-%d", c.Number)).Error; err != nil {
			return err
		}
	}
	if c.CancellationReason != "" {
		if err := notify(tx, fmt.Sprintf("cancel-%d", c.Number), c.ClientID, c.TourID, fmt.Sprintf("Принята отмена по договору №%d. %s", c.Number, c.CancellationReason)); err != nil {
			return err
		}
	}
	for _, p := range c.Payments {
		for i, r := range p.Refunds {
			var text string
			switch {
			case r.Status == booking.Confirmed:
				text = "Возвращено " + r.Amount.StringFixed(2) + " ₽"
			case i == 1 && r.Status == booking.Declined:
				text = "Отказ в возврате. " + r.Reason
			default:
				continue
			}
			if err := notify(tx, r.RequestID.String(), c.ClientID, c.TourID, fmt.Sprintf("Договор №%d. %s", c.Number, text)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ------------------------------------------------------------------------------
// scheduleStaff снимает прежние напоминания при изменении плана или закрытии продаж.
func scheduleStaff(tx *gorm.DB, s tour.State) error {
	if err := tx.Exec("DELETE FROM notifications WHERE tour_id=? AND event_key LIKE 'reminder-%'", s.ID).Error; err != nil {
		return err
	}
	if s.Status != tour.Planned {
		return nil
	}
	if err := tx.Exec(`INSERT INTO notifications(event_key,user_id,tour_id,message,available_at)
 SELECT 'reminder-guide-'||t.id,t.guide_id,t.id,concat('Сбор группы — ',r.name,' ',t.starts_at,'. Список участников в карточке выезда.'),t.starts_at-interval '1 hour'
 FROM tours t JOIN routes r ON r.id=t.route_id WHERE t.id=?
 UNION ALL
 SELECT 'reminder-driver-'||t.id,t.driver_id,t.id,concat('Подача ',b.plate,' — ',t.pickup_place,' ',t.pickup_at),t.pickup_at-interval '1 hour'
 FROM tours t JOIN buses b ON b.id=t.bus_id WHERE t.id=? AND t.pickup_at IS NOT NULL`, s.ID, s.ID).Error; err != nil {
		return err
	}
	return scheduleTickets(tx, s.ID, 0)
}

// ------------------------------------------------------------------------------
// scheduleTickets планирует сбор при выдаче билета и переносит его при изменении выезда.
func scheduleTickets(tx *gorm.DB, id uuid.UUID, number int64) error {
	return tx.Exec(`INSERT INTO notifications(event_key,user_id,tour_id,message,available_at)
 SELECT 'reminder-ticket-'||c.number,c.client_id,t.id,concat('Сбор — ',p.name,' ',t.starts_at),t.starts_at-interval '1 hour'
 FROM contracts c JOIN tours t ON t.id=c.tour_id JOIN points p ON p.id=t.meeting_point_id
 WHERE t.id=? AND t.status=? AND c.document#>>'{ticket,status}'=? AND (?::bigint=0 OR c.number=?)
 ON CONFLICT(event_key) DO NOTHING`, id, tour.Planned, booking.Active, number, number).Error
}

// ------------------------------------------------------------------------------
// Notices выдаёт сообщения, срок доставки которых наступил по серверным часам.
func (r *BookingRepository) Notices(ctx context.Context, user uuid.UUID, offset, limit int) ([]booking.Notice, error) {
	items := []booking.Notice{}
	err := r.db.WithContext(ctx).Table("notifications").Select("tour_id,message,available_at").
		Where("user_id=? AND available_at<=now()", user).Order("available_at DESC,event_key").Offset(offset).Limit(limit).Find(&items).Error
	return items, err
}
