package repository

import (
	"context"
	"errors"

	"bambam/internal/domain/review"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// ReviewRepository хранит отзывы и вложения в одной транзакции.
type ReviewRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewReviewRepository подключает хранилище отзывов к PostgreSQL.
func NewReviewRepository(db *gorm.DB) *ReviewRepository { return &ReviewRepository{db: db} }

// ------------------------------------------------------------------------------
// reviewRow добавляет к данным домена двоичное содержимое фотографии.
type reviewRow struct {
	review.State
	Photo []byte
}

// ------------------------------------------------------------------------------
// Publish блокирует данные экскурсии и явки до сохранения. Уникальность пары гарантирует БД.
func (r *ReviewRepository) Publish(ctx context.Context, client, trip uuid.UUID, photo []byte, publish func(tour.Status, bool) (review.Review, error)) (review.Review, error) {
	var item review.Review
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var event struct{ Status tour.Status }
		lock := clause.Locking{Strength: "SHARE"}
		err := tx.Table("tours").Select("status").Clauses(lock).Take(&event, "id = ? AND deleted_at IS NULL", trip).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tour.ErrTourNotFound
		}
		if err != nil {
			return err
		}
		var mark struct{ Result string }
		err = tx.Table("attendance").Select("result").Clauses(lock).Take(&mark, "tour_id = ? AND client_id = ?", trip, client).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		item, err = publish(event.Status, mark.Result == "Присутствовал")
		if err != nil {
			return err
		}
		if len(photo) == 0 {
			photo = nil
		}
		err = tx.Table("reviews").Create(&reviewRow{State: item.Snapshot(), Photo: photo}).Error
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return review.ErrDuplicate
		}
		return err
	})
	return item, err
}

// ------------------------------------------------------------------------------
// findReview читает карточку без загрузки фотографии.
func findReview(db *gorm.DB, id uuid.UUID) (review.Review, error) {
	var state review.State
	err := db.Table("reviews").Select("id,tour_id,client_id,rating,text,photo_type,published_at").Take(&state, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return review.Review{}, review.ErrNotFound
	}
	return review.Restore(state), err
}

// ------------------------------------------------------------------------------
// Get возвращает отзыв по UUID.
func (r *ReviewRepository) Get(ctx context.Context, id uuid.UUID) (review.Review, error) {
	return findReview(r.db.WithContext(ctx), id)
}

// ------------------------------------------------------------------------------
// List применяет фильтры маршрута, экскурсии и автора до пагинации.
func (r *ReviewRepository) List(ctx context.Context, f review.Filter, offset, limit int) ([]review.Review, error) {
	q := r.db.WithContext(ctx).Table("reviews").Select("reviews.id,tour_id,client_id,rating,text,photo_type,published_at")
	if f.TourID != nil {
		q = q.Where("tour_id = ?", *f.TourID)
	}
	if f.ClientID != nil {
		q = q.Where("client_id = ?", *f.ClientID)
	}
	if f.RouteID != nil {
		q = q.Joins("JOIN tours ON tours.id = reviews.tour_id").Where("tours.route_id = ?", *f.RouteID)
	}
	var rows []review.State
	if err := q.Order("published_at DESC,reviews.id").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]review.Review, len(rows))
	for i, row := range rows {
		items[i] = review.Restore(row)
	}
	return items, nil
}

// ------------------------------------------------------------------------------
// Eligible исключает экскурсии без подтверждённой явки и с уже опубликованным отзывом.
func (r *ReviewRepository) Eligible(ctx context.Context, client uuid.UUID, offset, limit int) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}
	err := r.db.WithContext(ctx).Table("attendance a").Joins("JOIN tours t ON t.id = a.tour_id").
		Where("a.client_id = ? AND a.result = 'Присутствовал' AND t.status = ? AND t.deleted_at IS NULL", client, tour.Completed).
		Where("NOT EXISTS (SELECT 1 FROM reviews r WHERE r.tour_id = a.tour_id AND r.client_id = a.client_id)").
		Order("t.starts_at DESC,t.id").Offset(offset).Limit(limit).Pluck("a.tour_id", &ids).Error
	return ids, err
}

// ------------------------------------------------------------------------------
// Photo загружает файл только по отдельному запросу.
func (r *ReviewRepository) Photo(ctx context.Context, id uuid.UUID) ([]byte, string, error) {
	var row reviewRow
	err := r.db.WithContext(ctx).Table("reviews").Select("photo,photo_type").Take(&row, "id = ? AND photo IS NOT NULL", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", review.ErrNotFound
	}
	return row.Photo, row.PhotoType, err
}

// ------------------------------------------------------------------------------
// Update сохраняет отредактированные поля без изменения автора и даты публикации.
func (r *ReviewRepository) Update(ctx context.Context, id uuid.UUID, photo *[]byte, edit func(*review.Review) error) (review.Review, error) {
	var item review.Review
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		item, err = findReview(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if err = edit(&item); err != nil {
			return err
		}
		s := item.Snapshot()
		fields := map[string]any{"rating": s.Rating, "text": s.Text, "photo_type": s.PhotoType}
		if photo != nil {
			if len(*photo) == 0 {
				fields["photo"] = nil
			} else {
				fields["photo"] = *photo
			}
		}
		return tx.Table("reviews").Where("id = ?", id).Updates(fields).Error
	})
	return item, err
}

// ------------------------------------------------------------------------------
// Delete проверяет владельца под блокировкой и удаляет отзыв вместе с файлом.
func (r *ReviewRepository) Delete(ctx context.Context, id, client uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		item, err := findReview(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if err = item.CheckAuthor(client); err != nil {
			return err
		}
		return tx.Exec("DELETE FROM reviews WHERE id = ?", id).Error
	})
}
