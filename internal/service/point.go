package service

import (
	"context"
	"encoding/json"

	"bambam/internal/domain/catalog"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// PointRepository определяет операции хранения справочника точек.
type PointRepository interface {
	Create(context.Context, *catalog.Point) error
	List(ctx context.Context, offset, limit int) ([]catalog.Point, error)
	Get(context.Context, uuid.UUID) (catalog.Point, error)
	Update(context.Context, uuid.UUID, func(*catalog.Point) error) (catalog.Point, error)
	Delete(context.Context, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// PointService проверяет данные точек и управляет их изменениями.
type PointService struct{ repo PointRepository }

// ------------------------------------------------------------------------------
// NewPointService передаёт сервису хранилище точек.
func NewPointService(repo PointRepository) *PointService { return &PointService{repo: repo} }

// ------------------------------------------------------------------------------
// CoverInput отличает явное снятие обложки через null от отсутствия поля в PATCH.
type CoverInput struct {
	Set bool
	URL *string
}

// ------------------------------------------------------------------------------
// UnmarshalJSON отмечает, что клиент передал поле cover.
func (v *CoverInput) UnmarshalJSON(data []byte) error {
	v.Set = true
	return json.Unmarshal(data, &v.URL)
}

// ------------------------------------------------------------------------------
// PointInput позволяет передать нулевые координаты и изменить отдельные поля точки.
type PointInput struct {
	Name        *string    `json:"name"`
	Description *string    `json:"description"`
	Latitude    *float64   `json:"latitude"`
	Longitude   *float64   `json:"longitude"`
	Photos      *[]string  `json:"photos"`
	Cover       CoverInput `json:"cover"`
}

// ------------------------------------------------------------------------------
// apply проверяет итоговую карточку, в том числе принадлежность обложки галерее.
func (in PointInput) apply(p *catalog.Point, replace bool) error {
	if replace {
		if in.Name == nil || in.Latitude == nil || in.Longitude == nil {
			return catalog.ErrInvalidPoint
		}
		*p = catalog.Point{ID: p.ID, Photos: []string{}}
	} else if in.Name == nil && in.Description == nil && in.Latitude == nil && in.Longitude == nil && in.Photos == nil && !in.Cover.Set {
		return catalog.ErrInvalidPoint
	}
	if in.Name != nil {
		p.Name = *in.Name
	}
	if in.Description != nil {
		p.Description = *in.Description
	}
	if in.Latitude != nil {
		p.Latitude = *in.Latitude
	}
	if in.Longitude != nil {
		p.Longitude = *in.Longitude
	}
	if in.Photos != nil {
		p.Photos = *in.Photos
	}
	if in.Cover.Set {
		p.Cover = in.Cover.URL
	}
	return p.Validate()
}

// ------------------------------------------------------------------------------
// Create присваивает точке уникальный код и сохраняет проверенную карточку.
func (s *PointService) Create(ctx context.Context, in PointInput) (catalog.Point, error) {
	p := catalog.Point{ID: uuid.New()}
	if err := in.apply(&p, true); err != nil {
		return catalog.Point{}, err
	}
	err := s.repo.Create(ctx, &p)
	return p, err
}

// ------------------------------------------------------------------------------
// List переводит номер страницы в смещение для запроса к хранилищу.
func (s *PointService) List(ctx context.Context, page, limit int) ([]catalog.Point, error) {
	return s.repo.List(ctx, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Get возвращает точку по её коду.
func (s *PointService) Get(ctx context.Context, id uuid.UUID) (catalog.Point, error) {
	return s.repo.Get(ctx, id)
}

// ------------------------------------------------------------------------------
// Update заменяет карточку целиком при PUT или меняет переданные поля при PATCH.
func (s *PointService) Update(ctx context.Context, id uuid.UUID, in PointInput, replace bool) (catalog.Point, error) {
	return s.repo.Update(ctx, id, func(p *catalog.Point) error { return in.apply(p, replace) })
}

// ------------------------------------------------------------------------------
// Delete удаляет точку, если она не входит ни в один маршрут.
func (s *PointService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.Delete(ctx, id)
}
