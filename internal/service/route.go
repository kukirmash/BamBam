package service

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"bambam/internal/model"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// RouteRepository описывает операции с маршрутом и его остановками в одной транзакции.
type RouteRepository interface {
	Create(context.Context, *model.Route) error
	List(ctx context.Context, offset, limit int) ([]model.Route, error)
	Get(context.Context, uuid.UUID) (model.Route, error)
	Update(context.Context, uuid.UUID, func(*model.Route) error) (model.Route, error)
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
	Name        *string            `json:"name"`
	Format      *model.RouteFormat `json:"format"`
	Description *string            `json:"description"`

	Photos *[]string           `json:"photos"`
	Cover  CoverInput          `json:"cover"`
	Points *[]model.RoutePoint `json:"points"`
}

// ------------------------------------------------------------------------------
// RouteError содержит причину отклонения данных маршрута.
type RouteError string

// ------------------------------------------------------------------------------
// Error возвращает безопасное для клиента описание ошибки.
func (e RouteError) Error() string { return string(e) }

// ------------------------------------------------------------------------------
// apply проверяет итоговое состояние маршрута после полной или частичной замены.
func (in RouteInput) apply(r *model.Route, replace bool) error {
	if replace {
		*r = model.Route{ID: r.ID, Photos: []string{}}
	} else if in == (RouteInput{}) {
		return RouteError("Укажите хотя бы одно изменение")
	}
	if in.Name != nil {
		r.Name = strings.TrimSpace(*in.Name)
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
	if r.Name == "" {
		return RouteError("Укажите название маршрута")
	}
	if r.Format != model.RouteWalking && r.Format != model.RouteBus {
		return RouteError("Выберите формат WALKING или BUS")
	}
	if !validGallery(r.Photos, r.Cover) {
		return RouteError("Проверьте ссылки на фотографии и выберите обложку из галереи")
	}
	if len(r.Points) == 0 {
		return RouteError("Добавьте хотя бы одну точку маршрута")
	}
	slices.SortFunc(r.Points, func(a, b model.RoutePoint) int { return cmp.Compare(a.Position, b.Position) })
	for i := range r.Points {
		stop := &r.Points[i]
		if stop.PointID == uuid.Nil || stop.Position < 1 {
			return RouteError("Для каждой остановки укажите UUID точки и положительный номер")
		}
		if i > 0 && r.Points[i-1].Position == stop.Position {
			return RouteError(fmt.Sprintf("Повторяется номер остановки %d", stop.Position))
		}
		stop.RouteID = r.ID
	}
	return nil
}

// ------------------------------------------------------------------------------
// Create присваивает маршруту UUID и сохраняет его вместе с остановками.
func (s *RouteService) Create(ctx context.Context, in RouteInput) (model.Route, error) {
	r := model.Route{ID: uuid.New()}
	if err := in.apply(&r, true); err != nil {
		return model.Route{}, err
	}
	err := s.repo.Create(ctx, &r)
	return r, err
}

// ------------------------------------------------------------------------------
// List возвращает страницу маршрутов, доступных для планирования.
func (s *RouteService) List(ctx context.Context, page, limit int) ([]model.Route, error) {
	return s.repo.List(ctx, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Get возвращает карточку маршрута с остановками в порядке посещения.
func (s *RouteService) Get(ctx context.Context, id uuid.UUID) (model.Route, error) {
	return s.repo.Get(ctx, id)
}

// ------------------------------------------------------------------------------
// Update проверяет изменения на актуальной версии маршрута.
func (s *RouteService) Update(ctx context.Context, id uuid.UUID, in RouteInput, replace bool) (model.Route, error) {
	return s.repo.Update(ctx, id, func(r *model.Route) error { return in.apply(r, replace) })
}

// ------------------------------------------------------------------------------
// Delete исключает маршрут из доступных для планирования.
func (s *RouteService) Delete(ctx context.Context, id uuid.UUID) error { return s.repo.Delete(ctx, id) }
