package transport

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/media"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	swaggerFiles "github.com/swaggo/files/v2"
)

// ------------------------------------------------------------------------------
// spec содержит описание API для Swagger UI.
//
//go:embed openapi.yaml
var spec []byte

// ------------------------------------------------------------------------------
// AuthService — операции, доступные HTTP-обработчикам.
// Создание администратора доступно только через CLI.
type AuthService interface {
	EditProfile(context.Context, identity.User, service.ProfileEdit) (identity.User, error)
	Staff(context.Context, identity.User, *uuid.UUID, int, int) ([]identity.Staff, error)
	EditStaff(context.Context, identity.User, uuid.UUID, service.StaffEdit, string) (identity.Staff, error)
	History(context.Context, identity.User, identity.HistoryFilter, int, int) ([]identity.Change, error)
	Register(context.Context, service.ClientInput) (*identity.User, error)
	CreateStaff(context.Context, identity.User, service.StaffInput) (*identity.User, error)
	Login(ctx context.Context, phone, password string) (identity.Tokens, error)
	Refresh(ctx context.Context, token string) (identity.Tokens, error)
	Authenticate(ctx context.Context, token string) (service.Principal, error)
	Logout(context.Context, service.Principal) error
}

// ------------------------------------------------------------------------------
// handler объединяет HTTP-обработчики, использующие общий сервис авторизации.
type handler struct {
	auth AuthService
}

// ------------------------------------------------------------------------------
// Services объединяет зависимости HTTP-обработчиков.
type Services struct {
	Uploads   UploadService
	Reports   ReportService
	Auth      AuthService
	Points    PointService
	Routes    RouteService
	Buses     BusService
	Incidents IncidentService
	Tours     TourService
	Reviews   ReviewService
	Bookings  BookingService
	BankKey   string
}

// ------------------------------------------------------------------------------
// New настраивает маршруты Gin, журналирование запросов и Swagger UI.
func New(services Services) *gin.Engine {
	// Отклоняем лишние поля, например role при самостоятельной регистрации.
	gin.EnableJsonDecoderDisallowUnknownFields()

	r := gin.New()
	// В журнал пишем шаблон маршрута и статус. Тело запроса и токены остаются вне логов.
	r.Use(func(c *gin.Context) {
		start := time.Now()
		limit := int64(16384)
		if c.ContentType() == "multipart/form-data" && (c.FullPath() == "/api/v1/uploads" || c.FullPath() == "/api/v1/reviews" || c.FullPath() == "/api/v1/reviews/:id") {
			limit += media.MaxPhotoSize
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		defer func() {
			if recover() != nil {
				fail(c, errors.New("panic"))
			}
			slog.Info("http", "method", c.Request.Method, "route", c.FullPath(), "status", c.Writer.Status(), "duration", time.Since(start))
		}()
		c.Next()
	})
	r.GET("/swagger/openapi.yaml", func(c *gin.Context) { c.Data(200, "application/yaml", spec) })
	r.GET("/swagger/index.html", func(c *gin.Context) {
		c.Data(200, "text/html; charset=utf-8", []byte(`<!doctype html><html><head><title>Bambam API</title><link rel="stylesheet" href="assets/swagger-ui.css"></head>
 <body><div id="swagger-ui"></div><script src="assets/swagger-ui-bundle.js"></script>
 <script>SwaggerUIBundle({url:"openapi.yaml",dom_id:"#swagger-ui",validatorUrl:null})</script></body></html>`))
	})
	r.StaticFS("/swagger/assets", http.FS(swaggerFiles.FS))

	h := handler{services.Auth}

	api := r.Group("/api/v1")
	// Ответы могут содержать токены и персональные данные.
	api.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	api.POST("/auth/register", h.register)
	api.POST("/auth/login", h.login)
	api.POST("/auth/refresh", h.refresh)
	api.GET("/auth/me", h.protected(h.me))
	api.PATCH("/auth/me", h.allow(identity.RoleClient, identity.RoleAdmin, identity.RoleDriver, identity.RoleGuide), h.editProfile)
	api.POST("/auth/logout", h.protected(h.logout))
	api.POST("/staff", h.protected(h.staff))
	api.GET("/staff", h.adminOnly(), h.staffList)
	api.Match([]string{"GET", "PUT", "PATCH", "DELETE"}, "/staff/:id", h.adminOnly(), withID(h.staffItem))
	api.GET("/history", h.adminOnly(), h.history)
	api.GET("/reports/:code", h.adminOnly(), reports(services.Reports))
	uploads := uploadHandler{services.Uploads}
	api.POST("/uploads", h.allow(identity.RoleAdmin, identity.RoleGuide), uploads.save)
	api.GET("/uploads/:id", h.allow(identity.RoleAdmin, identity.RoleGuide, identity.RoleClient, identity.RoleDriver), withID(uploads.get))
	registerPoints(api, h, services.Points)
	registerRoutes(api, h, services.Routes)
	registerBuses(api, h, services.Buses)
	registerIncidents(api, h, services.Incidents)
	registerTours(api, h, services.Tours)
	registerReviews(api, h, services.Reviews)
	registerBookings(api, h, services)

	return r
}

// ------------------------------------------------------------------------------
// problem возвращает ошибку в формате Problem Details и прерывает обработку запроса.
func problem(c *gin.Context, status int, detail string) {
	c.Header("Content-Type", "application/problem+json")
	c.AbortWithStatusJSON(status, gin.H{"type": "about:blank", "status": status, "title": http.StatusText(status), "detail": detail, "instance": c.Request.URL.Path})
}

// ------------------------------------------------------------------------------
// fail переводит ошибки сервиса в HTTP-ответы без раскрытия деталей БД.
func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalid):
		problem(c, 422, "Проверьте данные профиля и формат полей")
	case errors.Is(err, service.ErrConflict):
		problem(c, 409, "Телефон уже зарегистрирован")
	case errors.Is(err, service.ErrUnauthorized):
		c.Header("WWW-Authenticate", "Bearer")
		problem(c, 401, "Неверные данные для входа или недействительный токен")
	case errors.Is(err, service.ErrForbidden):
		problem(c, 403, "Недостаточно прав")
	default:
		slog.Error("request failed", "route", c.FullPath(), "type", fmt.Sprintf("%T", err))
		problem(c, 500, "Внутренняя ошибка сервера")
	}
}

// ------------------------------------------------------------------------------
// bind декодирует и проверяет JSON, а при ошибке отправляет клиенту ответ 400.
func bind(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		problem(c, 400, "Проверьте JSON и обязательные поля")
		return false
	}
	return true
}

// ------------------------------------------------------------------------------
// protected передаёт обработчику пользователя и сессию из проверенного JWT.
// Право на конкретное действие, например создание сотрудника, проверяет сервис.
func (h handler) protected(next func(*gin.Context, service.Principal)) gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			fail(c, service.ErrUnauthorized)
			return
		}
		p, err := h.auth.Authenticate(c.Request.Context(), parts[1])
		if err != nil {
			fail(c, err)
			return
		}
		c.Request = c.Request.WithContext(identity.WithActor(c.Request.Context(), p.User.ID.String()))
		next(c, p)
	}
}

// ------------------------------------------------------------------------------
// register принимает данные клиента и возвращает созданный профиль.
func (h handler) register(c *gin.Context) {
	var in service.ClientInput
	if !bind(c, &in) {
		return
	}
	u, err := h.auth.Register(c.Request.Context(), in)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, u)
}

// ------------------------------------------------------------------------------
// staff передаёт сервису данные нового сотрудника и пользователя, который его регистрирует.
func (h handler) staff(c *gin.Context, p service.Principal) {
	var in service.StaffInput
	if !bind(c, &in) {
		return
	}
	u, err := h.auth.CreateStaff(c.Request.Context(), p.User, in)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(201, u)
}

// ------------------------------------------------------------------------------
// login принимает телефон и пароль и возвращает пару JWT при успешном входе.
func (h handler) login(c *gin.Context) {
	var in struct {
		Phone    string `json:"phone" binding:"required"`
		Password string `json:"password" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	t, err := h.auth.Login(c.Request.Context(), in.Phone, in.Password)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, t)
}

// ------------------------------------------------------------------------------
// refresh принимает refresh-токен и возвращает новую пару JWT.
func (h handler) refresh(c *gin.Context) {
	var in struct {
		Token string `json:"refreshToken" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	t, err := h.auth.Refresh(c.Request.Context(), in.Token)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, t)
}

// ------------------------------------------------------------------------------
// me возвращает профиль владельца проверенной сессии.
func (h handler) me(c *gin.Context, p service.Principal) {
	c.JSON(200, p.User)
}

// ------------------------------------------------------------------------------
// logout завершает текущую сессию и возвращает статус 204 без тела ответа.
func (h handler) logout(c *gin.Context, p service.Principal) {
	if err := h.auth.Logout(c.Request.Context(), p); err != nil {
		fail(c, err)
		return
	}
	c.Status(204)
}

// ------------------------------------------------------------------------------
// adminOnly допускает к группе маршрутов только администратора с действующей сессией.
func (h handler) adminOnly() gin.HandlerFunc {
	return h.allow(identity.RoleAdmin)
}

// ------------------------------------------------------------------------------
// allow передаёт обработчику проверенного участника запроса после проверки роли.
func (h handler) allow(roles ...identity.Role) gin.HandlerFunc {
	return h.protected(func(c *gin.Context, p service.Principal) {
		if !slices.Contains(roles, p.User.Role) {
			fail(c, service.ErrForbidden)
			return
		}
		c.Set("actor", p.User)
		c.Next()
	})
}

// ------------------------------------------------------------------------------
// actor получает пользователя из сессии, проверенной в allow.
func actor(c *gin.Context) identity.User { return c.MustGet("actor").(identity.User) }

// ------------------------------------------------------------------------------
// withID разбирает UUID из пути до передачи запроса обработчику.
func withID(next func(*gin.Context, uuid.UUID)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := uuid.Parse(c.Param("id"))
		if err != nil || id == uuid.Nil {
			problem(c, 400, "Некорректный UUID")
			return
		}
		next(c, id)
	}
}

// ------------------------------------------------------------------------------
// pagination проверяет номер страницы и размер выборки для справочников.
func pagination(c *gin.Context) (int, int, bool) {
	page, errPage := strconv.ParseInt(c.DefaultQuery("page", "1"), 10, 32)
	limit, errLimit := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if errPage != nil || errLimit != nil || page < 1 || limit < 1 || limit > 100 {
		problem(c, 400, "Укажите page от 1 и limit от 1 до 100")
		return 0, 0, false
	}
	return int(page), limit, true
}

// ------------------------------------------------------------------------------
// editProfile возвращает обновлённый профиль без паспортных реквизитов.
func (h handler) editProfile(c *gin.Context) {
	var in service.ProfileEdit
	if !bind(c, &in) {
		return
	}
	u, err := h.auth.EditProfile(c.Request.Context(), actor(c), in)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, u)
}
