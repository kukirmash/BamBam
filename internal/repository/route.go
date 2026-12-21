package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"bambam/internal/domain/catalog"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// routeRow задаёт отображение доменной модели на столбцы PostgreSQL.
type routeRow struct {
	ID          uuid.UUID
	Name        string
	Description string
	Format      catalog.RouteFormat
	Photos      []string `gorm:"type:jsonb;serializer:json"`
	Cover       *string
	Points      []catalog.RoutePoint `gorm:"foreignKey:RouteID"`
}

// ------------------------------------------------------------------------------
// TableName возвращает имя таблицы справочника.
func (routeRow) TableName() string { return "routes" }

// ------------------------------------------------------------------------------
// RouteRepository хранит маршруты, порядок остановок и предыдущие версии.
type RouteRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewRouteRepository подключает справочник маршрутов к PostgreSQL.
func NewRouteRepository(db *gorm.DB) *RouteRepository { return &RouteRepository{db: db} }

// ------------------------------------------------------------------------------
// insertStops сохраняет все связи и переводит ошибку внешнего ключа в ошибку справочника.
func insertStops(tx *gorm.DB, stops []catalog.RoutePoint) error {
	err := tx.Create(&stops).Error
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return catalog.ErrUnknownPoint
	}
	return err
}

// ------------------------------------------------------------------------------
// Create откатывает создание карточки при ошибке любой остановки.
func (r *RouteRepository) Create(ctx context.Context, route *catalog.Route) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Points").Create((*routeRow)(route)).Error; err != nil {
			return err
		}
		return insertStops(tx, route.Points)
	})
}

// ------------------------------------------------------------------------------
// activeRoutes загружает остановки для всей выборки в порядке посещения.
func activeRoutes(tx *gorm.DB) *gorm.DB {
	return tx.Where("deleted_at IS NULL").Preload("Points", func(db *gorm.DB) *gorm.DB { return db.Order("position") })
}

// ------------------------------------------------------------------------------
// findRoute возвращает ошибку для отсутствующих и удалённых маршрутов.
func findRoute(tx *gorm.DB, id uuid.UUID) (catalog.Route, error) {
	var route routeRow
	err := activeRoutes(tx).Take(&route, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = catalog.ErrNotFound
	}
	return catalog.Route(route), err
}

// ------------------------------------------------------------------------------
// List читает карточки и остановки из одного снимка базы данных.
func (r *RouteRepository) List(ctx context.Context, offset, limit int) ([]catalog.Route, error) {
	var rows []routeRow
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return activeRoutes(tx).Order("name, id").Offset(offset).Limit(limit).Find(&rows).Error
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	routes := make([]catalog.Route, len(rows))
	for i := range rows {
		routes[i] = catalog.Route(rows[i])
	}
	return routes, err
}

// ------------------------------------------------------------------------------
// Get возвращает согласованную версию карточки и её остановок.
func (r *RouteRepository) Get(ctx context.Context, id uuid.UUID) (catalog.Route, error) {
	var route catalog.Route
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		route, err = findRoute(tx, id)
		return err
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	return route, err
}

// ------------------------------------------------------------------------------
// archiveRoute сохраняет состояние карточки и порядок точек до изменения.
func archiveRoute(tx *gorm.DB, route catalog.Route, operation string) error {
	data, err := json.Marshal(route)
	if err != nil {
		return err
	}
	return tx.Exec("INSERT INTO route_history(route_id,operation,previous) VALUES (?,?,?::jsonb)", route.ID, operation, string(data)).Error
}

// ------------------------------------------------------------------------------
// Update сериализует изменения одного маршрута и атомарно заменяет порядок остановок.
func (r *RouteRepository) Update(ctx context.Context, id uuid.UUID, apply func(*catalog.Route) error) (catalog.Route, error) {
	var result catalog.Route
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		old, err := findRoute(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		result = old
		result.Points = slices.Clone(old.Points)
		if err = apply(&result); err != nil {
			return err
		}
		if old.Format != result.Format {
			if err = checkRouteAssignments(tx, id); err != nil {
				return err
			}
		}
		if err = archiveRoute(tx, old, "UPDATE"); err != nil {
			return err
		}
		if err = tx.Select("*").Omit("id", "Points").Updates((*routeRow)(&result)).Error; err != nil {
			return err
		}
		if slices.Equal(old.Points, result.Points) {
			return nil
		}
		if err = tx.Where("route_id = ?", id).Delete(&catalog.RoutePoint{}).Error; err != nil {
			return err
		}
		return insertStops(tx, result.Points)
	})
	return result, err
}

// ------------------------------------------------------------------------------
// Delete сохраняет историю, скрывает маршрут и освобождает точки для удаления.
func (r *RouteRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		route, err := findRoute(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if err = checkRouteAssignments(tx, id); err != nil {
			return err
		}
		if err = archiveRoute(tx, route, "DELETE"); err != nil {
			return err
		}
		if err = tx.Exec("UPDATE routes SET deleted_at = now() WHERE id = ?", id).Error; err != nil {
			return err
		}
		return tx.Where("route_id = ?", id).Delete(&catalog.RoutePoint{}).Error
	})
}

// ------------------------------------------------------------------------------
// checkRouteAssignments защищает формат и маршрут запланированных и текущих экскурсий.
func checkRouteAssignments(tx *gorm.DB, id uuid.UUID) error {
	var n int64
	if err := tx.Table("tours").Where("route_id = ? AND deleted_at IS NULL AND status IN ?", id, []tour.Status{tour.Planned, tour.Running}).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return tour.ErrPlanInUse
	}
	return nil
}
