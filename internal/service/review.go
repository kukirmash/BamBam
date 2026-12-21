package service

import (
	"context"
	"time"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/review"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// ReviewRepository выполняет команды публикации и изменения под блокировкой.
type ReviewRepository interface {
	Publish(context.Context, uuid.UUID, uuid.UUID, []byte, func(tour.Status, bool) (review.Review, error)) (review.Review, error)
	Get(context.Context, uuid.UUID) (review.Review, error)
	List(context.Context, review.Filter, int, int) ([]review.Review, error)
	Eligible(context.Context, uuid.UUID, int, int) ([]uuid.UUID, error)
	Photo(context.Context, uuid.UUID) ([]byte, string, error)
	Update(context.Context, uuid.UUID, *[]byte, func(*review.Review) error) (review.Review, error)
	Delete(context.Context, uuid.UUID, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// ReviewService координирует команды клиента и чтение опубликованных отзывов.
type ReviewService struct{ repo ReviewRepository }

// ------------------------------------------------------------------------------
// NewReviewService подключает хранилище отзывов.
func NewReviewService(repo ReviewRepository) *ReviewService { return &ReviewService{repo: repo} }

// ------------------------------------------------------------------------------
// Create берёт идентификатор автора исключительно из проверенной сессии.
func (s *ReviewService) Create(ctx context.Context, u identity.User, trip uuid.UUID, in review.Changes) (review.Review, error) {
	if u.Role != identity.RoleClient {
		return review.Review{}, ErrForbidden
	}
	if trip == uuid.Nil {
		return review.Review{}, review.ErrInput
	}
	var photo []byte
	if in.Photo != nil {
		photo = *in.Photo
	}
	return s.repo.Publish(ctx, u.ID, trip, photo, func(status tour.Status, present bool) (review.Review, error) {
		return review.Publish(u.ID, trip, status, present, in, time.Now())
	})
}

// ------------------------------------------------------------------------------
// canReadReviews разрешает чтение клиенту и администратору.
func canReadReviews(u identity.User) bool {
	return u.Role == identity.RoleClient || u.Role == identity.RoleAdmin
}

// ------------------------------------------------------------------------------
// Get возвращает опубликованный отзыв.
func (s *ReviewService) Get(ctx context.Context, u identity.User, id uuid.UUID) (review.Review, error) {
	if !canReadReviews(u) {
		return review.Review{}, ErrForbidden
	}
	return s.repo.Get(ctx, id)
}

// ------------------------------------------------------------------------------
// Photo получает содержимое вложения по UUID отзыва.
func (s *ReviewService) Photo(ctx context.Context, u identity.User, id uuid.UUID) ([]byte, string, error) {
	if !canReadReviews(u) {
		return nil, "", ErrForbidden
	}
	return s.repo.Photo(ctx, id)
}

// ------------------------------------------------------------------------------
// List ограничивает выборку текущим клиентом в разделе собственных отзывов.
func (s *ReviewService) List(ctx context.Context, u identity.User, f review.Filter, mine bool, page, limit int) ([]review.Review, error) {
	if !canReadReviews(u) || mine && u.Role != identity.RoleClient {
		return nil, ErrForbidden
	}
	if mine {
		f.ClientID = &u.ID
	}
	return s.repo.List(ctx, f, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Eligible возвращает UUID экскурсий, для которых доступна форма отзыва.
func (s *ReviewService) Eligible(ctx context.Context, u identity.User, page, limit int) ([]uuid.UUID, error) {
	if u.Role != identity.RoleClient {
		return nil, ErrForbidden
	}
	return s.repo.Eligible(ctx, u.ID, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Update проверяет авторство внутри транзакции изменения.
func (s *ReviewService) Update(ctx context.Context, u identity.User, id uuid.UUID, in review.Changes, replace bool) (review.Review, error) {
	if u.Role != identity.RoleClient {
		return review.Review{}, ErrForbidden
	}
	if replace && in.Photo == nil {
		in.Photo = new([]byte)
	}
	return s.repo.Update(ctx, id, in.Photo, func(r *review.Review) error { return r.Edit(u.ID, in, replace) })
}

// ------------------------------------------------------------------------------
// Delete разрешает удаление только владельцу отзыва.
func (s *ReviewService) Delete(ctx context.Context, u identity.User, id uuid.UUID) error {
	if u.Role != identity.RoleClient {
		return ErrForbidden
	}
	return s.repo.Delete(ctx, id, u.ID)
}
