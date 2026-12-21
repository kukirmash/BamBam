package transport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/review"
	"bambam/internal/domain/tour"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// ReviewService задаёт доступные обработчикам операции с отзывами.
type ReviewService interface {
	Create(context.Context, identity.User, uuid.UUID, review.Changes) (review.Review, error)
	Get(context.Context, identity.User, uuid.UUID) (review.Review, error)
	Photo(context.Context, identity.User, uuid.UUID) ([]byte, string, error)
	List(context.Context, identity.User, review.Filter, bool, int, int) ([]review.Review, error)
	Eligible(context.Context, identity.User, int, int) ([]uuid.UUID, error)
	Update(context.Context, identity.User, uuid.UUID, review.Changes, bool) (review.Review, error)
	Delete(context.Context, identity.User, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// reviewHandler связывает операции с отзывами и HTTP.
type reviewHandler struct{ reviews ReviewService }

// ------------------------------------------------------------------------------
// registerReviews открывает публикацию и изменение только клиентам.
func registerReviews(api *gin.RouterGroup, auth handler, reviews ReviewService) {
	h := reviewHandler{reviews}
	read := api.Group("/reviews", auth.allow(identity.RoleClient, identity.RoleAdmin))
	read.GET("", h.list)
	read.GET("/:id", withID(h.get))
	read.GET("/:id/photo", withID(h.photo))
	client := api.Group("/reviews", auth.allow(identity.RoleClient))
	client.GET("/eligible", h.eligible)
	client.POST("", h.create)
	client.PUT("/:id", withID(h.update))
	client.PATCH("/:id", withID(h.update))
	client.DELETE("/:id", withID(h.delete))
}

// ------------------------------------------------------------------------------
// reviewError объясняет отказ в публикации и не раскрывает внутренние ошибки.
func reviewError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, review.ErrAuthor):
		fail(c, service.ErrForbidden)
	case errors.Is(err, review.ErrNotFound), errors.Is(err, tour.ErrTourNotFound):
		problem(c, 404, err.Error())
	case errors.Is(err, review.ErrDuplicate), errors.Is(err, review.ErrStatus), errors.Is(err, review.ErrAbsent):
		problem(c, 409, err.Error())
	case errors.Is(err, review.ErrSize):
		problem(c, 413, err.Error())
	case errors.Is(err, review.ErrFormat), errors.Is(err, review.ErrRating), errors.Is(err, review.ErrInput):
		problem(c, 422, err.Error())
	default:
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// reviewInput принимает только поля, которые клиент вправе передать.
type reviewInput struct {
	TourID      *uuid.UUID      `json:"tourId"`
	Rating      json.RawMessage `json:"rating"`
	Text        *string         `json:"text"`
	RemovePhoto bool            `json:"removePhoto"`
}

// ------------------------------------------------------------------------------
// parseReviewForm читает единственный файл и проверяет названия полей формы.
func parseReviewForm(req *http.Request, in *reviewInput) (*[]byte, error) {
	if err := req.ParseMultipartForm(review.MaxPhotoSize); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			return nil, review.ErrSize
		}
		return nil, review.ErrFormat
	}
	form := req.MultipartForm
	defer form.RemoveAll()
	for key, v := range form.Value {
		if len(v) != 1 {
			return nil, review.ErrInput
		}
		switch key {
		case "tourId":
			id, err := uuid.Parse(v[0])
			if err != nil {
				return nil, review.ErrInput
			}
			in.TourID = &id
		case "rating":
			in.Rating = []byte(v[0])
		case "text":
			in.Text = &v[0]
		case "removePhoto":
			flag, err := strconv.ParseBool(v[0])
			if err != nil {
				return nil, review.ErrInput
			}
			in.RemovePhoto = flag
		default:
			return nil, review.ErrInput
		}
	}
	if len(form.File) == 0 {
		return nil, nil
	}
	if len(form.File) != 1 || len(form.File["photo"]) != 1 || in.RemovePhoto {
		return nil, review.ErrFormat
	}
	header := form.File["photo"][0]
	if header.Size > review.MaxPhotoSize {
		return nil, review.ErrSize
	}
	file, err := header.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, review.ErrFormat
	}
	return &data, nil
}

// ------------------------------------------------------------------------------
// readReview объединяет JSON и multipart в одну команду изменения.
func readReview(c *gin.Context) (uuid.UUID, review.Changes, bool) {
	var in reviewInput
	var changes review.Changes
	var trip uuid.UUID
	if c.ContentType() == "multipart/form-data" {
		photo, err := parseReviewForm(c.Request, &in)
		if err != nil {
			reviewError(c, err)
			return trip, changes, false
		}
		changes.Photo = photo
	} else if !bind(c, &in) {
		return trip, changes, false
	}
	if in.TourID != nil {
		if c.Request.Method != http.MethodPost {
			problem(c, 422, "Нельзя изменить экскурсию отзыва")
			return trip, changes, false
		}
		trip = *in.TourID
	}
	if in.Rating != nil {
		var rating int
		if err := json.Unmarshal(in.Rating, &rating); err != nil {
			reviewError(c, review.ErrRating)
			return trip, changes, false
		}
		changes.Rating = &rating
	}
	changes.Text = in.Text
	if in.RemovePhoto {
		changes.Photo = new([]byte)
	}
	return trip, changes, true
}

// ------------------------------------------------------------------------------
// reviewView возвращает адрес фотографии вместо её содержимого.
func reviewView(item review.Review) gin.H {
	s := item.Snapshot()
	out := gin.H{"id": s.ID, "tourId": s.TourID, "clientId": s.ClientID, "rating": s.Rating, "text": s.Text, "photo": nil, "publishedAt": s.PublishedAt}
	if s.PhotoType != "" {
		out["photo"] = "/api/v1/reviews/" + s.ID.String() + "/photo"
	}
	return out
}

// ------------------------------------------------------------------------------
// create подтверждает публикацию карточкой и заголовком Location.
func (h reviewHandler) create(c *gin.Context) {
	trip, in, ok := readReview(c)
	if !ok {
		return
	}
	item, err := h.reviews.Create(c.Request.Context(), actor(c), trip, in)
	if err != nil {
		reviewError(c, err)
		return
	}
	c.Header("Location", c.Request.URL.Path+"/"+item.Snapshot().ID.String())
	c.JSON(201, reviewView(item))
}

// ------------------------------------------------------------------------------
// get возвращает опубликованный отзыв.
func (h reviewHandler) get(c *gin.Context, id uuid.UUID) {
	item, err := h.reviews.Get(c.Request.Context(), actor(c), id)
	if err != nil {
		reviewError(c, err)
		return
	}
	c.JSON(200, reviewView(item))
}

// ------------------------------------------------------------------------------
// photo выдаёт вложение с типом, установленным при проверке файла.
func (h reviewHandler) photo(c *gin.Context, id uuid.UUID) {
	data, kind, err := h.reviews.Photo(c.Request.Context(), actor(c), id)
	if err != nil {
		reviewError(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, kind, data)
}

// ------------------------------------------------------------------------------
// eligible возвращает страницу UUID экскурсий для формы публикации.
func (h reviewHandler) eligible(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	ids, err := h.reviews.Eligible(c.Request.Context(), actor(c), page, limit)
	if err != nil {
		reviewError(c, err)
		return
	}
	c.JSON(200, ids)
}

// ------------------------------------------------------------------------------
// list поддерживает выборки по экскурсии, маршруту и текущему автору.
func (h reviewHandler) list(c *gin.Context) {
	page, limit, ok := pagination(c)
	if !ok {
		return
	}
	var f review.Filter
	for key, dst := range map[string]**uuid.UUID{"tourId": &f.TourID, "routeId": &f.RouteID} {
		if raw, set := c.GetQuery(key); set {
			id, err := uuid.Parse(raw)
			if err != nil || id == uuid.Nil {
				problem(c, 400, "Некорректный UUID в "+key)
				return
			}
			*dst = &id
		}
	}
	mine, err := strconv.ParseBool(c.DefaultQuery("mine", "false"))
	if err != nil {
		problem(c, 400, "Укажите mine=true или mine=false")
		return
	}
	items, err := h.reviews.List(c.Request.Context(), actor(c), f, mine, page, limit)
	if err != nil {
		reviewError(c, err)
		return
	}
	out := make([]gin.H, len(items))
	for i, item := range items {
		out[i] = reviewView(item)
	}
	c.JSON(200, out)
}

// ------------------------------------------------------------------------------
// update заменяет отзыв целиком либо редактирует переданные поля.
func (h reviewHandler) update(c *gin.Context, id uuid.UUID) {
	_, in, ok := readReview(c)
	if !ok {
		return
	}
	item, err := h.reviews.Update(c.Request.Context(), actor(c), id, in, c.Request.Method == http.MethodPut)
	if err != nil {
		reviewError(c, err)
		return
	}
	c.JSON(200, reviewView(item))
}

// ------------------------------------------------------------------------------
// delete подтверждает удаление отзыва автором.
func (h reviewHandler) delete(c *gin.Context, id uuid.UUID) {
	if err := h.reviews.Delete(c.Request.Context(), actor(c), id); err != nil {
		reviewError(c, err)
		return
	}
	c.Status(204)
}
