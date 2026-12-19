package transport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"bambam/internal/domain/identity"
	"bambam/internal/repository"
	"bambam/internal/service"
	"bambam/internal/testutil"
	"bambam/internal/token"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestFleetPermissions проверяет запрет доступа до чтения тела и обращения к БД.
func TestFleetPermissions(t *testing.T) {
	r := New(Services{Auth: pointAuth{}})
	for _, resource := range []string{"/buses", "/incidents"} {
		for _, op := range []struct{ method, suffix string }{{"POST", ""}, {"GET", ""}, {"GET", "/id"}, {"PATCH", "/id"}, {"PUT", "/id"}, {"DELETE", "/id"}} {
			path := resource + op.suffix
			catalogRequest(t, r, "", op.method, path, "", 401)
			for _, role := range []string{"CLIENT", "DRIVER", "GUIDE"} {
				if role == "GUIDE" && resource == "/incidents" && op.method != "DELETE" {
					continue
				}
				catalogRequest(t, r, role, op.method, path, "", 403)
			}
		}
	}
}

// ------------------------------------------------------------------------------
// TestFleetHTTP проверяет оба справочника с настоящими сессиями двух гидов и администратора.
func TestFleetHTTP(t *testing.T) {
	db := testutil.Postgres(t)
	ctx := t.Context()
	manager, err := token.NewJWTManager(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	auth, err := service.NewAuthService(repository.NewAuthRepository(db), manager, bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	r := New(Services{Auth: auth, Buses: service.NewBusService(repository.NewBusRepository(db)), Incidents: service.NewIncidentService(repository.NewIncidentRepository(db))})
	account := service.Account{FirstName: "Анна", LastName: "Иванова", Phone: "+79000000000", BirthDate: "1990-01-01", Password: "admin-test"}
	if err = auth.CreateAdmin(ctx, account); err != nil {
		t.Fatal(err)
	}
	login := func() string {
		pair, err := auth.Login(ctx, account.Phone, account.Password)
		if err != nil {
			t.Fatal(err)
		}
		return pair.AccessToken
	}
	admin := login()
	principal, err := auth.Authenticate(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	staff := func(phone string, role identity.Role) uuid.UUID {
		account.Phone = phone
		yes := true
		user, err := auth.CreateStaff(ctx, principal.User, service.StaffInput{Account: account, Role: role, Available: &yes, HourlyRate: "500"})
		if err != nil {
			t.Fatal(err)
		}
		return user.ID
	}
	driver := staff("+79000000001", identity.RoleDriver)
	gid := staff("+79000000002", identity.RoleGuide)
	guide := login()
	otherID := staff("+79000000003", identity.RoleGuide)
	other := login()
	call := func(who, method, path, body string, want int) string {
		t.Helper()
		return catalogRequest(t, r, who, method, path, body, want)
	}
	idOf := func(body string) uuid.UUID {
		var v struct{ ID uuid.UUID }
		if err := json.Unmarshal([]byte(body), &v); err != nil || v.ID == uuid.Nil {
			t.Fatal(body)
		}
		return v.ID
	}
	const busBody = `{"plate":"а 123 вс 78","capacity":24,"available":true}`
	call(guide, "GET", "/buses", "", 403)
	call(admin, "POST", "/buses", `{"plate":"А","capacity":0,"available":true}`, 422)
	bus := call(admin, "POST", "/buses", busBody, 201)
	bid := idOf(bus)
	bp := "/buses/" + bid.String()
	call(admin, "POST", "/buses", busBody, 409)
	if call(admin, "GET", bp, "", 200) != bus || call(admin, "GET", "/buses?limit=1", "", 200) != "["+bus+"]" {
		t.Fatal("bus mismatch")
	}
	if !strings.Contains(call(admin, "PATCH", bp, `{"available":false}`, 200), `"available":false`) {
		t.Fatal("availability")
	}
	call(admin, "PUT", bp, busBody, 200)
	trip, route, point := uuid.New(), uuid.New(), uuid.New()
	if err = db.Exec("INSERT INTO routes(id,name,format) VALUES (?, 'Центр','BUS')", route).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("INSERT INTO points(id,name,latitude,longitude) VALUES (?, 'Парк',0,0)", point).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec(`INSERT INTO tours(id,route_id,meeting_point_id,guide_id,driver_id,bus_id,starts_at,ends_at,price,seat_limit,status)
 VALUES (?,?,?,?,?,?,now(),now()+interval '1 hour',100,20,'Проводится')`, trip, route, point, gid, driver, bid).Error; err != nil {
		t.Fatal(err)
	}
	call(admin, "PATCH", bp, `{"capacity":19}`, 409)
	call(admin, "PATCH", bp, `{"available":false}`, 409)
	if !strings.Contains(call(admin, "DELETE", bp, "", 409), trip.String()) {
		t.Fatal("missing appointment")
	}
	const fields = `"occurredAt":"2026-12-19T13:00:00Z","description":"Дорога закрыта"`
	body := fmt.Sprintf(`{"tourId":"%s",%s}`, trip, fields)
	call(other, "POST", "/incidents", body, 403)
	call(guide, "POST", "/incidents", `{"decision":"Прекратить"}`, 403)
	fromAdmin := call(admin, "POST", "/incidents", body, 201)
	if !strings.Contains(fromAdmin, principal.User.ID.String()) || !strings.Contains(fromAdmin, gid.String()) {
		t.Fatal(fromAdmin)
	}
	ap := "/incidents/" + idOf(fromAdmin).String()
	call(guide, "GET", ap, "", 200)
	call(admin, "DELETE", ap, "", 204)
	event := call(guide, "POST", "/incidents", body, 201)
	path := "/incidents/" + idOf(event).String()
	if call(guide, "GET", "/incidents?tourId="+trip.String(), "", 200) != "["+event+"]" || call(other, "GET", "/incidents", "", 200) != "[]" {
		t.Fatal("guide scope")
	}
	call(other, "GET", path, "", 404)
	call(other, "PATCH", path, `{"description":"X"}`, 404)
	call(guide, "DELETE", path, "", 403)
	call(guide, "PATCH", path, `{"decision":"Продолжить"}`, 403)
	call(guide, "PATCH", path, `{"photos":["bad"]}`, 422)
	call(guide, "PATCH", path, `{"tourId":"`+uuid.New().String()+`","description":"X"}`, 422)
	call(guide, "PUT", path, "{"+fields+"}", 200)
	edited := call(guide, "PATCH", path, `{"photos":["https://example.org/a.jpg"],"description":"Объезд"}`, 200)
	if call(admin, "GET", path, "", 200) != edited {
		t.Fatal("edit not persisted")
	}
	call(admin, "PATCH", path, `{"decision":"Продолжить"}`, 200)
	call(admin, "PATCH", path, `{"decision":"Прекратить"}`, 409)
	call(guide, "PATCH", path, `{"description":"Дорога открыта"}`, 200)
	if !strings.Contains(call(admin, "GET", path, "", 200), "Продолжить") {
		t.Fatal("decision lost")
	}
	if err = db.Exec("UPDATE tours SET guide_id=?,status='Проведена' WHERE id=?", otherID, trip).Error; err != nil {
		t.Fatal(err)
	}
	call(guide, "GET", path, "", 404)
	call(other, "GET", path, "", 200)
	call(admin, "DELETE", path, "", 204)
	call(admin, "GET", path, "", 404)
	call(admin, "DELETE", bp, "", 204)
	call(admin, "GET", bp, "", 404)
}
