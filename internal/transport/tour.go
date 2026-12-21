package transport

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TourService описывает операции администратора с расписанием.
type TourService interface {
	Preview(context.Context, identity.User, uuid.UUID, service.TourInput) (tour.Plan, error)
	Approve(context.Context, identity.User, uuid.UUID, bool) error
	Create(context.Context, identity.User, service.TourInput) (tour.Tour, error)
	Get(context.Context, identity.User, uuid.UUID) (tour.Tour, error)
	List(context.Context, identity.User, tour.Filter, int, int) ([]tour.Tour, error)
	Update(context.Context, identity.User, uuid.UUID, service.TourInput, bool) (tour.Tour, error)
	ChangeStatus(context.Context, identity.User, uuid.UUID, service.StatusInput) error
	Delete(context.Context, identity.User, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// tourHandler связывает справочник экскурсий с HTTP.
type tourHandler struct{ tours TourService }

// ------------------------------------------------------------------------------
// registerTours разрешает гиду только отдельную команду смены статуса.
func registerTours(api *gin.RouterGroup, auth handler, tours TourService) {
	h := tourHandler{tours}
	group := api.Group("/tours", auth.adminOnly())
	group.POST("", h.create)
	group.POST("/preview", h.preview)
	group.GET("", h.list)
	group.GET("/:id", withID(h.get))
	group.PUT("/:id", withID(h.update))
	group.PATCH("/:id", withID(h.update))
	api.PATCH("/tours/:id/status", auth.allow(identity.RoleAdmin, identity.RoleGuide), withID(h.status))
	api.POST("/tours/:id/approval", auth.allow(identity.RoleGuide, identity.RoleDriver), withID(h.approve))
	group.DELETE("/:id", withID(h.delete))
}

// ------------------------------------------------------------------------------
// tourError различает ошибки ввода, прав и конфликты расписания.
func tourError(c *gin.Context, err error) {
	var conflict booking.Conflict
	var invalid tour.Invalid
	var shortage *tour.Shortage
	switch {
	case errors.As(err, &conflict):
		problem(c, 409, err.Error())
	case errors.Is(err, tour.ErrNotAssigned):
		fail(c, service.ErrForbidden)
	case errors.Is(err, tour.ErrTourNotFound):
		problem(c, 404, err.Error())
	case errors.As(err, &invalid):
		problem(c, 422, err.Error())
	case errors.As(err, &shortage), errors.Is(err, tour.ErrTransition), errors.Is(err, tour.ErrNotPlanned), errors.Is(err, tour.ErrRunning):
		problem(c, 409, err.Error())
	default:
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// create регистрирует экскурсию и возвращает адрес карточки.
func (h tourHandler) create(c *gin.Context) {
	var in service.TourInput
	if !bind(c, &in) {
		return
	}
	b, err := h.tours.Create(c.Request.Context(), actor(c), in)
	if err != nil {
		tourError(c, err)
		return
	}
	c.Header("Location", c.Request.URL.Path+"/"+b.Snapshot().ID.String())
	c.JSON(201, b.Snapshot())
}

// ------------------------------------------------------------------------------
// get возвращает экскурсию по UUID.
func (h tourHandler) get(c *gin.Context, id uuid.UUID) {
	b, err := h.tours.Get(c.Request.Context(), actor(c), id)
	if err != nil {
		tourError(c, err)
		return
	}
	c.JSON(200, b.Snapshot())
}

// ------------------------------------------------------------------------------
// list возвращает страницу справочника экскурсий.
func (h tourHandler) list(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	f, ok := tourFilter(c)
	if !ok {
		return
	}
	items, err := h.tours.List(c.Request.Context(), actor(c), f, page, limit)
	if err != nil {
		tourError(c, err)
		return
	}
	out := make([]tour.State, len(items))
	for i, b := range items {
		out[i] = b.Snapshot()
	}
	c.JSON(200, out)
}

// ------------------------------------------------------------------------------
// update изменяет план экскурсии.
func (h tourHandler) update(c *gin.Context, id uuid.UUID) {
	var in service.TourInput
	if !bind(c, &in) {
		return
	}
	b, err := h.tours.Update(c.Request.Context(), actor(c), id, in, c.Request.Method == http.MethodPut)
	if err != nil {
		tourError(c, err)
		return
	}
	c.JSON(200, b.Snapshot())
}

// ------------------------------------------------------------------------------
// delete архивирует экскурсию с сохранением журнала.
func (h tourHandler) delete(c *gin.Context, id uuid.UUID) {
	if err := h.tours.Delete(c.Request.Context(), actor(c), id); err != nil {
		tourError(c, err)
		return
	}
	c.Status(204)
}

// ------------------------------------------------------------------------------
// status меняет состояние без выдачи гиду полной карточки экскурсии.
func (h tourHandler) status(c *gin.Context, id uuid.UUID) {
	var in service.StatusInput
	if !bind(c, &in) {
		return
	}
	if err := h.tours.ChangeStatus(c.Request.Context(), actor(c), id, in); err != nil {
		tourError(c, err)
		return
	}
	c.Status(204)
}

// ------------------------------------------------------------------------------
// tourFilter проверяет UUID, статус и полуоткрытый интервал начала экскурсий.
func tourFilter(c *gin.Context) (tour.Filter, bool) {
	f := tour.Filter{Status: tour.Status(c.Query("status"))}
	switch f.Status {
	case "", tour.Planned, tour.Running, tour.Completed, tour.Interrupted, tour.Cancelled:
	default:
		problem(c, 400, "Неизвестный статус")
		return f, false
	}
	for key, dst := range map[string]**uuid.UUID{"guideId": &f.GuideID, "driverId": &f.DriverID, "routeId": &f.RouteID, "busId": &f.BusID} {
		if raw, ok := c.GetQuery(key); ok {
			id, err := uuid.Parse(raw)
			if err != nil || id == uuid.Nil {
				problem(c, 400, "Некорректный UUID в "+key)
				return f, false
			}
			*dst = &id
		}
	}
	for key, dst := range map[string]**time.Time{"from": &f.From, "to": &f.To} {
		if raw, ok := c.GetQuery(key); ok {
			at, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				problem(c, 400, "Ожидается RFC3339 в "+key)
				return f, false
			}
			*dst = &at
		}
	}
	if f.From != nil && f.To != nil && !f.From.Before(*f.To) {
		problem(c, 400, "to должно быть позже from")
		return f, false
	}
	return f, true
}

// ------------------------------------------------------------------------------
// approve принимает согласие или отказ текущего исполнителя.
func (h tourHandler) approve(c *gin.Context, id uuid.UUID) {
	var in struct {
		Accept *bool `json:"accept" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	if err := h.tours.Approve(c.Request.Context(), actor(c), id, *in.Accept); err != nil {
		tourError(c, err)
		return
	}
	c.Status(204)
}

// ------------------------------------------------------------------------------
// preview принимает необязательный идентификатор редактируемой экскурсии.
func (h tourHandler) preview(c *gin.Context) {
	var in struct {
		service.TourInput
		TourID uuid.UUID `json:"tourId"`
	}
	if !bind(c, &in) {
		return
	}
	p, err := h.tours.Preview(c.Request.Context(), actor(c), in.TourID, in.TourInput)
	if err != nil {
		tourError(c, err)
		return
	}
	c.JSON(200, p)
}
