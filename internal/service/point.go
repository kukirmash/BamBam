package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"

	"bambam/internal/model"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// PointRepository определяет операции хранения справочника точек.
type PointRepository interface {
	Create(context.Context, *model.Point) error
	List(ctx context.Context, offset, limit int) ([]model.Point, error)
	Get(context.Context, uuid.UUID) (model.Point, error)
	Update(context.Context, uuid.UUID, func(*model.Point) error) (model.Point, error)
	Delete(context.Context, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// PointService проверяет данные точек и управляет их изменениями.
type PointService struct{ repo PointRepository }

// ------------------------------------------------------------------------------
// NewPointService передаёт сервису хранилище точек.
func NewPointService(repo PointRepository) *PointService { return &PointService{repo: repo} }

// ------------------------------------------------------------------------------
// ErrInvalidPoint обозначает нарушение правил заполнения карточки точки.
var ErrInvalidPoint = errors.New("invalid point")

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
func (in PointInput) apply(p *model.Point, replace bool) error {
	if replace {
		if in.Name == nil || in.Latitude == nil || in.Longitude == nil {
			return ErrInvalidPoint
		}
		*p = model.Point{ID: p.ID, Photos: []string{}}
	} else if in.Name == nil && in.Description == nil && in.Latitude == nil && in.Longitude == nil && in.Photos == nil && !in.Cover.Set {
		return ErrInvalidPoint
	}
	if in.Name != nil {
		p.Name = strings.TrimSpace(*in.Name)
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
	if p.Name == "" || p.Latitude < -90 || p.Latitude > 90 || p.Longitude < -180 || p.Longitude > 180 {
		return ErrInvalidPoint
	}
	if !validGallery(p.Photos, p.Cover) {
		return ErrInvalidPoint
	}
	return nil
}

// ------------------------------------------------------------------------------
// validGallery проверяет адреса фотографий и принадлежность обложки галерее.
func validGallery(photos []string, cover *string) bool {
	for _, photo := range photos {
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
// Create присваивает точке уникальный код и сохраняет проверенную карточку.
func (s *PointService) Create(ctx context.Context, in PointInput) (model.Point, error) {
	p := model.Point{ID: uuid.New()}
	if err := in.apply(&p, true); err != nil {
		return model.Point{}, err
	}
	err := s.repo.Create(ctx, &p)
	return p, err
}

// ------------------------------------------------------------------------------
// List переводит номер страницы в смещение для запроса к хранилищу.
func (s *PointService) List(ctx context.Context, page, limit int) ([]model.Point, error) {
	return s.repo.List(ctx, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Get возвращает точку по её коду.
func (s *PointService) Get(ctx context.Context, id uuid.UUID) (model.Point, error) {
	return s.repo.Get(ctx, id)
}

// ------------------------------------------------------------------------------
// Update заменяет карточку целиком при PUT или меняет переданные поля при PATCH.
func (s *PointService) Update(ctx context.Context, id uuid.UUID, in PointInput, replace bool) (model.Point, error) {
	return s.repo.Update(ctx, id, func(p *model.Point) error { return in.apply(p, replace) })
}

// ------------------------------------------------------------------------------
// Delete удаляет точку, если она не входит ни в один маршрут.
func (s *PointService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.Delete(ctx, id)
}
