package repository

import (
	"context"
	"database/sql"
	"slices"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/report"

	"gorm.io/gorm"
)

// ------------------------------------------------------------------------------
// ReportRepository читает разделы отчёта в согласованном снимке PostgreSQL.
type ReportRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewReportRepository подключает чтение отчётности.
func NewReportRepository(db *gorm.DB) *ReportRepository { return &ReportRepository{db} }

// ------------------------------------------------------------------------------
// Snapshot применяет отдельные временные границы для банка, экскурсий и нагрузки.
func (r *ReportRepository) Snapshot(ctx context.Context, q report.Query) (report.Snapshot, error) {
	s := report.Snapshot{Route: "Все маршруты"}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw("SELECT transaction_timestamp()").Scan(&s.At).Error; err != nil {
			return err
		}
		filter := ""
		args := []any{q.Start, q.End}
		if q.RouteID != nil {
			res := tx.Raw("SELECT name FROM routes WHERE id=?", *q.RouteID).Scan(&s.Route)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return booking.ErrMissing
			}
			filter = " AND t.route_id=?"
			args = append(args, *q.RouteID)
		}
		if slices.Contains(q.Sections, "RPT-02") || q.Code == "RPT-06" {
			const join = ` FROM bank_requests b LEFT JOIN contracts c ON c.number=b.contract_number LEFT JOIN tours t ON t.id=c.tour_id LEFT JOIN routes r ON r.id=t.route_id `
			const issues = `SELECT b.request_id,b.contract_number,CASE
 WHEN b.discrepancy<>'' THEN b.discrepancy
 WHEN b.status='На сверке' THEN 'Проверить реквизиты операции'
 WHEN c.number IS NULL THEN 'Нет договора'
 WHEN b.kind='payment' AND c.document->'ticket' IS NULL AND NOT (c.document->>'status'='Отменён' AND EXISTS (SELECT FROM bank_requests f WHERE f.original_code=b.bank_code AND f.contract_number=b.contract_number AND f.kind='refund')) THEN 'Нет обязательного билета'
 WHEN b.kind='refund' AND NOT EXISTS (SELECT FROM bank_requests p WHERE p.bank_code=b.original_code AND p.contract_number=b.contract_number AND p.kind='payment' AND p.status='Подтверждена') THEN 'Нет исходной оплаты'
 END AS reason`
			if err := tx.Raw("SELECT * FROM ("+issues+join+`WHERE coalesce(b.confirmed_at,b.requested_at)>=? AND coalesce(b.confirmed_at,b.requested_at)<? AND (b.status IN ('Подтверждена','На сверке') OR b.discrepancy<>'')`+filter+") x WHERE reason IS NOT NULL", args...).Scan(&s.Issues).Error; err != nil {
				return err
			}
			if len(s.Issues) > 0 && q.Code == "RPT-06" {
				return nil
			}
			if err := tx.Raw("SELECT b.contract_number,b.bank_code,b.kind,b.amount,b.confirmed_at,r.name AS route"+join+` WHERE b.confirmed_at>=? AND b.confirmed_at<? AND b.status='Подтверждена'`+filter+" ORDER BY b.confirmed_at,b.request_id", args...).Scan(&s.Money).Error; err != nil {
				return err
			}
		}
		if q.Code != "RPT-02" && q.Code != "RPT-04" {
			err := tx.Raw(`SELECT t.id,t.route_id,r.name AS route,t.status,coalesce(t.actual_start,t.starts_at) AS start,
 t.registration_closed_at IS NOT NULL AND t.actual_start IS NOT NULL AS closed,t.seat_limit AS seats,
 coalesce(b.tickets,0) AS tickets,coalesce(a.present,0) AS present,coalesce(v.score,0) AS score,coalesce(v.reviews,0) AS reviews,coalesce(v.comments,'') AS comments
 FROM tours t JOIN routes r ON r.id=t.route_id
 LEFT JOIN (SELECT tour_id,count(*) AS tickets FROM contracts WHERE document#>>'{ticket,status}'='Действует' GROUP BY tour_id) b ON b.tour_id=t.id
 LEFT JOIN (SELECT tour_id,count(*) AS present FROM attendance WHERE result='Присутствовал' GROUP BY tour_id) a ON a.tour_id=t.id
 LEFT JOIN (SELECT tour_id,sum(rating) AS score,count(*) AS reviews,string_agg(nullif(text,''),chr(10) ORDER BY published_at,id) AS comments FROM reviews GROUP BY tour_id) v ON v.tour_id=t.id
 WHERE coalesce(t.actual_start,t.starts_at)>=? AND coalesce(t.actual_start,t.starts_at)<? AND (t.deleted_at IS NULL OR t.actual_start IS NOT NULL)`+filter+" ORDER BY r.name,t.route_id,start,t.id", args...).Scan(&s.Trips).Error
			if err != nil {
				return err
			}
		}
		if slices.Contains(q.Sections, "RPT-04") {
			err := tx.Raw(`SELECT t.id AS tour_id,r.name AS route,x.resource_id,x.kind,coalesce(b.plate,concat_ws(' ',u.last_name,u.first_name,u.middle_name)) AS name,
 extract(epoch from least(t.ends_at,?)-greatest(t.starts_at,?)) AS seconds
 FROM tours t JOIN routes r ON r.id=t.route_id
 CROSS JOIN LATERAL (VALUES(t.guide_id,'Гид'),(t.driver_id,'Водитель'),(t.bus_id,'Автобус')) AS x(resource_id,kind)
 LEFT JOIN users u ON u.id=x.resource_id LEFT JOIN buses b ON b.id=x.resource_id
 WHERE t.ends_at>? AND t.starts_at<? AND x.resource_id IS NOT NULL AND t.status<>'Отменена' AND (t.deleted_at IS NULL OR t.actual_start IS NOT NULL)`+filter+" ORDER BY x.kind,x.resource_id,t.starts_at,t.id", append([]any{q.End, q.Start}, args...)...).Scan(&s.Loads).Error
			if err != nil {
				return err
			}
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	return s, err
}
