package tour

import (
	"errors"
	"testing"
	"time"

	"bambam/internal/domain/catalog"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// walkingPlan создаёт допустимое расписание с одним гидом.
func walkingPlan() Plan {
	start := time.Date(2030, 1, 1, 10, 0, 0, 0, time.UTC)
	return Plan{RouteID: uuid.New(), MeetingPointID: uuid.New(), GuideID: uuid.New(), StartsAt: start, EndsAt: start.Add(time.Hour), Price: decimal.New(9999, -2), SeatLimit: 15}
}

// ------------------------------------------------------------------------------
// TestSchedule проверяет границы интервала, стоимость, лимит и комплектность.
func TestSchedule(t *testing.T) {
	for _, change := range []func(*Plan){
		func(p *Plan) { p.EndsAt = p.StartsAt },
		func(p *Plan) { p.Price = decimal.New(1, -3) },
		func(p *Plan) { p.Price = decimal.New(1, 10) },
		func(p *Plan) { p.SeatLimit = 0 },
		func(p *Plan) { p.GuideID = uuid.Nil },
		func(p *Plan) { p.BusID = new(uuid.New()) },
	} {
		p := walkingPlan()
		change(&p)
		if _, err := Schedule(uuid.New(), p, catalog.RouteWalking); err == nil {
			t.Errorf("accepted invalid plan %+v", p)
		}
	}
	p := walkingPlan()
	p.PickupAt = new(p.StartsAt)
	p.PickupPlace = new("Парк")
	p.BusID = new(uuid.New())
	if _, err := Schedule(uuid.New(), p, catalog.RouteBus); err == nil {
		t.Fatal("missing driver")
	}
	p.DriverID = new(uuid.New())
	trip, err := Schedule(uuid.New(), p, catalog.RouteBus)
	if err != nil {
		t.Fatal(err)
	}
	*trip.Snapshot().BusID = uuid.Nil
	if *trip.Snapshot().BusID == uuid.Nil {
		t.Fatal("mutable snapshot")
	}
}

// ------------------------------------------------------------------------------
// TestTourTransitions проверяет права гида и неизменяемость итогового состояния.
func TestTourTransitions(t *testing.T) {
	p := walkingPlan()
	trip, err := Schedule(uuid.New(), p, catalog.RouteWalking)
	if err != nil {
		t.Fatal(err)
	}
	if err = trip.Start(uuid.New(), p.StartsAt); !errors.Is(err, ErrNotAssigned) {
		t.Fatal(err)
	}
	if err = trip.Approve(p.GuideID, true); err != nil {
		t.Fatal(err)
	}
	if err = trip.Start(p.GuideID, p.StartsAt); err != nil {
		t.Fatal(err)
	}
	if err = trip.Cancel("Погода"); !errors.Is(err, ErrTransition) {
		t.Fatal(err)
	}
	if err = trip.Finish(p.GuideID, Interrupted, "Ливень", "", p.StartsAt); err == nil {
		t.Fatal("zero duration")
	}
	if err = trip.Finish(p.GuideID, Interrupted, " ", "", p.EndsAt); err == nil {
		t.Fatal("missing reason")
	}
	if err = trip.Finish(p.GuideID, Interrupted, " Ливень ", "Объезд", p.EndsAt); err != nil {
		t.Fatal(err)
	}
	s := trip.Snapshot()
	if s.Status != Interrupted || s.Reason == nil || *s.Reason != "Ливень" || s.ActualEnd == nil || s.RegistrationClosedAt == nil {
		t.Fatal(s)
	}
	if err = trip.Start(p.GuideID, p.EndsAt); !errors.Is(err, ErrTransition) {
		t.Fatal(err)
	}
}
