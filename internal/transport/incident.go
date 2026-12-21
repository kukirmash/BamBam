package transport

import (
	"context"
	"errors"
	"net/http"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// IncidentService описывает работу с журналом в пределах полномочий пользователя.
type IncidentService interface {
	Create(context.Context, identity.User, service.IncidentInput) (tour.Incident, error)
	Get(context.Context, identity.User, uuid.UUID) (tour.Incident, error)
	List(context.Context, identity.User, *uuid.UUID, int, int) ([]tour.Incident, error)
	Update(context.Context, identity.User, uuid.UUID, service.IncidentInput, bool) (tour.Incident, error)
	Delete(context.Context, identity.User, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// incidentHandler обрабатывает запросы журнала происшествий.
type incidentHandler struct{ incidents IncidentService }

// ------------------------------------------------------------------------------
// registerIncidents разрешает гиду и администратору работать с журналом, удаление доступно только администратору.
func registerIncidents(api *gin.RouterGroup, auth handler, incidents IncidentService) {
	h := incidentHandler{incidents}
	group := api.Group("/incidents", auth.allow(identity.RoleAdmin, identity.RoleGuide))
	group.POST("", h.create)
	group.GET("", h.list)
	group.GET("/:id", withID(h.get))
	group.PUT("/:id", withID(h.update))
	group.PATCH("/:id", withID(h.update))
	api.DELETE("/incidents/:id", auth.adminOnly(), withID(h.delete))
}

// ------------------------------------------------------------------------------
// incidentView различает автора записи, назначенного гида и автора решения.
func incidentView(i tour.Incident) gin.H {
	s := i.Snapshot()
	out := gin.H{"id": s.ID, "tourId": s.TourID, "guideId": s.GuideID, "reportedBy": s.ReportedBy, "occurredAt": s.OccurredAt, "description": s.Description, "photos": s.Photos, "decision": nil, "adminId": nil}
	if s.Decision != "" {
		out["decision"] = s.Decision
		out["adminId"] = s.AdminID
	}
	return out
}

// ------------------------------------------------------------------------------
// incidentError преобразует ошибки доступа, проверки полей и повторного решения.
func incidentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, tour.ErrNotAssigned):
		fail(c, service.ErrForbidden)
	case errors.Is(err, tour.ErrTourNotFound), errors.Is(err, tour.ErrIncidentNotFound):
		problem(c, 404, err.Error())
	case errors.Is(err, tour.ErrAlreadyDecided):
		problem(c, 409, err.Error())
	case errors.Is(err, tour.ErrInvalidDecision), errors.Is(err, tour.ErrInvalidIncident):
		problem(c, 422, err.Error())
	default:
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// create регистрирует событие от имени текущего пользователя.
func (h incidentHandler) create(c *gin.Context) {
	var in service.IncidentInput
	if !bind(c, &in) {
		return
	}
	item, err := h.incidents.Create(c.Request.Context(), actor(c), in)
	if err != nil {
		incidentError(c, err)
		return
	}
	c.Header("Location", c.Request.URL.Path+"/"+item.Snapshot().ID.String())
	c.JSON(201, incidentView(item))
}

// ------------------------------------------------------------------------------
// get возвращает доступное пользователю событие.
func (h incidentHandler) get(c *gin.Context, id uuid.UUID) {
	item, err := h.incidents.Get(c.Request.Context(), actor(c), id)
	if err != nil {
		incidentError(c, err)
		return
	}
	c.JSON(200, incidentView(item))
}

// ------------------------------------------------------------------------------
// list выдаёт страницу журнала с необязательным фильтром по UUID экскурсии.
func (h incidentHandler) list(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	var tourID *uuid.UUID
	if raw, set := c.GetQuery("tourId"); set {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			problem(c, 400, "Некорректный UUID экскурсии")
			return
		}
		tourID = &id
	}
	items, err := h.incidents.List(c.Request.Context(), actor(c), tourID, page, limit)
	if err != nil {
		incidentError(c, err)
		return
	}
	out := make([]gin.H, len(items))
	for i, item := range items {
		out[i] = incidentView(item)
	}
	c.JSON(200, out)
}

// ------------------------------------------------------------------------------
// update корректирует сообщение или фиксирует решение администратора.
func (h incidentHandler) update(c *gin.Context, id uuid.UUID) {
	var in service.IncidentInput
	if !bind(c, &in) {
		return
	}
	item, err := h.incidents.Update(c.Request.Context(), actor(c), id, in, c.Request.Method == http.MethodPut)
	if err != nil {
		incidentError(c, err)
		return
	}
	c.JSON(200, incidentView(item))
}

// ------------------------------------------------------------------------------
// delete исключает происшествие из журнала.
func (h incidentHandler) delete(c *gin.Context, id uuid.UUID) {
	if err := h.incidents.Delete(c.Request.Context(), actor(c), id); err != nil {
		incidentError(c, err)
		return
	}
	c.Status(204)
}
