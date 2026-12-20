package service

import (
	"context"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/media"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// UploadRepository сохраняет фотографии и ограничивает выборку по владельцу и назначению.
type UploadRepository interface {
	Save(context.Context, media.Upload) error
	Get(context.Context, uuid.UUID, identity.User) (media.Upload, error)
}

// ------------------------------------------------------------------------------
// UploadService управляет вложениями справочников и журнала.
type UploadService struct{ repo UploadRepository }

// ------------------------------------------------------------------------------
// NewUploadService подключает хранилище фотографий.
func NewUploadService(repo UploadRepository) *UploadService { return &UploadService{repo} }

// ------------------------------------------------------------------------------
// Save проверяет назначение, роль и содержимое перед записью.
func (s *UploadService) Save(ctx context.Context, u identity.User, purpose string, data []byte) (string, error) {
	if purpose != "catalog" && purpose != "incident" {
		return "", ErrInvalid
	}
	if u.Role != identity.RoleAdmin && !(u.Role == identity.RoleGuide && purpose == "incident") {
		return "", ErrForbidden
	}
	mime, err := media.PhotoType(data)
	if err != nil {
		return "", err
	}
	id := uuid.New()
	err = s.repo.Save(ctx, media.Upload{ID: id, OwnerID: u.ID, Purpose: purpose, MIME: mime, Data: data})
	return media.UploadPrefix + id.String(), err
}

// ------------------------------------------------------------------------------
// Get запрашивает фотографию в пределах прав текущего пользователя.
func (s *UploadService) Get(ctx context.Context, u identity.User, id uuid.UUID) (media.Upload, error) {
	return s.repo.Get(ctx, id, u)
}
