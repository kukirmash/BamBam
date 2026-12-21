package repository

import (
	"context"
	"fmt"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
		} else if err := tx.Exec("DELETE FROM notifications WHERE event_key=? AND delivered_at IS NULL", fmt.Sprintf("reminder-ticket-%d", c.Number)).Error; err != nil {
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
	if err := tx.Exec("DELETE FROM notifications WHERE delivered_at IS NULL AND tour_id=? AND event_key LIKE 'reminder-%'", s.ID).Error; err != nil {
		return err
	}
	if !s.Published || s.Status != tour.Planned {
		return nil
	}
	if err := tx.Exec(`INSERT INTO notifications(event_key,user_id,tour_id,message,available_at)
 SELECT 'reminder-guide-'||t.id||'-'||t.guide_id||'-'||extract(epoch from t.starts_at),t.guide_id,t.id,concat('Сбор группы — ',r.name,' ',t.starts_at,'. Список участников в карточке экскурсии.'),t.starts_at-interval '1 hour'
 FROM tours t JOIN routes r ON r.id=t.route_id WHERE t.id=?
 UNION ALL
 SELECT 'reminder-driver-'||t.id||'-'||t.driver_id||'-'||extract(epoch from t.pickup_at),t.driver_id,t.id,concat('Подача ',b.plate,' — ',t.pickup_place,' ',t.pickup_at),t.pickup_at-interval '1 hour'
 FROM tours t JOIN buses b ON b.id=t.bus_id WHERE t.id=? AND t.pickup_at IS NOT NULL ON CONFLICT DO NOTHING`, s.ID, s.ID).Error; err != nil {
		return err
	}
	return scheduleTickets(tx, s.ID, 0)
}

// ------------------------------------------------------------------------------
// scheduleTickets планирует сбор при выдаче билета и переносит его при изменении экскурсии.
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
	err := r.inbox(ctx, user).Joins("JOIN tours t ON t.id=notifications.tour_id").Joins("JOIN routes r ON r.id=t.route_id").
		Select("event_key,tour_id,message,available_at,delivered_at,read_at,r.name AS route,t.starts_at").Order("available_at DESC,event_key").Offset(offset).Limit(limit).Find(&items).Error
	return items, err
}

// ------------------------------------------------------------------------------
// notifyAdmins адресует событие всем администраторам бюро.
func notifyAdmins(tx *gorm.DB, trip uuid.UUID, message string) error {
	return tx.Exec("INSERT INTO notifications(event_key,user_id,tour_id,message) SELECT gen_random_uuid()::text,user_id,?,? FROM admins", trip, message).Error
}

// ------------------------------------------------------------------------------
// MarkRead не раскрывает чужие и ещё не доставленные сообщения.
func (r *BookingRepository) MarkRead(ctx context.Context, user uuid.UUID, key string) error {
	res := r.inbox(ctx, user).Where("event_key=?", key).Update("read_at", gorm.Expr("coalesce(read_at,now())"))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return booking.ErrMissing
	}
	return nil
}

// ------------------------------------------------------------------------------
// Dispatch обновляет содержание напоминаний на момент доставки и фиксирует истечение резервов.
func (r *BookingRepository) Dispatch(ctx context.Context, contact string) error {
	return audited(identity.WithActor(ctx, "system:expiry"), r.db, func(tx *gorm.DB) error {
		if err := tx.Exec(`WITH expired AS (SELECT number FROM contracts
 WHERE expires_at<=now() AND document->>'status' IN ('Зарезервирован','Ожидает оплаты')
 AND coalesce(document#>>'{payments,-1,status}','') NOT IN ('Ожидает подтверждения','На сверке')
 ORDER BY number LIMIT 500 FOR UPDATE SKIP LOCKED)
 UPDATE contracts SET document=jsonb_set(document,'{status}','"Срок истёк"') FROM expired WHERE contracts.number=expired.number`).Error; err != nil {
			return err
		}
		return tx.Exec(`WITH due AS (SELECT event_key FROM notifications WHERE delivered_at IS NULL AND available_at<=now()
 ORDER BY available_at LIMIT 500 FOR UPDATE SKIP LOCKED)
 UPDATE notifications n SET delivered_at=now(),message=CASE
 WHEN n.event_key LIKE 'reminder-guide-%' THEN concat('Маршрут ',r.name,' · ',to_char(t.starts_at AT TIME ZONE 'Europe/Moscow','DD.MM.YYYY HH24:MI'),' МСК. Группа: ',
 (SELECT coalesce(string_agg(concat(c.document#>>'{ticket,number}',' ',c.document#>>'{ticket,name}'),', ' ORDER BY c.number),'нет билетов')
 FROM contracts c WHERE c.tour_id=t.id AND c.document#>>'{ticket,status}'='Действует'))
 WHEN n.event_key LIKE 'reminder-driver-%' THEN concat('Подача ',b.plate,' — ',t.pickup_place,' ',to_char(t.pickup_at AT TIME ZONE 'Europe/Moscow','DD.MM.YYYY HH24:MI'),' МСК')
 WHEN n.event_key LIKE 'reminder-ticket-%' THEN concat('Сбор — ',p.name,' ',to_char(t.starts_at AT TIME ZONE 'Europe/Moscow','DD.MM.YYYY HH24:MI'),' МСК. ',?::text)
 ELSE n.message END
 FROM due,tours t JOIN routes r ON r.id=t.route_id JOIN points p ON p.id=t.meeting_point_id LEFT JOIN buses b ON b.id=t.bus_id
 WHERE n.event_key=due.event_key AND n.tour_id=t.id`, contact).Error
	})
}

// ------------------------------------------------------------------------------
// Claim резервирует одно внешнее извещение на минуту, не удерживая транзакцию при отправке.
func (r *BookingRepository) Claim(ctx context.Context) (booking.Delivery, bool, error) {
	var item booking.Delivery
	res := r.db.WithContext(ctx).Raw(`UPDATE notifications SET retry_at=now()+interval '1 minute'
 WHERE event_key=(SELECT event_key FROM notifications WHERE delivered_at IS NOT NULL AND webhook_at IS NULL
 AND (retry_at IS NULL OR retry_at<=now()) ORDER BY delivered_at LIMIT 1 FOR UPDATE SKIP LOCKED)
 RETURNING event_key,user_id,tour_id,message,available_at,delivered_at`).Scan(&item)
	return item, res.RowsAffected > 0, res.Error
}

// ------------------------------------------------------------------------------
// Delivered отмечает подтверждение внешнего канала.
func (r *BookingRepository) Delivered(ctx context.Context, key string) error {
	return r.db.WithContext(ctx).Exec("UPDATE notifications SET webhook_at=now() WHERE event_key=?", key).Error
}

// ------------------------------------------------------------------------------
// inbox объединяет правила видимости списка, счётчика и отметок прочтения.
func (r *BookingRepository) inbox(ctx context.Context, user uuid.UUID) *gorm.DB {
	return r.db.WithContext(ctx).Table("notifications").
		Where("user_id=? AND (delivered_at IS NOT NULL OR (event_key NOT LIKE 'reminder-%' AND available_at<=now()))", user)
}

// ------------------------------------------------------------------------------
// UnreadCount считает непрочитанные сообщения на всех страницах.
func (r *BookingRepository) UnreadCount(ctx context.Context, user uuid.UUID) (int64, error) {
	var count int64
	err := r.inbox(ctx, user).Where("read_at IS NULL").Count(&count).Error
	return count, err
}

// ------------------------------------------------------------------------------
// MarkAllRead не затрагивает будущие напоминания и ранее прочитанные сообщения.
func (r *BookingRepository) MarkAllRead(ctx context.Context, user uuid.UUID) error {
	return r.inbox(ctx, user).Where("read_at IS NULL").Update("read_at", gorm.Expr("now()")).Error
}

// ------------------------------------------------------------------------------
// Remind создаёт по одному сообщению на получателя и время экскурсии.
// Уникальный ключ защищает от повторов даже при одновременных запросах.
func (r *BookingRepository) Remind(ctx context.Context, id uuid.UUID) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		item, err := findTour(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		state := item.Snapshot()
		if !state.Published || state.Status != tour.Planned || !state.StartsAt.After(time.Now()) {
			return booking.Conflict("Напоминания доступны только для будущей опубликованной экскурсии")
		}
		res := tx.Exec(`WITH trip AS (
 SELECT t.*,r.name AS route,p.name AS meeting FROM tours t JOIN routes r ON r.id=t.route_id
 JOIN points p ON p.id=t.meeting_point_id WHERE t.id=?
 ), recipients AS (
 SELECT guide_id AS uid,meeting AS place,starts_at AS at_time,'Сбор группы' AS label FROM trip
 UNION ALL SELECT driver_id,pickup_place,pickup_at,'Подача автобуса' FROM trip WHERE driver_id IS NOT NULL AND pickup_at>now()
 UNION ALL SELECT c.client_id,t.meeting,t.starts_at,'Сбор' FROM trip t JOIN contracts c ON c.tour_id=t.id
 WHERE c.document#>>'{ticket,status}'=?
 )
 INSERT INTO notifications(event_key,user_id,tour_id,message,delivered_at)
 SELECT concat('manual-',t.id,'-',u.uid,'-',extract(epoch from t.starts_at)),u.uid,t.id,
 concat(t.route,'. ',u.label,' — ',u.place,', ',to_char(u.at_time AT TIME ZONE 'Europe/Moscow','DD.MM.YYYY HH24:MI'),' МСК'),now()
 FROM trip t CROSS JOIN recipients u ON CONFLICT(event_key) DO NOTHING`, id, booking.Active)
		count = res.RowsAffected
		return res.Error
	})
	return count, err
}
