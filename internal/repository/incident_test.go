package repository_test

import (
	"errors"
	"testing"
	"time"

	"bambam/internal/domain/catalog"
	"bambam/internal/domain/fleet"
	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"
	"bambam/internal/repository"
	"bambam/internal/service"
	"bambam/internal/testutil"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestFleetAndIncident проверяет связи экскурсии, права ролей и конкурирующие решения.
func TestFleetAndIncident(t *testing.T) {
	db := testutil.Postgres(t)
	ctx := t.Context()
	users := repository.NewAuthRepository(db)
	admin := identity.User{ID: uuid.New(), Role: identity.RoleAdmin, Phone: "1", BirthDate: time.Now()}
	guide := identity.User{ID: uuid.New(), Role: identity.RoleGuide, Phone: "2", BirthDate: time.Now()}
	driver := identity.User{ID: uuid.New(), Role: identity.RoleDriver, Phone: "3", BirthDate: time.Now()}
	if err := users.CreateAdmin(ctx, identity.Admin{User: admin}); err != nil {
		t.Fatal(err)
	}
	if err := users.CreateGuide(ctx, identity.Guide{User: guide}); err != nil {
		t.Fatal(err)
	}
	if err := users.CreateDriver(ctx, identity.Driver{User: driver}); err != nil {
		t.Fatal(err)
	}
	buses := repository.NewBusRepository(db)
	park := service.NewBusService(buses)
	if _, err := park.Register(ctx, guide, "А1", 22, true); !errors.Is(err, service.ErrForbidden) {
		t.Fatal(err)
	}
	bus, err := park.Register(ctx, admin, "а 123 вс 78", 22, true)
	if err != nil {
		t.Fatal(err)
	}
	if stored, err := buses.Get(ctx, bus.ID()); err != nil || stored != bus {
		t.Fatal(stored, err)
	}
	if _, err = park.Register(ctx, admin, "А123ВС78", 22, true); !errors.Is(err, fleet.ErrDuplicatePlate) {
		t.Fatal(err)
	}
	route, point, trip := uuid.New(), uuid.New(), uuid.New()
	if err = db.Exec("INSERT INTO routes(id,name,format) VALUES (?, 'Центр','BUS')", route).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("INSERT INTO points(id,name,latitude,longitude) VALUES (?, 'Парк',0,0)", point).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec(`INSERT INTO tours(id,route_id,meeting_point_id,guide_id,driver_id,bus_id,starts_at,ends_at,price,seat_limit,status)
 VALUES (?,?,?,?,?,?,now(),now()+interval '1 hour',100,20,'Проводится')`, trip, route, point, guide.ID, driver.ID, bus.ID()).Error; err != nil {
		t.Fatal(err)
	}
	var used *catalog.PointInUse
	if err = repository.NewPointRepository(db).Delete(ctx, point); !errors.As(err, &used) || len(used.TourIDs) != 1 || used.TourIDs[0] != trip {
		t.Fatal(err)
	}
	journal := repository.NewIncidentRepository(db)
	incidents := service.NewIncidentService(journal)
	at := time.Now().UTC().Truncate(time.Microsecond)
	if _, err = incidents.Report(ctx, driver, trip, at, "Событие", nil); !errors.Is(err, service.ErrForbidden) {
		t.Fatal(err)
	}
	other := identity.User{ID: uuid.New(), Role: identity.RoleGuide}
	if _, err = incidents.Report(ctx, other, trip, at, "Событие", nil); !errors.Is(err, tour.ErrNotAssigned) {
		t.Fatal(err)
	}
	event, err := incidents.Report(ctx, guide, trip, at, "Перекрыта улица", []string{"https://example.org/a.jpg"})
	if err != nil {
		t.Fatal(err)
	}
	id := event.Snapshot().ID
	if err = incidents.Decide(ctx, guide, id, tour.Stop); !errors.Is(err, service.ErrForbidden) {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, choice := range []tour.Decision{tour.Stop, tour.Continue} {
		go func() { results <- incidents.Decide(ctx, admin, id, choice) }()
	}
	first, second := <-results, <-results
	if second == nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, tour.ErrAlreadyDecided) {
		t.Fatal(first, second)
	}
	saved, err := journal.Get(ctx, id, nil)
	if err != nil {
		t.Fatal(err)
	}
	state := saved.Snapshot()
	if state.AdminID != admin.ID || state.GuideID != guide.ID || state.TourID != trip || !state.OccurredAt.Equal(at) || len(state.Photos) != 1 || state.Decision == "" {
		t.Fatal(state)
	}
}
