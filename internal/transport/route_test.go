package transport

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"bambam/internal/domain/catalog"
	"bambam/internal/repository"
	"bambam/internal/service"
	"bambam/internal/testutil"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestRouteAccess проверяет права доступа ко всем операциям и ошибки ввода до обращения к БД.
func TestRouteAccess(t *testing.T) {
	r := New(Services{Auth: pointAuth{}, Routes: service.NewRouteService(nil)})
	id := uuid.New().String()
	for _, endpoint := range []struct{ method, path string }{
		{"GET", "/routes"}, {"POST", "/routes"}, {"GET", "/routes/" + id}, {"PUT", "/routes/" + id}, {"PATCH", "/routes/" + id}, {"DELETE", "/routes/" + id},
	} {
		for _, role := range []string{"CLIENT", "GUIDE", "DRIVER"} {
			catalogRequest(t, r, role, endpoint.method, endpoint.path, "", 403)
		}
		catalogRequest(t, r, "", endpoint.method, endpoint.path, "", 401)
	}
	catalogRequest(t, r, "ADMIN", "GET", "/routes/x", "", 400)
	catalogRequest(t, r, "ADMIN", "GET", "/routes?limit=0", "", 400)
	for _, body := range []string{
		`{"name":"A","format":"WALKING","points":[]}`,
		`{"name":"A","format":"BUS","points":[{"position":1}]}`,
		`{"name":"A","format":"BUS","points":[{"position":0,"pointId":"` + id + `"}]}`,
		`{"name":"A","format":"TRAIN","points":[{"position":1,"pointId":"` + id + `"}]}`,
		`{"name":"A","format":"BUS","cover":"https://example.org/a","points":[{"position":1,"pointId":"` + id + `"}]}`,
	} {
		catalogRequest(t, r, "ADMIN", "POST", "/routes", body, 422)
	}
	duplicate := catalogRequest(t, r, "ADMIN", "POST", "/routes", `{"name":"A","format":"BUS","points":[{"position":17,"pointId":"`+id+`"},{"position":17,"pointId":"`+uuid.New().String()+`"}]}`, 422)
	if !strings.Contains(duplicate, "17") {
		t.Fatal("missing duplicate position")
	}
}

// ------------------------------------------------------------------------------
// TestRouteCRUD проверяет порядок остановок, целостность изменений, историю и удаление.
func TestRouteCRUD(t *testing.T) {
	db := testutil.Postgres(t)
	r := New(Services{Auth: pointAuth{}, Points: service.NewPointService(repository.NewPointRepository(db)), Routes: service.NewRouteService(repository.NewRouteRepository(db))})
	call := func(method, path, body string, want int) string {
		t.Helper()
		return catalogRequest(t, r, "ADMIN", method, path, body, want)
	}
	createPoint := func(name string) uuid.UUID {
		var p catalog.Point
		body := call("POST", "/points", fmt.Sprintf(`{"name":%q,"latitude":0,"longitude":0}`, name), 201)
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	a, b := createPoint("Музей"), createPoint("Парк")
	stops := func(first, second uuid.UUID) string {
		return fmt.Sprintf(`[{"pointId":"%s","position":2},{"pointId":"%s","position":1}]`, second, first)
	}
	prefix := `{"name":"Центр","format":"WALKING","description":"Описание","photos":["https://example.org/a"],"cover":"https://example.org/a","points":`
	call("POST", "/routes", prefix+stops(a, uuid.New())+"}", 422)
	if call("GET", "/routes", "", 200) != "[]" {
		t.Fatal("partial creation")
	}
	created := call("POST", "/routes", prefix+stops(a, b)+"}", 201)
	if strings.Contains(created, `"program":`) {
		t.Fatal("unexpected program field")
	}
	var route catalog.Route
	if err := json.Unmarshal([]byte(created), &route); err != nil || len(route.Points) != 2 || route.Points[0].PointID != a || route.Points[1].PointID != b {
		t.Fatal(created)
	}
	path := "/routes/" + route.ID.String()
	if call("GET", path, "", 200) != created || call("GET", "/routes?page=1&limit=1", "", 200) != "["+created+"]" {
		t.Fatal("read mismatch")
	}
	if !strings.Contains(call("DELETE", "/points/"+a.String(), "", 409), route.ID.String()) {
		t.Fatal("missing route dependency")
	}
	call("PATCH", path, `{"name":"Ошибка","points":`+stops(a, uuid.New())+"}", 422)
	call("PATCH", path, `{"points":[]}`, 422)
	call("PATCH", path, `{"program":"test"}`, 400)
	if call("GET", path, "", 200) != created {
		t.Fatal("update not rolled back")
	}
	updated := call("PATCH", path, `{"format":"BUS","cover":null,"points":`+stops(b, a)+"}", 200)
	if updated != call("GET", path, "", 200) || !strings.Contains(updated, `"description":"Описание"`) || !strings.Contains(updated, `"cover":null`) || strings.Index(updated, b.String()) > strings.Index(updated, a.String()) {
		t.Fatal(updated)
	}
	replaced := call("PUT", path, `{"name":"Сад","format":"BUS","points":[{"position":1,"pointId":"`+b.String()+`"}]}`, 200)
	if replaced != call("GET", path, "", 200) || !strings.Contains(replaced, `"description":""`) {
		t.Fatal(replaced)
	}
	call("DELETE", "/points/"+a.String(), "", 204)
	call("DELETE", path, "", 204)
	call("GET", path, "", 404)
	call("DELETE", path, "", 404)
	call("PATCH", path, `{"name":"A"}`, 404)
	if call("GET", "/routes", "", 200) != "[]" {
		t.Fatal("archived route still visible")
	}
	call("DELETE", "/points/"+b.String(), "", 204)
	var history []string
	if err := db.Raw("SELECT previous->'points'->0->>'pointId' FROM route_history WHERE route_id=? ORDER BY changed_at", route.ID).Scan(&history).Error; err != nil || strings.Join(history, ",") != a.String()+","+b.String()+","+b.String() {
		t.Fatal(history, err)
	}
}
