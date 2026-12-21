package repository

import (
	"context"
	"errors"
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
// BookingRepository использует строку экскурсии как общую блокировку для операций с местами.
type BookingRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewBookingRepository подключает договоры к PostgreSQL.
func NewBookingRepository(db *gorm.DB) *BookingRepository { return &BookingRepository{db} }

// ------------------------------------------------------------------------------
// contractRow отделяет хранение снимка и шифротекста от публичных полей договора.
type contractRow struct {
	Number                         int64
	TourID, ClientID               uuid.UUID
	ExpiresAt                      time.Time
	Document                       booking.Contract `gorm:"type:jsonb;serializer:json"`
	PassportSeries, PassportNumber []byte
}

// ------------------------------------------------------------------------------
// lockTrip задаёт единый порядок блокировок для оформления, регистрации и отмены.
func lockTrip(tx *gorm.DB, id uuid.UUID) (tour.State, error) {
	item, err := findTour(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
	return item.Snapshot(), err
}

// ------------------------------------------------------------------------------
// profile читает согласованный профиль вместе с зашифрованными реквизитами.
func profile(tx *gorm.DB, row *contractRow) (identity.User, error) {
	var client identity.Client
	err := tx.Table("users").Select("users.*,clients.passport_series,clients.passport_number").Joins("JOIN clients ON clients.user_id=users.id").Clauses(clause.Locking{Strength: "SHARE"}).Take(&client, "users.id=?", row.ClientID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return identity.User{}, booking.ErrProfile
	}
	if err != nil {
		return identity.User{}, err
	}
	if len(client.PassportNumber) == 0 || len(client.PassportSeries) == 0 {
		return identity.User{}, booking.ErrProfile
	}
	row.PassportNumber = client.PassportNumber
	row.PassportSeries = client.PassportSeries
	return client.User, nil
}

// ------------------------------------------------------------------------------
// Reserve повторяет проверку остатка мест после получения блокировки экскурсии.
func (r *BookingRepository) Reserve(ctx context.Context, client, trip uuid.UUID) (booking.Contract, error) {
	row := contractRow{ClientID: client, TourID: trip}
	err := audited(ctx, r.db, func(tx *gorm.DB) error {
		t, err := lockTrip(tx, trip)
		if err != nil {
			return err
		}
		user, err := profile(tx, &row)
		if err != nil {
			return err
		}
		var seats struct {
			Taken    int
			Existing int64
		}
		if err = tx.Raw("SELECT count(*) AS taken,coalesce(max(number) FILTER (WHERE client_id=?),0) AS existing FROM occupied_seats WHERE tour_id=?", client, trip).Scan(&seats).Error; err != nil {
			return err
		}
		if seats.Existing != 0 {
			return booking.Conflict(fmt.Sprintf("уже есть договор №%d", seats.Existing))
		}
		if err = tx.Raw("SELECT nextval('contracts_number_seq')").Scan(&row.Number).Error; err != nil {
			return err
		}
		row.Document, err = booking.Reserve(row.Number, user, t, int(t.SeatLimit)-seats.Taken, time.Now().UTC())
		if err != nil {
			return err
		}
		row.ExpiresAt = row.Document.ExpiresAt
		return tx.Table("contracts").Create(&row).Error
	})
	return row.Document, err
}

// ------------------------------------------------------------------------------
// contractByNumber восстанавливает состояние с учётом срока начала оплаты.
func contractByNumber(db *gorm.DB, n int64) (contractRow, error) {
	var row contractRow
	err := db.Table("contracts").Take(&row, "number=?", n).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, booking.ErrMissing
	}
	row.Document.Expire(time.Now().UTC())
	return row, err
}

// ------------------------------------------------------------------------------
// Get возвращает одну карточку договора и связанные документы.
func (r *BookingRepository) Get(ctx context.Context, n int64) (booking.Contract, error) {
	row, err := contractByNumber(r.db.WithContext(ctx), n)
	return row.Document, err
}

// ------------------------------------------------------------------------------
// List применяет ограничения на владельца и экскурсию перед пагинацией.
func (r *BookingRepository) List(ctx context.Context, client, trip *uuid.UUID, offset, limit int) ([]booking.Contract, error) {
	q := r.db.WithContext(ctx).Table("contracts").Select("document")
	if client != nil {
		q = q.Where("client_id=?", *client)
	}
	if trip != nil {
		q = q.Where("tour_id=?", *trip)
	}
	var rows []contractRow
	if err := q.Order("number DESC").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]booking.Contract, len(rows))
	for i, row := range rows {
		items[i] = row.Document
		items[i].Expire(time.Now().UTC())
	}
	return items, nil
}

// ------------------------------------------------------------------------------
// queueOperation синхронизирует исходящий запрос с результатом без смены ключа банка.
func queueOperation(tx *gorm.DB, n int64, kind, original string, op booking.Operation) error {
	return tx.Exec(`INSERT INTO bank_requests(request_id,contract_number,kind,original_code,amount,requested_at,status,bank_code,confirmed_at)
 VALUES(?,?,?,?,?,?,?,NULLIF(?,''),?) ON CONFLICT(request_id) DO UPDATE SET status=excluded.status,
 bank_code=excluded.bank_code,confirmed_at=excluded.confirmed_at`, op.RequestID, n, kind, original, op.Amount, op.RequestedAt, op.Status, op.BankCode, op.ConfirmedAt).Error
}

// ------------------------------------------------------------------------------
// saveContract фиксирует агрегат и очередь банка одной транзакцией.
func saveContract(tx *gorm.DB, row *contractRow) error {
	if err := persistContract(tx, row); err != nil {
		return err
	}
	if op, declined := simulatedRequest(row.Document); op != nil {
		now := time.Now().UTC()
		answer := booking.Result{RequestID: op.RequestID, Amount: op.Amount, Status: booking.Confirmed, ConfirmedAt: &now, BankCode: "demo-" + op.RequestID.String()}
		if declined {
			answer.Status = booking.Declined
			answer.Reason = "Тестовый отказ"
			answer.BankCode = ""
		}
		if err := row.Document.ApplyResult(op.RequestID, answer, false, now); err != nil {
			return err
		}
		if err := tx.Exec("SELECT set_config('app.actor','mock-bank',true)").Error; err != nil {
			return err
		}
		if err := persistContract(tx, row); err != nil {
			return err
		}
		if err := tx.Exec("SELECT set_config('app.actor',?,true)", identity.Initiator(tx.Statement.Context)).Error; err != nil {
			return err
		}
	}
	return notifyContract(tx, row.Document)
}

// ------------------------------------------------------------------------------
// simulatedRequest выбирает только операции, созданные в демонстрационном режиме.
func simulatedRequest(c booking.Contract) (*booking.Operation, bool) {
	for _, p := range c.Payments {
		if p.Simulation == "" {
			continue
		}
		if p.Status == booking.Waiting {
			return &p.Operation, p.Simulation == "declined"
		}
		for _, f := range p.Refunds {
			if f.Status == booking.Waiting {
				return &f.Operation, false
			}
		}
	}
	return nil, false
}

// ------------------------------------------------------------------------------
// persistContract сохраняет промежуточные состояния также для заглушки банка.
func persistContract(tx *gorm.DB, row *contractRow) error {
	if err := tx.Table("contracts").Where("number=?", row.Number).Select("document", "passport_series", "passport_number").Updates(row).Error; err != nil {
		return err
	}
	if row.Document.Ticket != nil && row.Document.Ticket.Status == booking.Void {
		if err := tx.Exec("DELETE FROM attendance WHERE contract_number=?", row.Number).Error; err != nil {
			return err
		}
	}
	for _, p := range row.Document.Payments {
		if err := queueOperation(tx, row.Number, "payment", "", p.Operation); err != nil {
			return err
		}
		for _, refund := range p.Refunds {
			if err := queueOperation(tx, row.Number, "refund", refund.OriginalCode, refund.Operation); err != nil {
				return err
			}
		}
	}
	return nil
}

// ------------------------------------------------------------------------------
// changeContract перечитывает версию после ожидания конкурентной команды.
func changeContract(tx *gorm.DB, n int64, refresh bool, change func(*booking.Contract, tour.State, *identity.Client) error) (booking.Contract, error) {
	var ref struct{ TourID uuid.UUID }
	err := tx.Table("contracts").Select("tour_id").Take(&ref, "number=?", n).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return booking.Contract{}, booking.ErrMissing
	}
	if err != nil {
		return booking.Contract{}, err
	}
	t, err := lockTrip(tx, ref.TourID)
	if err != nil {
		return booking.Contract{}, err
	}
	row, err := contractByNumber(tx.Clauses(clause.Locking{Strength: "UPDATE"}), n)
	if err != nil {
		return booking.Contract{}, err
	}
	client := identity.Client{PassportSeries: row.PassportSeries, PassportNumber: row.PassportNumber}
	if refresh {
		tmp := row
		client.User, err = profile(tx, &tmp)
		if err != nil {
			return booking.Contract{}, err
		}
	}
	if err = change(&row.Document, t, &client); err != nil {
		return booking.Contract{}, err
	}
	row.PassportSeries, row.PassportNumber = client.PassportSeries, client.PassportNumber
	err = saveContract(tx, &row)
	return row.Document, err
}

// ------------------------------------------------------------------------------
// Change выполняет прикладную команду и сохраняет результат при успехе.
func (r *BookingRepository) Change(ctx context.Context, n int64, refresh bool, change func(*booking.Contract, tour.State, *identity.Client) error) (booking.Contract, error) {
	var c booking.Contract
	err := audited(ctx, r.db, func(tx *gorm.DB) error {
		var err error
		c, err = changeContract(tx, n, refresh, change)
		return err
	})
	return c, err
}

// ------------------------------------------------------------------------------
// Requests отдаёт адаптеру очередь или администратору расхождения.
func (r *BookingRepository) Requests(ctx context.Context, issues bool, offset, limit int) ([]booking.Request, error) {
	rows := []booking.Request{}
	q := r.db.WithContext(ctx).Table("bank_requests")
	if issues {
		q = q.Where("discrepancy <> '' OR status=? OR (kind='refund' AND status=?)", booking.Reconcile, booking.Declined)
	} else {
		q = q.Where("status IN ?", []string{booking.Waiting, booking.Reconcile})
	}
	err := q.Order("requested_at,request_id").Offset(offset).Limit(limit).Find(&rows).Error
	return rows, err
}

// ------------------------------------------------------------------------------
// Result сериализует повторные коды операций даже для разных экскурсий.
func (r *BookingRepository) Result(ctx context.Context, id uuid.UUID, res booking.Result) error {
	var dispute error
	err := audited(ctx, r.db, func(tx *gorm.DB) error {
		var req booking.Request
		err := tx.Table("bank_requests").Take(&req, "request_id=?", id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return booking.ErrMissing
		}
		if err != nil {
			return err
		}
		_, err = changeContract(tx, req.ContractNumber, false, func(c *booking.Contract, t tour.State, _ *identity.Client) error {
			var used int64
			if res.BankCode != "" {
				if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", res.BankCode).Error; err != nil {
					return err
				}
				if err := tx.Table("bank_requests").Where("bank_code=? AND request_id<>?", res.BankCode, id).Count(&used).Error; err != nil {
					return err
				}
			}
			return c.ApplyResult(id, res, used > 0, time.Now().UTC())
		})
		var conflict booking.Conflict
		if errors.As(err, &conflict) {
			dispute = err
			return tx.Table("bank_requests").Where("request_id=?", id).Update("discrepancy", err.Error()).Error
		}
		if err == nil && res.Status == booking.Confirmed {
			return tx.Table("bank_requests").Where("request_id=? AND status=? AND discrepancy<>''", id, booking.Confirmed).Update("discrepancy", "").Error
		}
		return err
	})
	if err != nil {
		return err
	}
	return dispute
}
