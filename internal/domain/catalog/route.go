package catalog

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"bambam/internal/domain/media"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// RouteFormat определяет состав ресурсов, необходимых для экскурсии.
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
	RouteID  uuid.UUID `json:"-"`
	Position int32     `json:"position"`
	PointID  uuid.UUID `json:"pointId"`
}

// ------------------------------------------------------------------------------
// Route объединяет описание экскурсии, галерею и упорядоченные остановки.
type Route struct {
	ID          uuid.UUID    `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Format      RouteFormat  `json:"format"`
	Photos      []string     `json:"photos"`
	Cover       *string      `json:"cover"`
	Points      []RoutePoint `json:"points"`
}

// ------------------------------------------------------------------------------
// ErrUnknownPoint означает, что одна из остановок отсутствует в справочнике.
var ErrUnknownPoint = errors.New("Точка маршрута отсутствует в справочнике")

// ------------------------------------------------------------------------------
// RouteError содержит причину отклонения данных маршрута.
type RouteError string

// ------------------------------------------------------------------------------
// Error возвращает безопасное для клиента описание ошибки.
func (e RouteError) Error() string { return string(e) }

// ------------------------------------------------------------------------------
// Validate проверяет маршрут и устанавливает порядок остановок внутри агрегата.
func (r *Route) Validate() error {
	if r.ID == uuid.Nil {
		return RouteError("Отсутствует UUID маршрута")
	}
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" {
		return RouteError("Укажите название маршрута")
	}
	if r.Format != RouteWalking && r.Format != RouteBus {
		return RouteError("Выберите формат WALKING или BUS")
	}
	if !media.ValidGallery(r.Photos, r.Cover) {
		return RouteError("Проверьте ссылки на фотографии и выберите обложку из галереи")
	}
	if len(r.Points) == 0 {
		return RouteError("Добавьте хотя бы одну точку маршрута")
	}
	slices.SortFunc(r.Points, func(a, b RoutePoint) int { return cmp.Compare(a.Position, b.Position) })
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
