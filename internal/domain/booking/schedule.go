package booking

import (
	"time"

	"bambam/internal/domain/catalog"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// Stop описывает посещение точки в порядке следования по маршруту.
type Stop struct {
	PointID     uuid.UUID `json:"pointId"`
	Position    int       `json:"position"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
}

// ------------------------------------------------------------------------------
// Departure описывает экскурсию без внутренних назначений.
type Departure struct {
	Status       tour.Status         `json:"status"`
	Cover        *string             `json:"cover"`
	Stops        []Stop              `json:"stops"`
	ID           uuid.UUID           `json:"id"`
	RouteID      uuid.UUID           `json:"routeId"`
	Route        string              `json:"route"`
	Description  string              `json:"description"`
	Photos       []string            `json:"photos"`
	Format       catalog.RouteFormat `json:"format"`
	StartsAt     time.Time           `json:"startsAt"`
	EndsAt       time.Time           `json:"endsAt"`
	Minutes      int                 `json:"minutes"`
	Price        decimal.Decimal     `json:"price"`
	SeatLimit    int                 `json:"seatLimit"`
	FreeSeats    int                 `json:"freeSeats"`
	Guide        string              `json:"guide"`
	MeetingPoint string              `json:"meetingPoint"`
}

// ------------------------------------------------------------------------------
// Search ограничивает выдачу по началу, формату, цене, длительности и местам.
type Search struct {
	Availability string              `form:"availability"`
	From         *time.Time          `form:"from"`
	To           *time.Time          `form:"to"`
	Format       catalog.RouteFormat `form:"format"`
	MaxPrice     string              `form:"maxPrice"`
	MaxMinutes   int                 `form:"maxMinutes"`
	Seats        int                 `form:"seats"`
}

// ------------------------------------------------------------------------------
// Validate проверяет диапазоны и точность цены до формирования запроса.
func (f Search) Validate() error {
	switch f.Availability {
	case "", "available", "all":
	case "full":
		if f.Seats > 0 {
			return ErrInput
		}
	default:
		return ErrInput
	}
	if f.From != nil && f.To != nil && !f.From.Before(*f.To) || f.Seats < 0 || f.MaxMinutes < 0 {
		return ErrInput
	}
	if f.Format != "" && f.Format != catalog.RouteWalking && f.Format != catalog.RouteBus {
		return ErrInput
	}
	if f.MaxPrice != "" {
		price, err := decimal.NewFromString(f.MaxPrice)
		if err != nil || !validAmount(price) {
			return ErrInput
		}
	}
	return nil
}

// ------------------------------------------------------------------------------
// Catalog содержит общий размер выборки и страницу результатов.
type Catalog struct {
	Total int64       `json:"total"`
	Items []Departure `json:"items"`
}

// ------------------------------------------------------------------------------
// Assignment отражает собственное задание сотрудника и начисление по ФТ-52.
type Assignment struct {
	AssignmentInfo
	Photos []string `json:"photos"`
	Stops  []Stop   `json:"stops"`
}

// ------------------------------------------------------------------------------
// AssignmentInfo содержит данные задания и условия начисления.
type AssignmentInfo struct {
	RouteID        uuid.UUID           `json:"routeId"`
	Format         catalog.RouteFormat `json:"format"`
	Driver         *string             `json:"driver"`
	Price          decimal.Decimal     `json:"price"`
	SeatLimit      int                 `json:"seatLimit"`
	FreeSeats      int                 `json:"freeSeats"`
	Description    string              `json:"description"`
	MeetingPoint   string              `json:"meetingPoint"`
	Cover          *string             `json:"cover"`
	Published      bool                `json:"published"`
	GuideApproval  string              `json:"guideApproval"`
	DriverApproval string              `json:"driverApproval,omitempty"`
	TourID         uuid.UUID           `json:"tourId"`
	Route          string              `json:"route"`
	Guide          string              `json:"guide"`
	Plate          *string             `json:"plate,omitempty"`
	PickupPlace    *string             `json:"pickupPlace,omitempty"`
	PickupAt       *time.Time          `json:"pickupAt,omitempty"`
	StartsAt       time.Time           `json:"startsAt"`
	EndsAt         time.Time           `json:"endsAt"`
	ActualStart    *time.Time          `json:"actualStart,omitempty"`
	ActualEnd      *time.Time          `json:"actualEnd,omitempty"`
	Status         tour.Status         `json:"status"`
	HourlyRate     decimal.Decimal     `json:"hourlyRate"`
	Minutes        int64               `json:"minutes"`
	Earnings       decimal.Decimal     `json:"earnings"`
}

// ------------------------------------------------------------------------------
// Calculate учитывает плановое время при выполнении и фактическое при прерывании.
func (a *Assignment) Calculate() {
	var d time.Duration
	switch a.Status {
	case tour.Completed:
		d = a.EndsAt.Sub(a.StartsAt)
	case tour.Interrupted:
		if a.ActualEnd != nil && a.ActualStart != nil {
			d = a.ActualEnd.Sub(*a.ActualStart)
		}
	}
	a.Minutes = int64(d / time.Minute)
	a.Earnings = a.HourlyRate.Mul(decimal.NewFromInt(a.Minutes)).DivRound(decimal.NewFromInt(60), 2)
}

// ------------------------------------------------------------------------------
// Notice описывает доступное в личном кабинете сообщение.
type Notice struct {
	Route       string     `json:"route"`
	StartsAt    time.Time  `json:"startsAt"`
	EventKey    string     `json:"eventKey"`
	ReadAt      *time.Time `json:"readAt,omitempty"`
	DeliveredAt *time.Time `json:"deliveredAt,omitempty"`
	TourID      uuid.UUID  `json:"tourId"`
	Message     string     `json:"message"`
	AvailableAt time.Time  `json:"availableAt"`
}

// ------------------------------------------------------------------------------
// Delivery содержит адресата и стабильный идентификатор внешней доставки.
type Delivery struct {
	Notice
	UserID uuid.UUID `json:"userId"`
}
