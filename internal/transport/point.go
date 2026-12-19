package transport

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"bambam/internal/model"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// PointService описывает операции справочника, доступные через HTTP.
type PointService interface {
	Create(context.Context, service.PointInput) (model.Point, error)
	List(ctx context.Context, page, limit int) ([]model.Point, error)
	Get(context.Context, uuid.UUID) (model.Point, error)
	Update(context.Context, uuid.UUID, service.PointInput, bool) (model.Point, error)
	Delete(context.Context, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// pointHandler принимает запросы на управление точками.
type pointHandler struct {
	points PointService
}

// ------------------------------------------------------------------------------
// registerPoints проверяет сессию и роль администратора до чтения данных запроса.
func registerPoints(api *gin.RouterGroup, auth handler, points PointService) {
	h := pointHandler{points}
	group := api.Group("/points", auth.adminOnly())
	group.POST("", h.create)
	group.GET("", h.list)
	group.GET("/:id", withPointID(h.get))
	group.PUT("/:id", withPointID(h.update))
	group.PATCH("/:id", withPointID(h.update))
	group.DELETE("/:id", withPointID(h.delete))
}

// ------------------------------------------------------------------------------
// withPointID разбирает UUID из пути до передачи запроса обработчику.
func withPointID(next func(*gin.Context, uuid.UUID)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := uuid.Parse(c.Param("id"))
		if err != nil || id == uuid.Nil {
			problem(c, 400, "Некорректный UUID точки")
			return
		}
		next(c, id)
	}
}

// ------------------------------------------------------------------------------
// pointError сообщает об ошибках карточки и перечисляет маршруты, мешающие удалению.
func pointError(c *gin.Context, err error) {
	var used *model.PointInUse
	switch {
	case errors.Is(err, service.ErrInvalidPoint):
		problem(c, 422, "Проверьте название, координаты, ссылки на фотографии и принадлежность обложки галерее")
	case errors.Is(err, model.ErrNotFound):
		problem(c, 404, "Точка не найдена")
	case errors.As(err, &used):
		c.Header("Content-Type", "application/problem+json")
		c.AbortWithStatusJSON(409, gin.H{"type": "about:blank", "status": 409, "title": http.StatusText(409), "detail": used.Error(), "instance": c.Request.URL.Path, "routeIds": used.RouteIDs})
	default:
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// create создаёт точку и указывает адрес новой карточки в заголовке Location.
func (h pointHandler) create(c *gin.Context) {
	var in service.PointInput
	if !bind(c, &in) {
		return
	}
	p, err := h.points.Create(c.Request.Context(), in)
	if err != nil {
		pointError(c, err)
		return
	}
	c.Header("Location", c.Request.URL.Path+"/"+p.ID.String())
	c.JSON(201, p)
}

// ------------------------------------------------------------------------------
// list проверяет параметры страницы и возвращает массив точек.
func (h pointHandler) list(c *gin.Context) {
	page, errPage := strconv.ParseInt(c.DefaultQuery("page", "1"), 10, 32)
	limit, errLimit := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if errPage != nil || errLimit != nil || page < 1 || limit < 1 || limit > 100 {
		problem(c, 400, "Укажите page от 1 и limit от 1 до 100")
		return
	}
	points, err := h.points.List(c.Request.Context(), int(page), limit)
	if err != nil {
		pointError(c, err)
		return
	}
	c.JSON(200, points)
}

// ------------------------------------------------------------------------------
// get возвращает карточку выбранной точки.
func (h pointHandler) get(c *gin.Context, id uuid.UUID) {
	p, err := h.points.Get(c.Request.Context(), id)
	if err != nil {
		pointError(c, err)
		return
	}
	c.JSON(200, p)
}

// ------------------------------------------------------------------------------
// update передаёт сервису данные и способ обновления карточки.
func (h pointHandler) update(c *gin.Context, id uuid.UUID) {
	var in service.PointInput
	if !bind(c, &in) {
		return
	}
	p, err := h.points.Update(c.Request.Context(), id, in, c.Request.Method == http.MethodPut)
	if err != nil {
		pointError(c, err)
		return
	}
	c.JSON(200, p)
}

// ------------------------------------------------------------------------------
// delete возвращает пустой ответ после успешного удаления.
func (h pointHandler) delete(c *gin.Context, id uuid.UUID) {
	if err := h.points.Delete(c.Request.Context(), id); err != nil {
		pointError(c, err)
		return
	}
	c.Status(204)
}
