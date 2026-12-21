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
	"gorm.io/gorm"
)

// ------------------------------------------------------------------------------
// departureRow хранит галерею PostgreSQL до преобразования в список адресов.
type departureRow struct {
	Status               tour.Status
	Cover                *string
	Stops                []booking.Stop `gorm:"type:jsonb;serializer:json"`
	ID                   uuid.UUID
	RouteID              uuid.UUID
	Route, Description   string
	Photos               []string `gorm:"type:jsonb;serializer:json"`
	Format               catalog.RouteFormat
	StartsAt, EndsAt     time.Time
	Minutes              int
	Price                decimal.Decimal
	SeatLimit, FreeSeats int
	Guide, MeetingPoint  string
}

// ------------------------------------------------------------------------------
// Catalog считает свободные места по тем же условиям, что и при оформлении.
func (r *BookingRepository) Catalog(ctx context.Context, f booking.Search, offset, limit int) (booking.Catalog, error) {
	out := booking.Catalog{Items: []booking.Departure{}}
	q := departures(r.db.WithContext(ctx)).
		Where(publicDeparture, tour.Planned)
	switch f.Availability {
	case "full":
		q = q.Where("t.seat_limit=coalesce(o.taken,0)")
	case "all":
		if f.Seats > 0 {
			q = q.Where("t.seat_limit-coalesce(o.taken,0)>=?", f.Seats)
		}
	default:
		q = q.Where("t.seat_limit-coalesce(o.taken,0)>=?", max(1, f.Seats))
	}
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
	err := q.Select(departureColumns).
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
func (r *BookingRepository) Assignments(ctx context.Context, u identity.User, id *uuid.UUID, from, to *time.Time, offset, limit int) ([]booking.Assignment, error) {
	q := r.db.WithContext(ctx).Table("tours t").Joins("JOIN routes r ON r.id=t.route_id").Joins("JOIN points p ON p.id=t.meeting_point_id").Joins("JOIN users g ON g.id=t.guide_id").
		Joins(seatTotals).Joins("LEFT JOIN users d ON d.id=t.driver_id").Joins("LEFT JOIN buses b ON b.id=t.bus_id").Where("t.deleted_at IS NULL AND t.status<>?", tour.Cancelled)
	if u.Role == identity.RoleGuide {
		q = q.Joins("JOIN guides staff ON staff.user_id=t.guide_id")
	} else {
		q = q.Joins("JOIN drivers staff ON staff.user_id=t.driver_id")
	}
	q = q.Where("staff.user_id=?", u.ID)
	if id != nil {
		q = q.Where("t.id=?", *id)
	}
	if from != nil {
		q = q.Where("t.starts_at>=?", *from)
	}
	if to != nil {
		q = q.Where("t.starts_at<?", *to)
	}
	var rows []struct {
		booking.AssignmentInfo
		Photos []string       `gorm:"type:jsonb;serializer:json"`
		Stops  []booking.Stop `gorm:"type:jsonb;serializer:json"`
	}
	err := q.Select(`t.id AS tour_id,t.route_id,r.format,t.price,t.seat_limit,t.seat_limit-coalesce(o.taken,0) AS free_seats,
 nullif(concat_ws(' ',d.last_name,d.first_name,d.middle_name),'') AS driver,t.published,t.guide_approval,t.driver_approval,r.name AS route,concat_ws(' ',g.last_name,g.first_name,g.middle_name) AS guide,
 b.plate,t.pickup_place,t.pickup_at,t.starts_at,t.ends_at,t.actual_start,t.actual_end,t.status,staff.hourly_rate,r.description,r.cover,r.photos,p.name AS meeting_point,` + stopColumns).
		Order("t.starts_at,t.id").Offset(offset).Limit(limit).Scan(&rows).Error
	items := make([]booking.Assignment, len(rows))
	for i, row := range rows {
		items[i] = booking.Assignment{AssignmentInfo: row.AssignmentInfo, Photos: row.Photos, Stops: row.Stops}
		items[i].Calculate()
	}
	return items, err
}

// ------------------------------------------------------------------------------
// stopColumns сохраняет порядок и повторные посещения одной точки.
const stopColumns = `COALESCE((SELECT jsonb_agg(jsonb_build_object(
 'pointId',pt.id,'position',rp.position,'name',pt.name,'description',pt.description,
 'latitude',pt.latitude,'longitude',pt.longitude) ORDER BY rp.position)
 FROM route_points rp JOIN points pt ON pt.id=rp.point_id WHERE rp.route_id=r.id),'[]'::jsonb) AS stops`

// ------------------------------------------------------------------------------
// departureColumns ограничивает выдачу полями клиентской карточки.
const departureColumns = `t.id,t.route_id,r.name AS route,r.format,r.description,r.photos,t.price,t.seat_limit,t.starts_at,t.ends_at,
 floor(extract(epoch from t.ends_at-t.starts_at)/60) AS minutes,t.seat_limit-coalesce(o.taken,0) AS free_seats,
 concat_ws(' ',u.last_name,u.first_name,u.middle_name) AS guide,p.name AS meeting_point,t.status,r.cover,` + stopColumns

// ------------------------------------------------------------------------------
// departures объединяет данные экскурсии для каталога и личного кабинета.
func departures(db *gorm.DB) *gorm.DB {
	return db.Table("tours t").Joins("JOIN routes r ON r.id=t.route_id").
		Joins("JOIN points p ON p.id=t.meeting_point_id").Joins("JOIN users u ON u.id=t.guide_id").
		Joins(seatTotals)
}

// ------------------------------------------------------------------------------
// Departures выбирает экскурсии клиента независимо от публикации и остатка мест.
func (r *BookingRepository) Departures(ctx context.Context, client uuid.UUID, offset, limit int) ([]booking.Departure, error) {
	var rows []departureRow
	err := departures(r.db.WithContext(ctx)).Select(departureColumns).
		Where(personalDeparture, client, client, client).
		Order("t.starts_at DESC,t.id").Limit(limit).Offset(offset).Scan(&rows).Error
	out := make([]booking.Departure, len(rows))
	for i, row := range rows {
		out[i] = booking.Departure(row)
	}
	return out, err
}

// ------------------------------------------------------------------------------
// Условия доступа совпадают для списков и одиночных карточек.
const (
	seatTotals        = "LEFT JOIN (SELECT tour_id,count(*) AS taken FROM occupied_seats GROUP BY tour_id) o ON o.tour_id=t.id"
	publicDeparture   = "t.published AND t.deleted_at IS NULL AND r.deleted_at IS NULL AND t.status=? AND t.starts_at>now()"
	personalDeparture = `EXISTS(SELECT 1 FROM contracts c WHERE c.tour_id=t.id AND c.client_id=?)
 OR EXISTS(SELECT 1 FROM attendance a WHERE a.tour_id=t.id AND a.client_id=? AND a.result='Присутствовал')
 OR EXISTS(SELECT 1 FROM reviews v WHERE v.tour_id=t.id AND v.client_id=?)`
)

// ------------------------------------------------------------------------------
// Departure открывает клиенту экскурсию из каталога или личной истории.
func (r *BookingRepository) Departure(ctx context.Context, client, id uuid.UUID) (booking.Departure, error) {
	var row departureRow
	res := departures(r.db.WithContext(ctx)).Select(departureColumns).Where("t.id=?", id).
		Where("("+publicDeparture+") OR ("+personalDeparture+")", tour.Planned, client, client, client).Scan(&row)
	if res.Error == nil && res.RowsAffected == 0 {
		return booking.Departure{}, tour.ErrTourNotFound
	}
	return booking.Departure(row), res.Error
}
