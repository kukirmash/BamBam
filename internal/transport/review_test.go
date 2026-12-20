package transport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"

	"bambam/internal/domain/identity"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// reviewClient создаёт клиента и получает его JWT через публичный API.
func reviewClient(t *testing.T, f fleetFixture, phone string) (uuid.UUID, string) {
	t.Helper()
	call := f.request(t)
	account := fmt.Sprintf(`"phone":"%s","password":"client-test"`, phone)
	id := responseID(t, call("", "POST", "/auth/register", `{"firstName":"Иван","lastName":"Орлов","birthDate":"1990-01-01","passportSeries":"1234","passportNumber":"567890",`+account+"}", 201))
	var tokens identity.Tokens
	if err := json.Unmarshal([]byte(call("", "POST", "/auth/login", "{"+account+"}", 200)), &tokens); err != nil {
		t.Fatal(err)
	}
	return id, tokens.AccessToken
}

// ------------------------------------------------------------------------------
// TestReviewHTTP проверяет явку, параллельную публикацию, авторство и вложения.
func TestReviewHTTP(t *testing.T) {
	f := newFleetFixture(t)
	call := f.request(t)
	client, token := reviewClient(t, f, "+79000000110")
	_, other := reviewClient(t, f, "+79000000111")
	route, point := uuid.New(), uuid.New()
	if err := f.db.Exec("INSERT INTO routes(id,name,format) VALUES (?, 'Музей','WALKING')", route).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("INSERT INTO points(id,name,latitude,longitude) VALUES (?, 'Парк',0,0)", point).Error; err != nil {
		t.Fatal(err)
	}
	trip := responseID(t, call(f.admin, "POST", "/tours", fmt.Sprintf(`{"meetingPointId":"%s","routeId":"%s","guideId":"%s","price":150,"seatLimit":2,"startsAt":"2030-07-12T10:00:00Z","endsAt":"2030-07-12T12:00:00Z"}`, point, route, f.gid), 201))
	body := fmt.Sprintf(`{"tourId":"%s","rating":5}`, trip)
	call(f.admin, "POST", "/reviews", body, 403)
	call(f.guide, "GET", "/reviews", "", 403)
	call(token, "POST", "/reviews", body, 409)
	if err := f.db.Exec("INSERT INTO attendance(tour_id,client_id,guide_id,result) VALUES (?,?,?,'Присутствовал')", trip, client, f.gid).Error; err != nil {
		t.Fatal(err)
	}
	status := "/tours/" + trip.String() + "/status"
	call(f.guide, "POST", "/tours/"+trip.String()+"/approval", `{"accept":true}`, 204)
	call(f.guide, "PATCH", status, `{"status":"Проводится"}`, 204)
	call(f.guide, "PATCH", status, `{"status":"Проведена"}`, 204)
	call(other, "POST", "/reviews", body, 409)
	if !strings.Contains(call(token, "GET", "/reviews/eligible", "", 200), trip.String()) {
		t.Fatal("missing eligible tour")
	}
	for _, rating := range []string{"0", "2.5", "6"} {
		call(token, "POST", "/reviews", strings.Replace(body, "5}", rating+"}", 1), 422)
	}
	replies := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			req := httptest.NewRequest("POST", "/api/v1/reviews", strings.NewReader(body))
			req.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			f.r.ServeHTTP(w, req)
			replies <- w
		}()
	}
	a, b := <-replies, <-replies
	if b.Code == 201 {
		a, b = b, a
	}
	if a.Code != 201 || b.Code != 409 {
		t.Fatalf("%d %s %d %s", a.Code, a.Body, b.Code, b.Body)
	}
	item := a.Body.String()
	path := "/reviews/" + responseID(t, item).String()
	if call(token, "GET", "/reviews/eligible", "", 200) != "[]" || call(other, "GET", "/reviews?mine=true", "", 200) != "[]" {
		t.Fatal("incorrect scope")
	}
	if call(f.admin, "GET", "/reviews?tourId="+trip.String()+"&routeId="+route.String(), "", 200) != "["+item+"]" || call(token, "GET", "/reviews?mine=true", "", 200) != "["+item+"]" {
		t.Fatal("review filter")
	}
	call(other, "PATCH", path, `{"rating":3}`, 403)
	call(other, "DELETE", path, "", 403)
	call(f.admin, "DELETE", path, "", 403)
	call(token, "PATCH", path, `{"tourId":"`+trip.String()+`"}`, 422)
	call(token, "PATCH", path, `{"text":"Музей"}`, 200)
	var data, payload bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 100, 100))); err != nil {
		t.Fatal(err)
	}
	form := multipart.NewWriter(&payload)
	part, err := form.CreateFormFile("photo", "review.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(data.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("PATCH", "/api/v1"+path, &payload)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	f.r.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Музей") {
		t.Fatal(w.Code, w.Body)
	}
	if call(other, "GET", path+"/photo", "", 200) != data.String() {
		t.Fatal("wrong photo")
	}
	call(token, "PUT", path, `{"rating":1}`, 200)
	call(token, "GET", path+"/photo", "", 404)
	if strings.Contains(call(token, "GET", path, "", 200), "Музей") {
		t.Fatal("PUT kept text")
	}
	call(token, "DELETE", path, "", 204)
	call(token, "GET", path, "", 404)
}

// ------------------------------------------------------------------------------
// TestGalleryUploads проверяет доступ к фотографиям журнала и справочников.
func TestGalleryUploads(t *testing.T) {
	f := newFleetFixture(t)
	_, client := reviewClient(t, f, "+79000000333")
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	upload := func(token, purpose string, photo []byte, status int) string {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		if err := form.WriteField("purpose", purpose); err != nil {
			t.Fatal(err)
		}
		file, err := form.CreateFormFile("photo", "photo.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write(photo); err != nil {
			t.Fatal(err)
		}
		if err = form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/v1/uploads", &body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", form.FormDataContentType())
		w := httptest.NewRecorder()
		f.r.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%d: %s", w.Code, w.Body)
		}
		return strings.TrimPrefix(w.Header().Get("Location"), "/api/v1")
	}
	upload(client, "catalog", data.Bytes(), 403)
	upload(f.guide, "catalog", data.Bytes(), 403)
	upload(f.admin, "catalog", []byte("fake"), 422)
	path := upload(f.admin, "catalog", data.Bytes(), 201)
	call := f.request(t)
	if call(client, "GET", path, "", 200) != data.String() {
		t.Fatal("файл изменён")
	}
	private := upload(f.guide, "incident", data.Bytes(), 201)
	call(client, "GET", private, "", 404)
	call(f.other, "GET", private, "", 404)
	call(f.guide, "GET", private, "", 200)
	call(f.admin, "GET", private, "", 200)
}
