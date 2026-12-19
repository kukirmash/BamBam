package model

import "github.com/google/uuid"

// ------------------------------------------------------------------------------
// Point описывает место посещения независимо от порядка остановок в маршруте.
type Point struct {
	ID          uuid.UUID `json:"id" gorm:"type:uuid;primaryKey"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
	Photos      []string  `json:"photos" gorm:"type:jsonb;serializer:json"`
	Cover       *string   `json:"cover"`
}

// ------------------------------------------------------------------------------
// PointInUse перечисляет маршруты, из-за которых нельзя удалить точку.
type PointInUse struct {
	RouteIDs []uuid.UUID
}

// ------------------------------------------------------------------------------
// Error описывает причину отказа в удалении точки.
func (e *PointInUse) Error() string {
	return "Точка используется в маршрутах"
}
