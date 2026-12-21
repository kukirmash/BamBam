package catalog

import (
	"errors"
	"math"
	"strings"

	"bambam/internal/domain/media"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// Ошибки справочника точек и маршрутов.
var (
	ErrNotFound     = errors.New("catalog entry not found")
	ErrInvalidPoint = errors.New("invalid point")
)

// ------------------------------------------------------------------------------
// Point описывает место посещения независимо от порядка остановок в маршруте.
type Point struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
	Photos      []string  `json:"photos"`
	Cover       *string   `json:"cover"`
}

// ------------------------------------------------------------------------------
// PointInUse перечисляет маршруты и экскурсии, из-за которых нельзя удалить точку.
type PointInUse struct {
	RouteIDs []uuid.UUID
	TourIDs  []uuid.UUID
}

// ------------------------------------------------------------------------------
// Error описывает причину отказа в удалении точки.
func (e *PointInUse) Error() string {
	if len(e.TourIDs) > 0 {
		return "Точка используется как место сбора на экскурсии"
	}
	return "Точка используется в маршрутах"
}

// ------------------------------------------------------------------------------
// Validate нормализует название и проверяет координаты и галерею точки.
func (p *Point) Validate() error {
	p.Name = strings.TrimSpace(p.Name)
	if p.ID == uuid.Nil || p.Name == "" || math.IsNaN(p.Latitude) || math.IsNaN(p.Longitude) || p.Latitude < -90 || p.Latitude > 90 || p.Longitude < -180 || p.Longitude > 180 {
		return ErrInvalidPoint
	}
	if !media.ValidGallery(p.Photos, p.Cover) {
		return ErrInvalidPoint
	}
	return nil
}
