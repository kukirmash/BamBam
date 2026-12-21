package transport

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bambam/internal/domain/booking"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// bankCall имитирует адаптер с отдельным от пользовательских JWT ключом.
func bankCall(t *testing.T, f fleetFixture, method, path, body string, want int) string {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1/bank/requests"+path, strings.NewReader(body))
	req.Header.Set("X-Bank-Key", strings.Repeat("b", 32))
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("bank %s: %d %s", path, w.Code, w.Body)
	}
	return w.Body.String()
}

// ------------------------------------------------------------------------------
// readContract разбирает карточку и проверяет наличие номера.
func readContract(t *testing.T, body string) booking.Contract {
	t.Helper()
	var item booking.Contract
	if err := json.Unmarshal([]byte(body), &item); err != nil || item.Number == 0 {
		t.Fatal(body, err)
	}
	return item
}

// ------------------------------------------------------------------------------
// TestBookingHTTP проверяет сквозной путь от последнего места до отзыва и позднюю оплату.
func TestBookingHTTP(t *testing.T) {
	f := newFleetFixture(t)
	call := f.request(t)
	_, one := reviewClient(t, f, "+79000000200")
	_, two := reviewClient(t, f, "+79000000201")
	route, point := uuid.New(), uuid.New()
	if err := f.db.Exec("INSERT INTO routes(id,name,format) VALUES (?, 'Музей','WALKING')", route).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("INSERT INTO points(id,name,latitude,longitude) VALUES (?, 'Парк',0,0)", point).Error; err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		trip := responseID(t, call(f.admin, "POST", "/tours", fmt.Sprintf(`{"meetingPointId":"%s","routeId":"%s","guideId":"%s","price":150,"seatLimit":1,"startsAt":"2030-07-0%dT10:00:00Z","endsAt":"2030-07-0%dT12:00:00Z"}`, point, route, f.gid, i, i), 201))
		tp := "/tours/" + trip.String()
		call(f.guide, "POST", tp+"/approval", `{"accept":true}`, 204)
		if !strings.Contains(call(one, "GET", "/catalog?maxPrice=150&seats=1&format=WALKING", "", 200), trip.String()) {
			t.Fatal("catalog")
		}
		if !strings.Contains(call(f.guide, "GET", "/assignments", "", 200), trip.String()) {
			t.Fatal("assignments")
		}
		body := fmt.Sprintf(`{"tourId":"%s"}`, trip)
		type response struct {
			who string
			w   *httptest.ResponseRecorder
		}
		results := make(chan response, 2)
		for _, who := range []string{one, two} {
			go func() {
				req := httptest.NewRequest("POST", "/api/v1/contracts", strings.NewReader(body))
				req.Header.Set("Authorization", "Bearer "+who)
				w := httptest.NewRecorder()
				f.r.ServeHTTP(w, req)
				results <- response{who, w}
			}()
		}
		a, b := <-results, <-results
		if b.w.Code == 201 {
			a, b = b, a
		}
		if a.w.Code != 201 || b.w.Code != 409 {
			t.Fatalf("%d %s %d %s", a.w.Code, a.w.Body, b.w.Code, b.w.Body)
		}
		owner := a.who
		c := readContract(t, a.w.Body.String())
		cp := fmt.Sprintf("/contracts/%d", c.Number)
		call(b.who, "GET", cp, "", 403)
		if i == 1 {
			call(b.who, "GET", cp+"/pdf", "", 403)
			call(f.guide, "GET", cp+"/pdf", "", 403)
			call("", "GET", cp+"/pdf", "", 401)
			for _, token := range []string{owner, f.admin} {
				doc := call(token, "GET", cp+"/pdf", "", 200)
				if !strings.HasPrefix(doc, "%PDF-") || !strings.Contains(doc, "%%EOF") {
					t.Fatal("invalid contract PDF")
				}
			}
			page := call(owner, "GET", cp, "", 200)
			for _, word := range []string{"Проект договора", "Музей", "Парк", "150,00 руб.", "Версия 1"} {
				if !strings.Contains(page, word) {
					t.Fatal("missing", word)
				}
			}
		}
		call(b.who, "POST", cp+"/cancel", `{"reason":"X"}`, 403)
		call(owner, "POST", "/contracts", body, 409)
		revised := readContract(t, call(owner, "POST", cp+"/revise", `{"version":1,"firstName":"Николай"}`, 200))
		if revised.Passenger.FirstName != "Николай" || revised.Version != 2 || !revised.ExpiresAt.Equal(c.ExpiresAt) {
			t.Fatal(revised)
		}
		call(owner, "POST", cp+"/payments", `{"version":1,"amount":150}`, 409)
		call(owner, "POST", cp+"/payments", `{"version":2,"amount":1}`, 409)
		for range 2 {
			c = readContract(t, call(owner, "POST", cp+"/payments", `{"version":2,"amount":150}`, 200))
		}
		call(owner, "GET", cp+"/invoice", "", 200)
		if c.SignedAt != nil || len(c.Payments) != 1 {
			t.Fatal(c)
		}
		id := c.Payments[0].RequestID.String()
		if !strings.Contains(bankCall(t, f, "GET", "", "", 200), id) {
			t.Fatal("missing bank request")
		}
		call(f.admin, "GET", "/bank/requests", "", 401)
		if i == 2 {
			call(f.admin, "PATCH", tp+"/status", `{"status":"Отменена","reason":"Погода"}`, 204)
		}
		answer := fmt.Sprintf(`{"requestId":"%s","amount":150,"bankCode":"bank-%d","confirmedAt":"%s","status":"Подтверждена"}`, id, i, time.Now().UTC().Format(time.RFC3339Nano))
		for range 2 {
			bankCall(t, f, "POST", "/"+id+"/result", answer, 204)
		}
		c = readContract(t, call(owner, "GET", cp, "", 200))
		call(owner, "GET", cp+"/receipt", "", 200)
		if i == 2 {
			if c.Ticket != nil || c.Status != booking.Cancelled || len(c.Payments[0].Refunds) != 1 {
				t.Fatal(c)
			}
			if !strings.Contains(call(owner, "GET", "/notifications", "", 200), "Погода") {
				t.Fatal("notice")
			}
			rid := c.Payments[0].Refunds[0].RequestID.String()
			bankCall(t, f, "POST", "/"+rid+"/result", fmt.Sprintf(`{"requestId":"%s","amount":150,"status":"Отклонена","reason":"отказ"}`, rid), 204)
			bankCall(t, f, "POST", "/"+rid+"/result", fmt.Sprintf(`{"requestId":"%s","amount":150,"status":"Отклонена","reason":"отказ","absenceChecked":true}`, rid), 204)
			retry := fmt.Sprintf(`{"refundId":"%s"}`, rid)
			call(f.admin, "POST", cp+"/refunds/retry", retry, 200)
			call(f.admin, "POST", cp+"/refunds/retry", retry, 409)
			continue
		}
		if c.Ticket == nil || c.Status != booking.Paid {
			t.Fatal(c)
		}
		call(owner, "GET", cp+"/ticket/qr", "", 200)
		call(f.other, "GET", tp+"/group", "", 403)
		if !strings.Contains(call(f.guide, "GET", tp+"/group?q="+c.Ticket.Number, "", 200), c.Ticket.Number) {
			t.Fatal("group")
		}
		mark := fmt.Sprintf(`{"ticket":"%s","identityConfirmed":true}`, c.Ticket.QRCode)
		if i == 3 {
			for range 2 {
				call(owner, "POST", cp+"/cancel", `{"reason":"Смена планов"}`, 200)
			}
			call(owner, "GET", cp+"/ticket/qr", "", 404)
			call(f.guide, "POST", tp+"/check-in", mark, 409)
			call(b.who, "POST", "/contracts", body, 201)
			if !strings.Contains(call(owner, "GET", cp+"/refunds", "", 200), booking.Waiting) {
				t.Fatal("missing refund")
			}
			continue
		}
		if i == 4 {
			call(f.guide, "PATCH", tp+"/status", `{"status":"Проводится"}`, 204)
			call(f.guide, "POST", tp+"/check-in", mark, 409)
			call(f.guide, "POST", tp+"/report", `{"status":"Проведена"}`, 200)
			if !strings.Contains(call(f.admin, "GET", tp+"/report", "", 200), `"absent":1`) {
				t.Fatal("absence")
			}
			call(owner, "POST", "/reviews", fmt.Sprintf(`{"tourId":"%s","rating":5}`, trip), 409)
			continue
		}
		call(f.guide, "POST", tp+"/check-in", mark, 204)
		call(f.guide, "POST", tp+"/check-in", mark, 409)
		call(f.guide, "PATCH", tp+"/status", `{"status":"Проводится"}`, 204)
		call(f.guide, "POST", tp+"/report", `{"status":"Проведена"}`, 200)
		if !strings.Contains(call(f.admin, "GET", tp+"/report", "", 200), `"present":1`) {
			t.Fatal("attendance")
		}
		call(owner, "POST", "/reviews", fmt.Sprintf(`{"tourId":"%s","rating":5}`, trip), 201)
	}
}
