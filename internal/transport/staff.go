package transport

import (
	"errors"
	"strconv"

	"bambam/internal/domain/identity"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// staffError передаёт администратору UUID конфликтующих назначений.
func staffError(c *gin.Context, err error) {
	var busy *identity.StaffBusy
	switch {
	case errors.Is(err, identity.ErrNotFound):
		problem(c, 404, "Сотрудник не найден")
	case errors.As(err, &busy):
		c.AbortWithStatusJSON(409, gin.H{"status": 409, "detail": err.Error(), "tourIds": busy.TourIDs})
	default:
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// staffList возвращает страницу справочника.
func (h handler) staffList(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	rows, err := h.auth.Staff(c.Request.Context(), actor(c), nil, page, limit)
	if err != nil {
		staffError(c, err)
		return
	}
	c.JSON(200, rows)
}

// ------------------------------------------------------------------------------
// staffItem обрабатывает запросы одной карточки.
func (h handler) staffItem(c *gin.Context, id uuid.UUID) {
	if c.Request.Method == "GET" {
		rows, err := h.auth.Staff(c.Request.Context(), actor(c), &id, 1, 1)
		if err != nil {
			staffError(c, err)
			return
		}
		c.JSON(200, rows[0])
		return
	}
	var in service.StaffEdit
	if c.Request.Method != "DELETE" && !bind(c, &in) {
		return
	}
	row, err := h.auth.EditStaff(c.Request.Context(), actor(c), id, in, c.Request.Method)
	if err != nil {
		staffError(c, err)
		return
	}
	if c.Request.Method == "DELETE" {
		c.Status(204)
		return
	}
	c.JSON(200, row)
}

// ------------------------------------------------------------------------------
// history фильтрует историю назначений, документов и состояний.
func (h handler) history(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	f := identity.HistoryFilter{Kind: c.Query("kind"), ObjectID: c.Query("objectId")}
	for key, target := range map[string]**uuid.UUID{"tourId": &f.TourID, "resourceId": &f.ResourceID} {
		if raw, set := c.GetQuery(key); set {
			id, err := uuid.Parse(raw)
			if err != nil {
				problem(c, 400, "Некорректный "+key)
				return
			}
			*target = &id
		}
	}
	if raw, set := c.GetQuery("contractNumber"); set {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n <= 0 {
			problem(c, 400, "Некорректный номер")
			return
		}
		f.Number = n
	}
	items, err := h.auth.History(c.Request.Context(), actor(c), f, page, limit)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(200, items)
}
