package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"bambam/internal/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// RouteRepository хранит маршруты, порядок остановок и предыдущие версии.
type RouteRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewRouteRepository подключает справочник маршрутов к PostgreSQL.
func NewRouteRepository(db *gorm.DB) *RouteRepository { return &RouteRepository{db: db} }

// ------------------------------------------------------------------------------
// insertStops сохраняет все связи и переводит ошибку внешнего ключа в ошибку справочника.
func insertStops(tx *gorm.DB, stops []model.RoutePoint) error {
	err := tx.Create(&stops).Error
	if errors.Is(err, gorm.ErrForeignKeyViolated) {
		return model.ErrUnknownPoint
	}
	return err
}

// ------------------------------------------------------------------------------
// Create откатывает создание карточки при ошибке любой остановки.
func (r *RouteRepository) Create(ctx context.Context, route *model.Route) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Points").Create(route).Error; err != nil {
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
func findRoute(tx *gorm.DB, id uuid.UUID) (model.Route, error) {
	var route model.Route
	err := activeRoutes(tx).Take(&route, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = model.ErrNotFound
	}
	return route, err
}

// ------------------------------------------------------------------------------
// List читает карточки и остановки из одного снимка базы данных.
func (r *RouteRepository) List(ctx context.Context, offset, limit int) ([]model.Route, error) {
	routes := []model.Route{}
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return activeRoutes(tx).Order("name, id").Offset(offset).Limit(limit).Find(&routes).Error
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	return routes, err
}

// ------------------------------------------------------------------------------
// Get возвращает согласованную версию карточки и её остановок.
func (r *RouteRepository) Get(ctx context.Context, id uuid.UUID) (model.Route, error) {
	var route model.Route
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		route, err = findRoute(tx, id)
		return err
	}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	return route, err
}

// ------------------------------------------------------------------------------
// archiveRoute сохраняет состояние карточки и порядок точек до изменения.
func archiveRoute(tx *gorm.DB, route model.Route, operation string) error {
	data, err := json.Marshal(route)
	if err != nil {
		return err
	}
	return tx.Exec("INSERT INTO route_history(route_id,operation,previous) VALUES (?,?,?::jsonb)", route.ID, operation, string(data)).Error
}

// ------------------------------------------------------------------------------
// Update сериализует изменения одного маршрута и атомарно заменяет порядок остановок.
func (r *RouteRepository) Update(ctx context.Context, id uuid.UUID, apply func(*model.Route) error) (model.Route, error) {
	var result model.Route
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
		if err = archiveRoute(tx, old, "UPDATE"); err != nil {
			return err
		}
		if err = tx.Select("*").Omit("id", "Points").Updates(&result).Error; err != nil {
			return err
		}
		if slices.Equal(old.Points, result.Points) {
			return nil
		}
		if err = tx.Where("route_id = ?", id).Delete(&model.RoutePoint{}).Error; err != nil {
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
		if err = archiveRoute(tx, route, "DELETE"); err != nil {
			return err
		}
		if err = tx.Exec("UPDATE routes SET deleted_at = now() WHERE id = ?", id).Error; err != nil {
			return err
		}
		return tx.Where("route_id = ?", id).Delete(&model.RoutePoint{}).Error
	})
}
