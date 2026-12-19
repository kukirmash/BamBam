package transport

import (
	"context"
	"errors"
	"net/http"

	"bambam/internal/model"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// RouteService описывает доступные через HTTP операции с маршрутами.
type RouteService interface {
	Create(context.Context, service.RouteInput) (model.Route, error)
	List(ctx context.Context, page, limit int) ([]model.Route, error)
	Get(context.Context, uuid.UUID) (model.Route, error)
	Update(context.Context, uuid.UUID, service.RouteInput, bool) (model.Route, error)
	Delete(context.Context, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// routeHandler обрабатывает запросы справочника маршрутов.
type routeHandler struct{ routes RouteService }

// ------------------------------------------------------------------------------
// registerRoutes ограничивает все операции справочника ролью администратора.
func registerRoutes(api *gin.RouterGroup, auth handler, routes RouteService) {
	h := routeHandler{routes: routes}
	group := api.Group("/routes", auth.adminOnly())
	group.POST("", h.create)
	group.GET("", h.list)
	group.GET("/:id", withID(h.get))
	group.PUT("/:id", withID(h.update))
	group.PATCH("/:id", withID(h.update))
	group.DELETE("/:id", withID(h.delete))
}

// ------------------------------------------------------------------------------
// routeError возвращает причину отказа, включая номер повторяющейся остановки.
func routeError(c *gin.Context, err error) {
	var invalid service.RouteError
	switch {
	case errors.As(err, &invalid):
		problem(c, 422, invalid.Error())
	case errors.Is(err, model.ErrUnknownPoint):
		problem(c, 422, model.ErrUnknownPoint.Error())
	case errors.Is(err, model.ErrNotFound):
		problem(c, 404, "Маршрут не найден")
	default:
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// create возвращает созданную карточку и её адрес.
func (h routeHandler) create(c *gin.Context) {
	var in service.RouteInput
	if !bind(c, &in) {
		return
	}
	route, err := h.routes.Create(c.Request.Context(), in)
	if err != nil {
		routeError(c, err)
		return
	}
	c.Header("Location", c.Request.URL.Path+"/"+route.ID.String())
	c.JSON(201, route)
}

// ------------------------------------------------------------------------------
// list выдаёт страницу маршрутов, доступных для планирования.
func (h routeHandler) list(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	routes, err := h.routes.List(c.Request.Context(), page, limit)
	if err != nil {
		routeError(c, err)
		return
	}
	c.JSON(200, routes)
}

// ------------------------------------------------------------------------------
// get возвращает маршрут с упорядоченными остановками.
func (h routeHandler) get(c *gin.Context, id uuid.UUID) {
	route, err := h.routes.Get(c.Request.Context(), id)
	if err != nil {
		routeError(c, err)
		return
	}
	c.JSON(200, route)
}

// ------------------------------------------------------------------------------
// update передаёт сервису полную карточку или выбранные поля маршрута.
func (h routeHandler) update(c *gin.Context, id uuid.UUID) {
	var in service.RouteInput
	if !bind(c, &in) {
		return
	}
	route, err := h.routes.Update(c.Request.Context(), id, in, c.Request.Method == http.MethodPut)
	if err != nil {
		routeError(c, err)
		return
	}
	c.JSON(200, route)
}

// ------------------------------------------------------------------------------
// delete исключает маршрут из справочника и возвращает пустой ответ.
func (h routeHandler) delete(c *gin.Context, id uuid.UUID) {
	if err := h.routes.Delete(c.Request.Context(), id); err != nil {
		routeError(c, err)
		return
	}
	c.Status(204)
}
