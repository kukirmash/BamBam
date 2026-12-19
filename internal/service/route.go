package service

import (
	"context"

	"slices"

	"bambam/internal/domain/catalog"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// RouteRepository описывает операции с маршрутом и его остановками в одной транзакции.
type RouteRepository interface {
	Create(context.Context, *catalog.Route) error
	List(ctx context.Context, offset, limit int) ([]catalog.Route, error)
	Get(context.Context, uuid.UUID) (catalog.Route, error)
	Update(context.Context, uuid.UUID, func(*catalog.Route) error) (catalog.Route, error)
	Delete(context.Context, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// RouteService проверяет карточки маршрутов и порядок посещения точек.
type RouteService struct{ repo RouteRepository }

// ------------------------------------------------------------------------------
// NewRouteService связывает сервис маршрутов с хранилищем.
func NewRouteService(repo RouteRepository) *RouteService { return &RouteService{repo: repo} }

// ------------------------------------------------------------------------------
// RouteInput позволяет изменять отдельные поля и заменять список остановок целиком.
type RouteInput struct {
	Name        *string               `json:"name"`
	Format      *catalog.RouteFormat  `json:"format"`
	Description *string               `json:"description"`
	Photos      *[]string             `json:"photos"`
	Cover       CoverInput            `json:"cover"`
	Points      *[]catalog.RoutePoint `json:"points"`
}

// ------------------------------------------------------------------------------
// apply проверяет итоговое состояние маршрута после полной или частичной замены.
func (in RouteInput) apply(r *catalog.Route, replace bool) error {
	if replace {
		*r = catalog.Route{ID: r.ID, Photos: []string{}}
	} else if in == (RouteInput{}) {
		return catalog.RouteError("Укажите хотя бы одно изменение")
	}
	if in.Name != nil {
		r.Name = *in.Name
	}
	if in.Format != nil {
		r.Format = *in.Format
	}
	if in.Description != nil {
		r.Description = *in.Description
	}
	if in.Photos != nil {
		r.Photos = *in.Photos
	}
	if in.Cover.Set {
		r.Cover = in.Cover.URL
	}
	if in.Points != nil {
		r.Points = slices.Clone(*in.Points)
	}
	return r.Validate()
}

// ------------------------------------------------------------------------------
// Create присваивает маршруту UUID и сохраняет его вместе с остановками.
func (s *RouteService) Create(ctx context.Context, in RouteInput) (catalog.Route, error) {
	r := catalog.Route{ID: uuid.New()}
	if err := in.apply(&r, true); err != nil {
		return catalog.Route{}, err
	}
	err := s.repo.Create(ctx, &r)
	return r, err
}

// ------------------------------------------------------------------------------
// List возвращает страницу маршрутов, доступных для планирования.
func (s *RouteService) List(ctx context.Context, page, limit int) ([]catalog.Route, error) {
	return s.repo.List(ctx, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Get возвращает карточку маршрута с остановками в порядке посещения.
func (s *RouteService) Get(ctx context.Context, id uuid.UUID) (catalog.Route, error) {
	return s.repo.Get(ctx, id)
}

// ------------------------------------------------------------------------------
// Update проверяет изменения на актуальной версии маршрута.
func (s *RouteService) Update(ctx context.Context, id uuid.UUID, in RouteInput, replace bool) (catalog.Route, error) {
	return s.repo.Update(ctx, id, func(r *catalog.Route) error { return in.apply(r, replace) })
}

// ------------------------------------------------------------------------------
// Delete исключает маршрут из доступных для планирования.
func (s *RouteService) Delete(ctx context.Context, id uuid.UUID) error { return s.repo.Delete(ctx, id) }
