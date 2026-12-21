package repository

import (
	"context"
	"errors"
	"gorm.io/gorm"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/media"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// UploadRepository хранит снимки в PostgreSQL.
type UploadRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewUploadRepository подключает таблицу uploads.
func NewUploadRepository(db *gorm.DB) *UploadRepository { return &UploadRepository{db} }

// ------------------------------------------------------------------------------
// Save записывает содержимое без исходного имени и пути файла.
func (r *UploadRepository) Save(ctx context.Context, p media.Upload) error {
	return r.db.WithContext(ctx).Table("uploads").Create(&p).Error
}

// ------------------------------------------------------------------------------
// Get открывает снимки происшествий администратору, загрузившему гиду и гиду экскурсии.
func (r *UploadRepository) Get(ctx context.Context, id uuid.UUID, u identity.User) (media.Upload, error) {
	q := r.db.WithContext(ctx).Table("uploads").Where("id=?", id)
	switch u.Role {
	case identity.RoleAdmin:
	case identity.RoleGuide:
		q = q.Where(`purpose='catalog' OR owner_id=? OR EXISTS(
 SELECT 1 FROM incidents i JOIN tours t ON t.id=i.tour_id
 WHERE t.guide_id=? AND i.deleted_at IS NULL AND jsonb_exists(i.photos,?))`, u.ID, u.ID, media.UploadPrefix+id.String())
	default:
		q = q.Where("purpose='catalog'")
	}
	var p media.Upload
	err := q.Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = media.ErrMissing
	}
	return p, err
}
