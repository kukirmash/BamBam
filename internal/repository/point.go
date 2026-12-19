package repository

import (
	"context"
	"errors"

	"bambam/internal/model"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// PointRepository хранит точки и проверяет их связи с маршрутами.
type PointRepository struct {
	db *gorm.DB
}

// ------------------------------------------------------------------------------
// NewPointRepository создаёт репозиторий справочника точек.
func NewPointRepository(db *gorm.DB) *PointRepository {
	return &PointRepository{db: db}
}

// ------------------------------------------------------------------------------
// Create добавляет точку с идентификатором, присвоенным сервисом.
func (r *PointRepository) Create(ctx context.Context, p *model.Point) error {
	return r.db.WithContext(ctx).Create(p).Error
}

// ------------------------------------------------------------------------------
// List возвращает страницу справочника в стабильном порядке.
func (r *PointRepository) List(ctx context.Context, offset, limit int) ([]model.Point, error) {
	points := []model.Point{}
	err := r.db.WithContext(ctx).Order("name, id").Offset(offset).Limit(limit).Find(&points).Error
	return points, err
}

// ------------------------------------------------------------------------------
// findPoint преобразует отсутствие записи в ошибку предметной области.
func findPoint(db *gorm.DB, id uuid.UUID) (model.Point, error) {
	var p model.Point
	err := db.Take(&p, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = model.ErrNotFound
	}
	return p, err
}

// ------------------------------------------------------------------------------
// Get загружает точку вместе с фотографиями и обложкой.
func (r *PointRepository) Get(ctx context.Context, id uuid.UUID) (model.Point, error) {
	return findPoint(r.db.WithContext(ctx), id)
}

// ------------------------------------------------------------------------------
// Update блокирует строку на время проверки и применения изменений.
func (r *PointRepository) Update(ctx context.Context, id uuid.UUID, apply func(*model.Point) error) (model.Point, error) {
	var result model.Point
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		p, err := findPoint(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if err = apply(&p); err != nil {
			return err
		}
		result = p
		return tx.Select("*").Omit("id").Updates(&p).Error
	})
	return result, err
}

// ------------------------------------------------------------------------------
// Delete блокирует добавление новых связей до завершения проверки и удаления.
func (r *PointRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		p, err := findPoint(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		var ids []uuid.UUID
		if err = tx.Table("route_points").Where("point_id = ?", id).Distinct().Order("route_id").Pluck("route_id", &ids).Error; err != nil {
			return err
		}
		if len(ids) > 0 {
			return &model.PointInUse{RouteIDs: ids}
		}
		return tx.Delete(&p).Error
	})
}
