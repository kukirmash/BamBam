package model

import (
	"errors"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// RouteFormat определяет состав ресурсов, необходимых для выезда.
type RouteFormat string

// ------------------------------------------------------------------------------
// Форматы экскурсий из правила БП-02.
const (
	RouteWalking RouteFormat = "WALKING"
	RouteBus     RouteFormat = "BUS"
)

// ------------------------------------------------------------------------------
// RoutePoint задаёт место существующей точки в порядке посещения маршрута.
type RoutePoint struct {
	RouteID  uuid.UUID `json:"-" gorm:"type:uuid;primaryKey"`
	Position int32     `json:"position" gorm:"primaryKey;autoIncrement:false"`
	PointID  uuid.UUID `json:"pointId" gorm:"type:uuid"`
}

// ------------------------------------------------------------------------------
// Route объединяет описание экскурсии, галерею и упорядоченные остановки.
type Route struct {
	ID          uuid.UUID   `json:"id" gorm:"type:uuid;primaryKey"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Format      RouteFormat `json:"format"`

	Photos []string     `json:"photos" gorm:"type:jsonb;serializer:json"`
	Cover  *string      `json:"cover"`
	Points []RoutePoint `json:"points" gorm:"foreignKey:RouteID"`
}

// ------------------------------------------------------------------------------
// ErrUnknownPoint означает, что одна из остановок отсутствует в справочнике.
var ErrUnknownPoint = errors.New("Точка маршрута отсутствует в справочнике")
