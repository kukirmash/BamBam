package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"bambam/internal/domain/catalog"
	"bambam/internal/domain/identity"
	"bambam/internal/repository"
	"bambam/internal/service"
	"bambam/internal/testutil"
	"bambam/internal/token"

	"github.com/gin-gonic/gin"
	"github.com/goccy/go-yaml"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// pointAuth заменяет проверку JWT в тестах справочника.
type pointAuth struct{ AuthService }

// ------------------------------------------------------------------------------
// Authenticate выдаёт тестовому пользователю роль из заголовка.
func (pointAuth) Authenticate(_ context.Context, token string) (service.Principal, error) {
	return service.Principal{User: identity.User{Role: identity.Role(token)}}, nil
}

// ------------------------------------------------------------------------------
// pointRequest выполняет запрос к справочнику точек.
func pointRequest(t *testing.T, r *gin.Engine, token, method, path, body string, want int) string {
	t.Helper()
	return catalogRequest(t, r, token, method, "/points"+path, body, want)
}

// ------------------------------------------------------------------------------
// catalogRequest выполняет запрос к API и проверяет статус ответа.
func catalogRequest(t *testing.T, r *gin.Engine, token, method, path, body string, want int) string {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body)
	}
	return w.Body.String()
}

// ------------------------------------------------------------------------------
// TestPointAccess проверяет запрет доступа и отклонение неверных данных до вызова БД.
func TestPointAccess(t *testing.T) {
	r := New(Services{Auth: pointAuth{}, Points: service.NewPointService(nil)})
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		path := ""
		if method != "GET" && method != "POST" {
			path = "/" + uuid.New().String()
		}
		pointRequest(t, r, "", method, path, "", 401)
		for _, role := range []string{"CLIENT", "GUIDE", "DRIVER"} {
			pointRequest(t, r, role, method, path, "", 403)
		}
	}
	pointRequest(t, r, "ADMIN", "GET", "/invalid", "", 400)
	pointRequest(t, r, "ADMIN", "GET", "/"+uuid.Nil.String(), "", 400)
	pointRequest(t, r, "ADMIN", "GET", "?limit=101", "", 400)
	for _, body := range []string{
		`{"name":"A","latitude":0}`,
		`{"name":"  ","latitude":0,"longitude":0}`,
		`{"name":"A","latitude":91,"longitude":0}`,
		`{"name":"A","latitude":0,"longitude":-181}`,
		`{"name":"A","latitude":0,"longitude":0,"photos":["invalid"]}`,
		`{"name":"A","latitude":0,"longitude":0,"cover":"https://example.org/a"}`,
	} {
		pointRequest(t, r, "ADMIN", "POST", "", body, 422)
	}
}

// ------------------------------------------------------------------------------
// TestPointCRUD проверяет жизненный цикл точки, историю и ограничения маршрута.
func TestPointCRUD(t *testing.T) {
	db := testutil.Postgres(t)
	manager, err := token.NewJWTManager(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	auth, err := service.NewAuthService(repository.NewAuthRepository(db), manager, bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	admin := service.Account{FirstName: "Анна", LastName: "Иванова", Phone: "+79000000000", BirthDate: "1990-01-01", Password: "admin-test"}
	if err = auth.CreateAdmin(t.Context(), admin); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.Login(t.Context(), admin.Phone, admin.Password)
	if err != nil {
		t.Fatal(err)
	}
	r := New(Services{Auth: auth, Points: service.NewPointService(repository.NewPointRepository(db)), Routes: service.NewRouteService(repository.NewRouteRepository(db))})
	pointRequest(t, r, tokens.RefreshToken, "GET", "", "", 401)
	old := tokens
	tokens, err = auth.Refresh(t.Context(), old.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = auth.Refresh(t.Context(), old.RefreshToken); !errors.Is(err, service.ErrUnauthorized) {
		t.Fatal("refresh replay")
	}
	principal, err := auth.Authenticate(t.Context(), tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string, want int) string {
		t.Helper()
		return pointRequest(t, r, tokens.AccessToken, method, path, body, want)
	}
	if call("GET", "", "", 200) != "[]" {
		t.Fatal("expected empty list")
	}
	body := call("POST", "", `{"name":"Мост","description":"Описание","latitude":0,"longitude":180,"photos":["https://example.org/a"],"cover":"https://example.org/a"}`, 201)
	var p catalog.Point
	if err := json.Unmarshal([]byte(body), &p); err != nil || p.ID == uuid.Nil {
		t.Fatal(body)
	}
	path := "/" + p.ID.String()
	var route catalog.Route
	routeBody := catalogRequest(t, r, tokens.AccessToken, "POST", "/routes", `{"name":"Тест","format":"BUS","points":[{"position":1,"pointId":"`+p.ID.String()+`"}]}`, 201)
	if err := json.Unmarshal([]byte(routeBody), &route); err != nil || route.ID == uuid.Nil {
		t.Fatal(routeBody)
	}
	routePath := "/routes/" + route.ID.String()
	for i, role := range []identity.Role{identity.RoleClient, identity.RoleGuide, identity.RoleDriver} {
		account := admin
		account.Phone = []string{"+79000000001", "+79000000002", "+79000000003"}[i]
		if role == identity.RoleClient {
			_, err = auth.Register(t.Context(), service.ClientInput{Account: account, PassportSeries: "1234", PassportNumber: "567890"})
		} else {
			available := true
			_, err = auth.CreateStaff(t.Context(), principal.User, service.StaffInput{Account: account, Role: role, Available: &available, HourlyRate: "500"})
		}
		if err != nil {
			t.Fatal(err)
		}
		pair, err := auth.Login(t.Context(), account.Phone, account.Password)
		if err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{"GET", "POST"} {
			pointRequest(t, r, pair.AccessToken, method, "", "", 403)
			catalogRequest(t, r, pair.AccessToken, method, "/routes", "", 403)
		}
		for _, method := range []string{"GET", "PUT", "PATCH", "DELETE"} {
			pointRequest(t, r, pair.AccessToken, method, path, "", 403)
			catalogRequest(t, r, pair.AccessToken, method, routePath, "", 403)
		}
	}
	if call("GET", path, "", 200) != body || call("GET", "?page=1&limit=1", "", 200) != "["+body+"]" {
		t.Fatal("read mismatch")
	}
	call("PATCH", path, `{"photos":[]}`, 422)
	call("PATCH", path, `{"latitude":-91}`, 422)
	edited := call("PATCH", path, `{"longitude":0,"photos":[],"cover":null}`, 200)
	if edited != call("GET", path, "", 200) || !strings.Contains(edited, `"longitude":0`) || !strings.Contains(edited, `"description":"Описание"`) {
		t.Fatal(edited)
	}
	replaced := call("PUT", path, `{"name":"Парк","latitude":30,"longitude":35}`, 200)
	if replaced != call("GET", path, "", 200) || !strings.Contains(replaced, `"description":""`) {
		t.Fatal(replaced)
	}
	if !strings.Contains(call("DELETE", path, "", 409), route.ID.String()) {
		t.Fatal("missing route ID")
	}
	if call("GET", path, "", 200) != replaced {
		t.Fatal("point changed on conflict")
	}
	catalogRequest(t, r, tokens.AccessToken, "DELETE", routePath, "", 204)
	call("DELETE", path, "", 204)
	call("GET", path, "", 404)
	call("DELETE", path, "", 404)
	call("PATCH", path, `{"name":"Мост"}`, 404)
	if err = auth.Logout(t.Context(), principal); err != nil {
		t.Fatal(err)
	}
	call("GET", "", "", 401)
	var names []string
	if err := db.Raw("SELECT previous->>'name' FROM point_history WHERE point_id = ? ORDER BY revision", p.ID).Scan(&names).Error; err != nil || strings.Join(names, ",") != "Мост,Мост,Парк" {
		t.Fatal("history", names, err)
	}
}

// ------------------------------------------------------------------------------
// TestCatalogSwagger сверяет маршруты справочника с операциями OpenAPI.
func TestCatalogSwagger(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(spec, &doc); err != nil {
		t.Fatal(err)
	}
	for _, route := range New(Services{Auth: pointAuth{}}).Routes() {
		path := strings.TrimPrefix(route.Path, "/api/v1")
		if strings.HasPrefix(route.Path, "/api/v1/") && doc.Paths[strings.NewReplacer(":id", "{id}", ":code", "{code}").Replace(path)][strings.ToLower(route.Method)] == nil {
			t.Errorf("missing operation %s %s", route.Method, path)
		}
	}
}
