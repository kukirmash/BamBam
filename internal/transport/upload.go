package transport

import (
	"context"
	"errors"
	"io"
	"net/http"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/media"
	"bambam/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// UploadService связывает HTTP с хранилищем снимков.
type UploadService interface {
	Save(context.Context, identity.User, string, []byte) (string, error)
	Get(context.Context, identity.User, uuid.UUID) (media.Upload, error)
}

// ------------------------------------------------------------------------------
// uploadHandler обслуживает загрузку и чтение фотографий.
type uploadHandler struct{ uploads UploadService }

// ------------------------------------------------------------------------------
// save принимает один файл и возвращает ссылку для галереи.
func (h uploadHandler) save(c *gin.Context) {
	err := c.Request.ParseMultipartForm(media.MaxPhotoSize)
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		problem(c, 413, media.ErrSize.Error())
		return
	}
	if err != nil {
		problem(c, 400, media.ErrFormat.Error())
		return
	}
	form := c.Request.MultipartForm
	defer form.RemoveAll()
	if len(form.File) != 1 || len(form.File["photo"]) != 1 {
		problem(c, 400, media.ErrFormat.Error())
		return
	}
	file, err := form.File["photo"][0].Open()
	if err != nil {
		fail(c, err)
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		fail(c, err)
		return
	}
	url, err := h.uploads.Save(c.Request.Context(), actor(c), c.PostForm("purpose"), data)
	switch err {
	case nil:
		c.Header("Location", url)
		c.JSON(201, gin.H{"url": url})
	case service.ErrInvalid:
		problem(c, 400, "Укажите purpose (catalog или incident)")
	case media.ErrSize:
		problem(c, 413, err.Error())
	case media.ErrFormat:
		problem(c, 422, err.Error())
	default:
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// get возвращает байты с проверенным типом изображения.
func (h uploadHandler) get(c *gin.Context, id uuid.UUID) {
	p, err := h.uploads.Get(c.Request.Context(), actor(c), id)
	if errors.Is(err, media.ErrMissing) {
		problem(c, 404, err.Error())
		return
	}
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(200, p.MIME, p.Data)
}
