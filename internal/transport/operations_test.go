package transport

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/report"
	"bambam/internal/repository"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestOperations проверяет публикацию, хранение версий, отчётность и имитацию банка.
func TestOperations(t *testing.T) {
	f := newFleetFixture(t, true)
	call := f.request(t)
	_, client := reviewClient(t, f, "+79000000900")
	staff := "/staff/" + f.gid.String()
	call(f.guide, "GET", "/staff", "", 403)
	call(f.admin, "GET", "/staff", "", 200)
	call(f.admin, "PATCH", staff, `{"hourlyRate":"650","email":"a@example.org"}`, 200)
	if !strings.Contains(call(f.admin, "GET", staff, "", 200), "650") {
		t.Fatal("staff")
	}
	route, point := uuid.New(), uuid.New()
	if err := f.db.Exec(`INSERT INTO routes(id,name,format,photos) VALUES (?, 'Музей','BUS','["https://example.org/a.jpg","https://example.org/b.jpg"]')`, route).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("INSERT INTO points(id,name,latitude,longitude) VALUES (?, 'Парк',0,0)", point).Error; err != nil {
		t.Fatal(err)
	}
	call(f.admin, "POST", "/buses", `{"plate":"А123ВС78","capacity":20,"available":true}`, 201)
	now := time.Now().UTC()
	if err := f.db.Exec("INSERT INTO route_points(route_id,position,point_id) VALUES (?,1,?)", route, point).Error; err != nil {
		t.Fatal(err)
	}
	plan := fmt.Sprintf(`{"meetingPointId":"%s","routeId":"%s","guideId":"%s","price":150,"seatLimit":2,"startsAt":"%s","endsAt":"%s","pickupAt":"%s","pickupPlace":"Площадь"}`, point, route, f.gid, now.Add(30*time.Minute).Format(time.RFC3339), now.Add(90*time.Minute).Format(time.RFC3339), now.Add(15*time.Minute).Format(time.RFC3339))
	call(f.guide, "POST", "/tours/preview", plan, 403)
	proposed := call(f.admin, "POST", "/tours/preview", plan, 200)
	if !strings.Contains(proposed, f.driver.String()) || !strings.Contains(proposed, f.gid.String()) {
		t.Fatal(proposed)
	}
	trip := responseID(t, call(f.admin, "POST", "/tours", plan, 201))
	call(f.admin, "POST", "/tours/preview", plan, 409)
	call(f.admin, "POST", "/tours/preview", `{"tourId":"`+trip.String()+`",`+plan[1:], 200)
	assignments := call(f.guide, "GET", "/assignments", "", 200)
	if !strings.Contains(assignments, `"meetingPoint":"Парк"`) || !strings.Contains(assignments, point.String()) ||
		!strings.Contains(assignments, `"photos":["https://example.org/a.jpg","https://example.org/b.jpg"]`) {
		t.Fatal(assignments)
	}
	tp := "/tours/" + trip.String()
	detail := "/departures/" + trip.String()
	assignment := "/assignments/" + trip.String()
	call(client, "GET", detail, "", 404)
	call(f.other, "GET", assignment, "", 404)
	call(f.admin, "POST", tp+"/reminders", "", 409)
	for _, token := range []string{f.guide, f.driverToken} {
		data := call(token, "GET", assignment, "", 200)
		for _, field := range []string{`"format":"BUS"`, `"seatLimit":2`, `"freeSeats":2`, `"price":"150"`, `"driver":"`, route.String()} {
			if !strings.Contains(data, field) {
				t.Fatal(data)
			}
		}
	}
	passport := `{"passportSeries":"0123","passportNumber":"456789"}`
	call(f.admin, "PATCH", "/auth/me", passport, 403)
	for _, token := range []string{f.guide, f.driverToken} {
		call(token, "PATCH", "/auth/me", `{"passportSeries":"0123"}`, 422)
		call(token, "PATCH", "/auth/me", `{"passportSeries":"0123","passportNumber":"aaaaaa"}`, 422)
		for _, data := range []string{call(token, "PATCH", "/auth/me", passport, 200), call(token, "GET", "/auth/me", "", 200)} {
			if !strings.Contains(data, `"hasPassport":true`) || strings.Contains(data, "passportNumber") || strings.Contains(data, "456789") {
				t.Fatal(data)
			}
		}
	}
	call(f.guide, "PATCH", "/auth/me", `{"firstName":"Нина"}`, 403)
	call(f.driverToken, "PATCH", "/auth/me", `{"hourlyRate":2000}`, 400)
	call(f.guide, "PATCH", "/auth/me", `{"phone":"+79000000000"}`, 409)
	call(f.guide, "PATCH", "/auth/me", `{"email":"new@example.org"}`, 200)
	if !strings.Contains(call(f.guide, "GET", "/auth/me", "", 200), "new@example.org") {
		t.Fatal("контакты")
	}
	call(f.driverToken, "PATCH", "/auth/me", `{"email":""}`, 200)
	call(f.admin, "PATCH", "/auth/me", `{"phone":"invalid"}`, 422)
	reserve := fmt.Sprintf(`{"tourId":"%s"}`, trip)
	call(f.admin, "DELETE", staff, "", 409)
	call(f.admin, "PATCH", staff, `{"available":false}`, 409)
	call(f.other, "POST", tp+"/approval", `{"accept":true}`, 403)
	call(f.guide, "POST", tp+"/approval", `{"accept":true}`, 204)
	call(client, "POST", "/contracts", reserve, 409)
	call(f.driverToken, "POST", tp+"/approval", `{"accept":true}`, 204)
	if catalog := call(client, "GET", "/catalog", "", 200); !strings.Contains(catalog, trip.String()) || !strings.Contains(catalog, point.String()) {
		t.Fatal("approval")
	}
	call(f.admin, "PATCH", tp, `{"pickupPlace":"Новая площадь"}`, 200)
	call(client, "POST", "/contracts", reserve, 409)
	call(f.guide, "POST", tp+"/approval", `{"accept":true}`, 204)
	call(f.driverToken, "POST", tp+"/approval", `{"accept":true}`, 204)
	c := readContract(t, call(client, "POST", "/contracts", reserve, 201))
	cp := fmt.Sprintf("/contracts/%d", c.Number)
	call(client, "PATCH", "/auth/me", `{"firstName":"Алёна","email":"","passportSeries":"2222","passportNumber":"224455"}`, 200)
	profile := call(client, "GET", "/auth/me", "", 200)
	if strings.Contains(profile, "passport") || !strings.Contains(profile, "Алёна") || strings.Contains(call(client, "GET", cp, "", 200), "Алёна") {
		t.Fatal(profile)
	}
	call(client, "PATCH", "/auth/me", `{"phone":"+79000000000"}`, 409)
	call(client, "PATCH", "/auth/me", `{"passportNumber":"223344"}`, 422)
	call(client, "PATCH", "/auth/me", `{"role":"ADMIN"}`, 400)
	call(client, "PATCH", "/auth/me", `{"birthDate":"2090-01-01"}`, 422)
	call(f.guide, "PATCH", "/auth/me", `{}`, 403)
	call(f.admin, "PATCH", tp, `{"guideId":"`+f.otherID.String()+`"}`, 409)
	call(client, "PATCH", cp, `{"version":1,"firstName":"Нина","passportSeries":"2222","passportNumber":"123456"}`, 200)
	call(client, "PATCH", cp, `{"version":1,"phone":"+79000000110"}`, 409)
	c = readContract(t, call(client, "POST", cp+"/payments", `{"version":2,"amount":150,"mockResult":"declined"}`, 200))
	if c.SignedAt != nil || c.Invoice == nil {
		t.Fatal(c)
	}
	call(client, "PATCH", cp, `{"version":2,"firstName":"Нина"}`, 409)
	c = readContract(t, call(client, "POST", cp+"/payments", `{"version":2,"amount":150}`, 200))
	if c.SignedAt == nil || c.Status != booking.Paid || c.Ticket == nil || !strings.Contains(c.Ticket.Name, "Нина") {
		t.Fatal(c)
	}
	_, other := reviewClient(t, f, "+79000000901")
	if call(other, "GET", "/departures", "", 200) != "[]" {
		t.Fatal("чужая экскурсия")
	}
	second := readContract(t, call(other, "POST", "/contracts", reserve, 201))
	if data := call(client, "GET", "/departures", "", 200); !strings.Contains(data, `"freeSeats":0`) || strings.Contains(data, "driverId") {
		t.Fatal(data)
	}
	call(client, "GET", "/catalog?availability=unknown", "", 422)
	call(client, "GET", "/catalog?availability=full&seats=1", "", 422)
	for _, filter := range []string{"", "available", "full", "all"} {
		data := call(client, "GET", "/catalog?availability="+filter, "", 200)
		want := filter == "full" || filter == "all"
		if strings.Contains(data, trip.String()) != want {
			t.Fatal(filter, data)
		}
	}
	if data := call(other, "GET", detail, "", 200); !strings.Contains(data, `"seatLimit":2`) {
		t.Fatal(data)
	}
	secondPath := fmt.Sprintf("/contracts/%d", second.Number)
	call(other, "POST", secondPath+"/payments", `{"version":1,"amount":150}`, 200)
	cancelled := readContract(t, call(other, "POST", secondPath+"/cancel", `{"reason":"Перенос"}`, 200))
	if len(cancelled.Payments[0].Refunds) != 1 || cancelled.Payments[0].Refunds[0].Status != booking.Confirmed {
		t.Fatal("refund")
	}
	call(f.guide, "POST", tp+"/reminders", "", 403)
	for _, want := range []string{`{"sent":3}`, `{"sent":0}`} {
		if got := call(f.admin, "POST", tp+"/reminders", "", 200); got != want {
			t.Fatal(got)
		}
	}
	summary := "/notifications?summary=true&limit=1"
	if got := call(client, "GET", summary, "", 200); !strings.Contains(got, "manual-") || strings.Contains(got, `"unreadCount":0`) {
		t.Fatal(got)
	}
	if strings.Contains(call(other, "GET", "/notifications", "", 200), "manual-") {
		t.Fatal("аннулированный билет")
	}
	call(client, "PATCH", "/notifications/read-all", "", 204)
	if !strings.Contains(call(client, "GET", summary, "", 200), `"unreadCount":0`) || strings.Contains(call(f.guide, "GET", summary, "", 200), `"unreadCount":0`) {
		t.Fatal("область прочтения")
	}
	repo := repository.NewBookingRepository(f.db)
	if err := repo.Dispatch(t.Context(), "Бюро"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call(client, "GET", "/notifications", "", 200), "Бюро") {
		t.Fatal("reminder")
	}
	if !strings.Contains(call(client, "GET", summary, "", 200), `"unreadCount":1`) {
		t.Fatal("будущее напоминание прочитано заранее")
	}
	call(client, "PATCH", fmt.Sprintf("/notifications/reminder-ticket-%d/read", c.Number), "", 204)
	if !strings.Contains(call(f.admin, "GET", "/history?resourceId="+f.gid.String(), "", 200), f.driver.String()) {
		t.Fatal("history")
	}
	hist := call(f.admin, "GET", fmt.Sprintf("/history?contractNumber=%d", c.Number), "", 200)
	if !strings.Contains(hist, "mock-bank") || strings.Contains(hist, "passportNumber") {
		t.Fatal(hist)
	}
	call(f.guide, "POST", tp+"/check-in", fmt.Sprintf(`{"ticket":"%s","identityConfirmed":true}`, c.Ticket.Number), 204)
	if !strings.Contains(call(f.admin, "GET", tp+"/group", "", 200), "Присутствовал") {
		t.Fatal("явка")
	}
	call(f.admin, "POST", tp+"/check-in", `{}`, 403)
	call(f.driverToken, "GET", tp+"/group", "", 403)
	call(f.guide, "PATCH", tp+"/status", `{"status":"Проводится"}`, 204)
	call(f.guide, "POST", tp+"/report", `{"status":"Проведена"}`, 200)
	call(client, "POST", "/reviews", fmt.Sprintf(`{"tourId":"%s","rating":5,"text":"Отлично"}`, trip), 201)
	if data := call(client, "GET", "/departures", "", 200); !strings.Contains(data, "Проведена") {
		t.Fatal(data)
	}
	call(f.admin, "POST", tp+"/reminders", "", 409)
	call(client, "GET", detail, "", 200)
	_, stranger := reviewClient(t, f, "+79000000902")
	call(stranger, "GET", detail, "", 404)
	date := now.In(report.Moscow).Format(time.DateOnly)
	query := "?from=" + date + "&to=" + date + "&routeId=" + route.String()
	call(client, "GET", "/reports/RPT-06"+query, "", 403)
	for i := 2; i <= 6; i++ {
		body := call(f.admin, "GET", fmt.Sprintf("/reports/RPT-0%d", i)+query, "", 200)
		if i == 6 && (!strings.Contains(body, "150.00") || !strings.Contains(body, "Отлично") || !strings.Contains(body, "50.00")) {
			t.Fatal(body)
		}
	}
	for format, marker := range map[string]string{"pdf": "%PDF", "csv": "Отзывы", "print": "БамБам"} {
		if !strings.Contains(call(f.admin, "GET", "/reports/RPT-06"+query+"&format="+format, "", 200), marker) {
			t.Fatal(format)
		}
	}
	if err := f.db.Exec("UPDATE bank_requests SET confirmed_at='2026-12-22 00:00:00+03' WHERE contract_number=? AND status=?", c.Number, booking.Confirmed).Error; err != nil {
		t.Fatal(err)
	}
	for i, day := range []string{"2026-12-21", "2026-12-22"} {
		data := call(f.admin, "GET", "/reports/RPT-02?from="+day+"&to="+day+"&routeId="+route.String(), "", 200)
		if strings.Contains(data, c.Payments[1].BankCode) != (i == 1) {
			t.Fatal(data)
		}
	}
	if err := f.db.Exec("UPDATE bank_requests SET confirmed_at=now() WHERE contract_number=? AND status=?", c.Number, booking.Confirmed).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("UPDATE bank_requests SET discrepancy='Сверить' WHERE contract_number=? AND status=?", c.Number, booking.Confirmed).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(call(f.admin, "GET", "/reports/RPT-06"+query, "", 409), "Сверить") {
		t.Fatal("missing issue")
	}
	if _, ok, err := repo.Claim(t.Context()); err != nil || !ok {
		t.Fatal("claim", err)
	}
	call(f.admin, "DELETE", staff, "", 204)
	call(f.admin, "GET", staff, "", 404)
	call(f.guide, "GET", "/assignments", "", 401)
}
