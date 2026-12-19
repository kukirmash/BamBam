package transport

import (
	"context"
	"errors"
	"net/http"

	"bambam/internal/domain/fleet"
	"bambam/internal/domain/identity"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// BusService описывает операции администратора с автопарком.
type BusService interface {
	Create(context.Context, identity.User, service.BusInput) (fleet.Bus, error)
	Get(context.Context, identity.User, uuid.UUID) (fleet.Bus, error)
	List(context.Context, identity.User, int, int) ([]fleet.Bus, error)
	Update(context.Context, identity.User, uuid.UUID, service.BusInput, bool) (fleet.Bus, error)
	Delete(context.Context, identity.User, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// busHandler связывает справочник автобусов с HTTP.
type busHandler struct{ buses BusService }

// ------------------------------------------------------------------------------
// registerBuses закрывает весь справочник для всех ролей, кроме администратора.
func registerBuses(api *gin.RouterGroup, auth handler, buses BusService) {
	h := busHandler{buses}
	group := api.Group("/buses", auth.adminOnly())
	group.POST("", h.create)
	group.GET("", h.list)
	group.GET("/:id", withID(h.get))
	group.PUT("/:id", withID(h.update))
	group.PATCH("/:id", withID(h.update))
	group.DELETE("/:id", withID(h.delete))
}

// ------------------------------------------------------------------------------
// busView формирует публичную карточку автобуса.
func busView(b fleet.Bus) gin.H {
	return gin.H{"id": b.ID(), "plate": b.Plate(), "capacity": b.Capacity(), "available": b.Available()}
}

// ------------------------------------------------------------------------------
// busError возвращает ошибки данных и перечень конфликтующих назначений.
func busError(c *gin.Context, err error) {
	var used *fleet.BusInUse
	switch {
	case errors.Is(err, fleet.ErrBusNotFound):
		problem(c, 404, err.Error())
	case errors.Is(err, fleet.ErrDuplicatePlate):
		problem(c, 409, err.Error())
	case errors.As(err, &used):
		c.Header("Content-Type", "application/problem+json")
		c.AbortWithStatusJSON(409, gin.H{"type": "about:blank", "title": "Conflict", "status": 409, "detail": used.Error(), "instance": c.Request.URL.Path, "tourIds": used.TourIDs})
	case errors.Is(err, fleet.ErrInvalidBus), errors.Is(err, fleet.ErrInvalidCapacity), errors.Is(err, fleet.ErrInvalidPlate):
		problem(c, 422, err.Error())
	default:
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// create регистрирует автобус и возвращает адрес карточки.
func (h busHandler) create(c *gin.Context) {
	var in service.BusInput
	if !bind(c, &in) {
		return
	}
	b, err := h.buses.Create(c.Request.Context(), actor(c), in)
	if err != nil {
		busError(c, err)
		return
	}
	c.Header("Location", c.Request.URL.Path+"/"+b.ID().String())
	c.JSON(201, busView(b))
}

// ------------------------------------------------------------------------------
// get возвращает автобус по UUID.
func (h busHandler) get(c *gin.Context, id uuid.UUID) {
	b, err := h.buses.Get(c.Request.Context(), actor(c), id)
	if err != nil {
		busError(c, err)
		return
	}
	c.JSON(200, busView(b))
}

// ------------------------------------------------------------------------------
// list возвращает страницу справочника автобусов.
func (h busHandler) list(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	items, err := h.buses.List(c.Request.Context(), actor(c), page, limit)
	if err != nil {
		busError(c, err)
		return
	}
	out := make([]gin.H, len(items))
	for i, b := range items {
		out[i] = busView(b)
	}
	c.JSON(200, out)
}

// ------------------------------------------------------------------------------
// update изменяет характеристики и доступность автобуса.
func (h busHandler) update(c *gin.Context, id uuid.UUID) {
	var in service.BusInput
	if !bind(c, &in) {
		return
	}
	b, err := h.buses.Update(c.Request.Context(), actor(c), id, in, c.Request.Method == http.MethodPut)
	if err != nil {
		busError(c, err)
		return
	}
	c.JSON(200, busView(b))
}

// ------------------------------------------------------------------------------
// delete архивирует автобус без действующих назначений.
func (h busHandler) delete(c *gin.Context, id uuid.UUID) {
	if err := h.buses.Delete(c.Request.Context(), actor(c), id); err != nil {
		busError(c, err)
		return
	}
	c.Status(204)
}
