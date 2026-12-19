package repository

import (
	"context"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/catalog"
	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// departureRow хранит галерею PostgreSQL до преобразования в список адресов.
type departureRow struct {
	ID                  uuid.UUID
	RouteID             uuid.UUID
	Route, Description  string
	Photos              []string `gorm:"type:jsonb;serializer:json"`
	Format              catalog.RouteFormat
	StartsAt, EndsAt    time.Time
	Minutes             int
	Price               decimal.Decimal
	FreeSeats           int
	Guide, MeetingPoint string
}

// ------------------------------------------------------------------------------
// Catalog считает свободные места по тем же условиям, что и при оформлении.
func (r *BookingRepository) Catalog(ctx context.Context, f booking.Search, offset, limit int) (booking.Catalog, error) {
	out := booking.Catalog{Items: []booking.Departure{}}
	q := r.db.WithContext(ctx).Table("tours t").Joins("JOIN routes r ON r.id=t.route_id").
		Joins("JOIN points p ON p.id=t.meeting_point_id").Joins("JOIN users u ON u.id=t.guide_id").
		Joins("LEFT JOIN (SELECT tour_id,count(*) AS taken FROM occupied_seats GROUP BY tour_id) o ON o.tour_id=t.id").
		Where("t.deleted_at IS NULL AND r.deleted_at IS NULL AND t.status=? AND t.starts_at>now() AND t.seat_limit-coalesce(o.taken,0)>=?", tour.Planned, max(1, f.Seats))
	if f.From != nil {
		q = q.Where("t.starts_at>=?", *f.From)
	}
	if f.To != nil {
		q = q.Where("t.starts_at<?", *f.To)
	}
	if f.Format != "" {
		q = q.Where("r.format=?", f.Format)
	}
	if f.MaxPrice != "" {
		price, _ := decimal.NewFromString(f.MaxPrice)
		q = q.Where("t.price<=?", price)
	}
	if f.MaxMinutes > 0 {
		q = q.Where("extract(epoch from t.ends_at-t.starts_at)/60<=?", f.MaxMinutes)
	}
	if err := q.Count(&out.Total).Error; err != nil {
		return out, err
	}
	var rows []departureRow
	err := q.Select(`t.id,t.route_id,r.name AS route,r.format,r.description,r.photos,t.price,t.starts_at,t.ends_at,
 floor(extract(epoch from t.ends_at-t.starts_at)/60) AS minutes,t.seat_limit-coalesce(o.taken,0) AS free_seats,
 concat_ws(' ',u.last_name,u.first_name,u.middle_name) AS guide,p.name AS meeting_point`).
		Order("t.starts_at,t.id").Limit(limit).Offset(offset).Scan(&rows).Error
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		out.Items = append(out.Items, booking.Departure(row))
	}
	return out, nil
}

// ------------------------------------------------------------------------------
// Assignments отбирает рейсы только по назначению сотрудника из JWT.
func (r *BookingRepository) Assignments(ctx context.Context, u identity.User, from, to *time.Time, offset, limit int) ([]booking.Assignment, error) {
	q := r.db.WithContext(ctx).Table("tours t").Joins("JOIN routes r ON r.id=t.route_id").Joins("JOIN users g ON g.id=t.guide_id").
		Joins("LEFT JOIN buses b ON b.id=t.bus_id").Where("t.deleted_at IS NULL AND t.status<>?", tour.Cancelled)
	if u.Role == identity.RoleGuide {
		q = q.Joins("JOIN guides staff ON staff.user_id=t.guide_id")
	} else {
		q = q.Joins("JOIN drivers staff ON staff.user_id=t.driver_id")
	}
	q = q.Where("staff.user_id=?", u.ID)
	if from != nil {
		q = q.Where("t.starts_at>=?", *from)
	}
	if to != nil {
		q = q.Where("t.starts_at<?", *to)
	}
	items := []booking.Assignment{}
	err := q.Select(`t.id AS tour_id,r.name AS route,concat_ws(' ',g.last_name,g.first_name,g.middle_name) AS guide,
 b.plate,t.pickup_place,t.pickup_at,t.starts_at,t.ends_at,t.actual_start,t.actual_end,t.status,staff.hourly_rate`).
		Order("t.starts_at,t.id").Offset(offset).Limit(limit).Scan(&items).Error
	for i := range items {
		items[i].Calculate()
	}
	return items, err
}
