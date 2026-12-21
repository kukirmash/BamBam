package transport

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strconv"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	qrcode "github.com/skip2/go-qrcode"
)

// ------------------------------------------------------------------------------
// BookingService связывает HTTP с прикладными сценариями договора и билета.
type BookingService interface {
	ContractDocument(context.Context, identity.User, int64) (booking.Contract, booking.Departure, error)
	Departure(context.Context, identity.User, uuid.UUID) (booking.Departure, error)
	Assignment(context.Context, identity.User, uuid.UUID) (booking.Assignment, error)
	Remind(context.Context, identity.User, uuid.UUID) (int64, error)
	MarkAllRead(context.Context, identity.User) error
	UnreadCount(context.Context, identity.User) (int64, error)
	Departures(context.Context, identity.User, int, int) ([]booking.Departure, error)
	MarkRead(context.Context, identity.User, string) error
	Notices(context.Context, identity.User, int, int) ([]booking.Notice, error)
	Catalog(context.Context, identity.User, booking.Search, int, int) (booking.Catalog, error)
	Assignments(context.Context, identity.User, *time.Time, *time.Time, int, int) ([]booking.Assignment, error)
	Reserve(context.Context, identity.User, uuid.UUID) (booking.Contract, error)
	Get(context.Context, identity.User, int64) (booking.Contract, error)
	List(context.Context, identity.User, *uuid.UUID, int, int) ([]booking.Contract, error)
	Execute(context.Context, identity.User, int64, service.ContractCommand) (booking.Contract, error)
	Requests(context.Context, int, int) ([]booking.Request, error)
	Issues(context.Context, identity.User, int, int) ([]booking.Request, error)
	Result(context.Context, uuid.UUID, booking.Result) error
	Group(context.Context, identity.User, uuid.UUID, string) ([]tour.Participant, error)
	CheckIn(context.Context, identity.User, uuid.UUID, string, bool) error
	Report(context.Context, identity.User, uuid.UUID) (tour.Report, error)
}

// ------------------------------------------------------------------------------
// bookingHandler обслуживает личный кабинет, группу и защищённый обмен с банком.
type bookingHandler struct {
	bookings BookingService
	tours    TourService
}

// ------------------------------------------------------------------------------
// registerBookings назначает права на конкретные команды, включая отдельный доступ банка.
func registerBookings(api *gin.RouterGroup, auth handler, s Services) {
	h := bookingHandler{s.Bookings, s.Tours}
	client := auth.allow(identity.RoleClient)
	guide := auth.allow(identity.RoleGuide)
	inbox := auth.allow(identity.RoleClient, identity.RoleGuide, identity.RoleDriver, identity.RoleAdmin)
	api.GET("/notifications", inbox, h.notices)
	api.PATCH("/notifications/read-all", inbox, h.markAllRead)
	api.POST("/tours/:id/reminders", auth.adminOnly(), withID(h.remind))
	api.GET("/departures/:id", client, withID(h.departure))
	api.GET("/assignments/:id", auth.allow(identity.RoleGuide, identity.RoleDriver), withID(h.assignment))
	api.PATCH("/notifications/:id/read", inbox, h.markRead)
	api.GET("/catalog", client, h.catalog)
	api.GET("/departures", client, h.departures)
	api.GET("/assignments", auth.allow(identity.RoleGuide, identity.RoleDriver), h.assignments)
	read := api.Group("/contracts", auth.allow(identity.RoleAdmin, identity.RoleClient))
	read.GET("", h.list)
	read.GET("/:id", h.contractDocument(false))
	read.GET("/:id/pdf", h.contractDocument(true))
	for _, doc := range []string{"invoice", "ticket", "ticket/qr", "payments", "receipt", "refunds"} {
		read.GET("/:id/"+doc, h.document(doc))
	}
	api.POST("/contracts", client, h.reserve)
	api.PATCH("/contracts/:id", client, h.command("revise"))
	for _, cmd := range []string{"revise", "payments", "cancel"} {
		api.POST("/contracts/:id/"+cmd, client, h.command(cmd))
	}
	api.POST("/contracts/:id/refunds/retry", auth.adminOnly(), h.command("retry"))
	api.GET("/bank/issues", auth.adminOnly(), h.issues)
	bank := api.Group("/bank/requests", bankAuth(s.BankKey))
	bank.GET("", h.requests)
	bank.POST("/:id/result", withID(h.result))
	api.GET("/tours/:id/group", auth.allow(identity.RoleAdmin, identity.RoleGuide), withID(h.group))
	api.POST("/tours/:id/check-in", guide, withID(h.checkIn))
	api.POST("/tours/:id/report", guide, withID(h.submit))
	api.GET("/tours/:id/report", auth.allow(identity.RoleGuide, identity.RoleAdmin), withID(h.report))
}

// ------------------------------------------------------------------------------
// bankAuth запрещает обмен при отсутствии настроенного отдельного ключа адаптера.
func bankAuth(key string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(key) < 32 {
			problem(c, 503, "Банковский адаптер не настроен")
			return
		}
		if subtle.ConstantTimeCompare([]byte(c.GetHeader("X-Bank-Key")), []byte(key)) != 1 {
			problem(c, 401, "Неверный ключ банка")
			return
		}
		c.Next()
	}
}

// ------------------------------------------------------------------------------
// bookingError преобразует ошибки договора в Problem Details.
func bookingError(c *gin.Context, err error) {
	var conflict booking.Conflict
	switch {
	case errors.Is(err, booking.ErrMissing):
		problem(c, 404, err.Error())
	case errors.Is(err, booking.ErrForbidden):
		fail(c, service.ErrForbidden)
	case errors.Is(err, booking.ErrProfile), errors.Is(err, booking.ErrInput):
		problem(c, 422, err.Error())
	case errors.As(err, &conflict):
		problem(c, 409, err.Error())
	default:
		tourError(c, err)
	}
}

// ------------------------------------------------------------------------------
// contractNumber разбирает целочисленный номер договора по актуальной UML.
func contractNumber(c *gin.Context) (int64, bool) {
	n, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || n <= 0 {
		problem(c, 400, "Некорректный номер договора")
		return 0, false
	}
	return n, true
}

// ------------------------------------------------------------------------------
// contractView вычисляет оставшееся время без изменения подписанных данных.
type contractView struct {
	booking.Contract
	SecondsLeft int64 `json:"secondsLeft"`
}

// ------------------------------------------------------------------------------
// viewContract показывает срок начала оплаты только до завершения резерва.
func viewContract(item booking.Contract) contractView {
	var left int64
	if item.Status == booking.Reserved || item.Status == booking.Awaiting {
		left = max(0, int64(time.Until(item.ExpiresAt).Seconds()))
	}
	return contractView{item, left}
}

// ------------------------------------------------------------------------------
// reserve оформляет проект договора для клиента текущей сессии.
func (h bookingHandler) reserve(c *gin.Context) {
	var in struct {
		TourID uuid.UUID `json:"tourId"`
	}
	if !bind(c, &in) {
		return
	}
	item, err := h.bookings.Reserve(c.Request.Context(), actor(c), in.TourID)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.Header("Location", fmt.Sprintf("%s/%d", c.Request.URL.Path, item.Number))
	c.JSON(201, viewContract(item))
}

// ------------------------------------------------------------------------------
// list возвращает страницу договоров с необязательным фильтром экскурсии.
func (h bookingHandler) list(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	var trip *uuid.UUID
	if raw, set := c.GetQuery("tourId"); set {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			problem(c, 400, "Некорректный tourId")
			return
		}
		trip = &id
	}
	items, err := h.bookings.List(c.Request.Context(), actor(c), trip, page, limit)
	if err != nil {
		bookingError(c, err)
		return
	}
	out := make([]contractView, len(items))
	for i, item := range items {
		out[i] = viewContract(item)
	}
	c.JSON(200, out)
}

// ------------------------------------------------------------------------------
// command определяет действие по маршруту и исключает подмену команды через JSON.
func (h bookingHandler) command(action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		n, ok := contractNumber(c)
		if !ok {
			return
		}
		var in service.ContractCommand
		if !bind(c, &in) {
			return
		}
		in.Action = action
		item, err := h.bookings.Execute(c.Request.Context(), actor(c), n, in)
		if err != nil {
			bookingError(c, err)
			return
		}
		c.JSON(200, viewContract(item))
	}
}

// ------------------------------------------------------------------------------
// document выдаёт существующий документ без повторной генерации реквизитов.
func (h bookingHandler) document(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		n, ok := contractNumber(c)
		if !ok {
			return
		}
		item, err := h.bookings.Get(c.Request.Context(), actor(c), n)
		if err != nil {
			bookingError(c, err)
			return
		}
		switch kind {
		case "invoice":
			if item.Invoice != nil {
				c.JSON(200, item.Invoice)
				return
			}
		case "ticket":
			if item.Ticket != nil {
				c.JSON(200, item.Ticket)
				return
			}
		case "ticket/qr":
			if item.Ticket != nil && item.Ticket.Status == booking.Active {
				data, err := qrcode.Encode(item.Ticket.QRCode.String(), qrcode.Medium, 256)
				if err != nil {
					fail(c, err)
					return
				}
				c.Data(200, "image/png", data)
				return
			}
		case "payments":
			c.JSON(200, item.Payments)
			return
		case "receipt":
			for _, p := range item.Payments {
				if p.Receipt != nil {
					c.JSON(200, p.Receipt)
					return
				}
			}
		case "refunds":
			rows := []booking.Refund{}
			for _, p := range item.Payments {
				rows = append(rows, p.Refunds...)
			}
			c.JSON(200, rows)
			return
		}
		bookingError(c, booking.ErrMissing)
	}
}

// ------------------------------------------------------------------------------
// requests отдаёт запросы адаптеру для отправки или проверки по исходному UUID.
func (h bookingHandler) requests(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	rows, err := h.bookings.Requests(c.Request.Context(), page, limit)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, rows)
}

// ------------------------------------------------------------------------------
// issues возвращает список операций, требующих проверки администратором.
func (h bookingHandler) issues(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	rows, err := h.bookings.Issues(c.Request.Context(), actor(c), page, limit)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, rows)
}

// ------------------------------------------------------------------------------
// result принимает подтверждение или отказ по ранее созданной операции.
func (h bookingHandler) result(c *gin.Context, id uuid.UUID) {
	var in booking.Result
	if !bind(c, &in) {
		return
	}
	if err := h.bookings.Result(identity.WithActor(c.Request.Context(), "bank"), id, in); err != nil {
		bookingError(c, err)
		return
	}
	c.Status(204)
}

// ------------------------------------------------------------------------------
// group отдаёт ведомость явки администратору и назначенному гиду.
func (h bookingHandler) group(c *gin.Context, id uuid.UUID) {
	rows, err := h.bookings.Group(c.Request.Context(), actor(c), id, c.Query("q"))
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, rows)
}

// ------------------------------------------------------------------------------
// checkIn регистрирует предъявление билета по номеру или содержимому QR.
func (h bookingHandler) checkIn(c *gin.Context, id uuid.UUID) {
	var in struct {
		Ticket            string `json:"ticket"`
		IdentityConfirmed bool   `json:"identityConfirmed"`
	}
	if !bind(c, &in) {
		return
	}
	if err := h.bookings.CheckIn(c.Request.Context(), actor(c), id, in.Ticket, in.IdentityConfirmed); err != nil {
		bookingError(c, err)
		return
	}
	c.Status(204)
}

// ------------------------------------------------------------------------------
// submit принимает отчёт через тот же переход состояния, что и завершение экскурсии.
func (h bookingHandler) submit(c *gin.Context, id uuid.UUID) {
	var in service.StatusInput
	if !bind(c, &in) {
		return
	}
	if in.Status != tour.Completed && in.Status != tour.Interrupted {
		problem(c, 422, "Выберите итог Проведена или Прервана")
		return
	}
	if err := h.tours.ChangeStatus(c.Request.Context(), actor(c), id, in); err != nil {
		bookingError(c, err)
		return
	}
	h.report(c, id)
}

// ------------------------------------------------------------------------------
// report открывает итог экскурсии назначенному гиду и администратору.
func (h bookingHandler) report(c *gin.Context, id uuid.UUID) {
	item, err := h.bookings.Report(c.Request.Context(), actor(c), id)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, item)
}

// ------------------------------------------------------------------------------
// catalog возвращает свободные места и число подходящих экскурсий.
func (h bookingHandler) catalog(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	var f booking.Search
	if err := c.ShouldBindQuery(&f); err != nil {
		problem(c, 400, "Проверьте фильтры каталога")
		return
	}
	result, err := h.bookings.Catalog(c.Request.Context(), actor(c), f, page, limit)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, result)
}

// ------------------------------------------------------------------------------
// assignments показывает задания сотрудника и ведомость начислений.
func (h bookingHandler) assignments(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	var f booking.Search
	if err := c.ShouldBindQuery(&f); err != nil {
		problem(c, 400, "Проверьте период")
		return
	}
	rows, err := h.bookings.Assignments(c.Request.Context(), actor(c), f.From, f.To, page, limit)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, rows)
}

// ------------------------------------------------------------------------------
// notices отдаёт страницу сообщений текущего пользователя.
func (h bookingHandler) notices(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	var params struct {
		Summary bool `form:"summary"`
	}
	if err := c.ShouldBindQuery(&params); err != nil {
		problem(c, 400, "Проверьте параметр summary")
		return
	}
	items, err := h.bookings.Notices(c.Request.Context(), actor(c), page, limit)
	if err != nil {
		bookingError(c, err)
		return
	}
	count, err := h.bookings.UnreadCount(c.Request.Context(), actor(c))
	if err != nil {
		bookingError(c, err)
		return
	}
	c.Header("X-Unread-Count", strconv.FormatInt(count, 10))
	if params.Summary {
		c.JSON(200, gin.H{"items": items, "unreadCount": count})
		return
	}
	c.JSON(200, items)
}

// ------------------------------------------------------------------------------
// markRead подтверждает просмотр уведомления в кабинете.
func (h bookingHandler) markRead(c *gin.Context) {
	if err := h.bookings.MarkRead(c.Request.Context(), actor(c), c.Param("id")); err != nil {
		bookingError(c, err)
		return
	}
	c.Status(204)
}

// ------------------------------------------------------------------------------
// departures возвращает страницу карточек для договоров и отзывов.
func (h bookingHandler) departures(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	items, err := h.bookings.Departures(c.Request.Context(), actor(c), page, limit)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, items)
}

// ------------------------------------------------------------------------------
// markAllRead подтверждает просмотр всех доступных сообщений.
func (h bookingHandler) markAllRead(c *gin.Context) {
	if err := h.bookings.MarkAllRead(c.Request.Context(), actor(c)); err != nil {
		bookingError(c, err)
		return
	}
	c.Status(204)
}

// ------------------------------------------------------------------------------
// remind сообщает число новых уведомлений, исключая повторы.
func (h bookingHandler) remind(c *gin.Context, id uuid.UUID) {
	n, err := h.bookings.Remind(c.Request.Context(), actor(c), id)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, gin.H{"sent": n})
}

// ------------------------------------------------------------------------------
// departure отдаёт доступную клиенту карточку без административных данных.
func (h bookingHandler) departure(c *gin.Context, id uuid.UUID) {
	item, err := h.bookings.Departure(c.Request.Context(), actor(c), id)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, item)
}

// ------------------------------------------------------------------------------
// assignment возвращает задание сотрудника по идентификатору экскурсии.
func (h bookingHandler) assignment(c *gin.Context, id uuid.UUID) {
	item, err := h.bookings.Assignment(c.Request.Context(), actor(c), id)
	if err != nil {
		bookingError(c, err)
		return
	}
	c.JSON(200, item)
}
