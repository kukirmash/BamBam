package transport

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestTourStatusAccess проверяет запрет смены статуса без роли гида или администратора.
func TestTourStatusAccess(t *testing.T) {
	r := New(Services{Auth: pointAuth{}})
	path := "/tours/" + uuid.NewString() + "/status"
	catalogRequest(t, r, "", "PATCH", path, "", 401)
	for _, role := range []string{"CLIENT", "DRIVER"} {
		catalogRequest(t, r, role, "PATCH", path, "", 403)
	}
}

// ------------------------------------------------------------------------------
// TestTourHTTP проверяет назначения, смену статусов, фильтры и конкурентное создание.
func TestTourHTTP(t *testing.T) {
	f := newFleetFixture(t)
	call := f.request(t)
	walk, bus, point := uuid.New(), uuid.New(), uuid.New()
	if err := f.db.Exec("INSERT INTO routes(id,name,format) VALUES (?, 'Музей','WALKING'),(?, 'Центр','BUS')", walk, bus).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("INSERT INTO points(id,name,latitude,longitude) VALUES (?, 'Парк',0,0)", point).Error; err != nil {
		t.Fatal(err)
	}
	const times = `"startsAt":"2030-01-01T10:00:00Z","endsAt":"2030-01-01T12:00:00Z"`
	base := fmt.Sprintf(`"meetingPointId":"%s","price":"230.50","seatLimit":20,%s`, point, times)
	body := fmt.Sprintf(`{"routeId":"%s","guideId":"%s",%s}`, walk, f.gid, base)
	admin := f.admin
	call(admin, "POST", "/tours", strings.Replace(body, "230.50", "0", 1), 422)
	call(admin, "POST", "/tours", strings.Replace(body, point.String(), uuid.NewString(), 1), 422)
	trip := call(admin, "POST", "/tours", body, 201)
	path := "/tours/" + responseID(t, trip).String()
	if call(admin, "GET", path, "", 200) != trip || call(admin, "GET", "/tours?guideId="+f.gid.String()+"&from=2030-01-01T10:00:00Z", "", 200) != "["+trip+"]" {
		t.Fatal(trip)
	}
	call(admin, "GET", "/tours?from=abc", "", 400)
	call(admin, "POST", "/tours", body, 409)
	call(admin, "PATCH", path, `{"price":999}`, 200)
	call(admin, "PUT", path, body, 200)
	call(admin, "PATCH", path, `{"status":"Проводится"}`, 400)
	const start = `{"status":"Проводится"}`
	status := path + "/status"
	call(f.other, "PATCH", status, start, 403)
	call(f.guide, "PATCH", status, `{"status":"Проводится","price":1}`, 400)
	call(f.guide, "PATCH", status, `{"status":"Отменена","reason":"X"}`, 403)
	call(f.guide, "PATCH", status, `{"status":"Проведена"}`, 409)
	call(f.guide, "PATCH", status, start, 409)
	call(f.guide, "POST", path+"/approval", `{"accept":true}`, 204)
	call(f.guide, "PATCH", status, start, 204)
	call(admin, "DELETE", path, "", 409)
	call(admin, "PATCH", path, `{"price":55}`, 409)
	call(f.guide, "PATCH", status, `{"status":"Прервана"}`, 422)
	call(f.guide, "PATCH", status, `{"status":"Проведена"}`, 204)
	call(f.guide, "PATCH", status, start, 409)
	if !strings.Contains(call(admin, "GET", path, "", 200), `"actualEnd"`) {
		t.Fatal("missing actualEnd")
	}
	busPlan := fmt.Sprintf(`{"routeId":"%s",%s`, bus, base)
	call(admin, "POST", "/tours", busPlan+"}", 422)
	busPlan += `,"pickupAt":"2030-01-01T09:50:00Z","pickupPlace":"Парк"}`
	call(admin, "POST", "/tours", busPlan, 409)
	call(admin, "POST", "/buses", `{"plate":"А123ВС78","capacity":30,"available":true}`, 201)
	small := responseID(t, call(admin, "POST", "/buses", `{"plate":"А124ВС78","capacity":21,"available":true}`, 201))
	result := call(admin, "POST", "/tours", busPlan, 201)
	for _, id := range []uuid.UUID{small, f.driver, f.otherID} {
		if !strings.Contains(result, id.String()) {
			t.Fatal(result)
		}
	}
	bp := "/tours/" + responseID(t, result).String()
	filter := "/tours?guideId=" + f.otherID.String() + "&driverId=" + f.driver.String() + "&busId=" + small.String()
	if call(admin, "GET", filter, "", 200) != "["+result+"]" || call(admin, "GET", filter+"&routeId="+walk.String(), "", 200) != "[]" {
		t.Fatal("filters")
	}
	call(admin, "PATCH", bp, `{"seatLimit":22}`, 409)
	if call(admin, "GET", bp, "", 200) != result {
		t.Fatal("lost original plan")
	}
	call(admin, "PATCH", bp+"/status", `{"status":"Отменена"}`, 422)
	call(admin, "PATCH", bp+"/status", `{"status":"Отменена","reason":"Погода"}`, 204)
	call(admin, "DELETE", bp, "", 204)
	call(admin, "GET", bp, "", 404)
	codes := make(chan int, 2)
	for range 2 {
		go func() {
			req := httptest.NewRequest("POST", "/api/v1/tours", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+admin)
			w := httptest.NewRecorder()
			f.r.ServeHTTP(w, req)
			codes <- w.Code
		}()
	}
	a, b := <-codes, <-codes
	if !(a == 201 && b == 409 || a == 409 && b == 201) {
		t.Fatalf("concurrent reservations: %d %d", a, b)
	}
}
