package media

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

// ------------------------------------------------------------------------------
// ValidGallery проверяет адреса фотографий и принадлежность обложки галерее.
func ValidGallery(photos []string, cover *string) bool {
	for _, photo := range photos {
		if raw, ok := strings.CutPrefix(photo, UploadPrefix); ok {
			id, err := uuid.Parse(raw)
			if err != nil || id == uuid.Nil || raw != id.String() {
				return false
			}
			continue
		}
		u, err := url.Parse(photo)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(photo, " \t\r\n") {
			return false
		}
	}
	if cover != nil && !slices.Contains(photos, *cover) {
		return false
	}
	return true
}

// ------------------------------------------------------------------------------
// Ограничения для снимков и адреса хранилища.
const (
	UploadPrefix = "/api/v1/uploads/"
	MaxPhotoSize = 12_582_912
)

// ------------------------------------------------------------------------------
// Ошибки чтения и проверки фотографии.
var (
	ErrMissing = errors.New("фотография не найдена")
	ErrFormat  = errors.New("приложите одну фотографию JPEG, PNG или WebP")
	ErrSize    = errors.New("размер фотографии превышает 12 582 912 байт")
)

// ------------------------------------------------------------------------------
// PhotoType определяет тип снимка по данным, независимо от имени файла.
func PhotoType(data []byte) (string, error) {
	if len(data) > MaxPhotoSize {
		return "", ErrSize
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || (format != "jpeg" && format != "png" && format != "webp") {
		return "", ErrFormat
	}
	return "image/" + format, nil
}

// ------------------------------------------------------------------------------
// Upload хранит снимок с владельцем и областью использования.
type Upload struct {
	ID      uuid.UUID
	OwnerID uuid.UUID
	Purpose string
	MIME    string
	Data    []byte
}
