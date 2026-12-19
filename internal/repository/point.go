package repository

import (
	"context"
	"errors"

	"bambam/internal/domain/catalog"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// pointRow задаёт отображение доменной модели на столбцы PostgreSQL.
type pointRow struct {
	ID          uuid.UUID
	Name        string
	Description string
	Latitude    float64
	Longitude   float64
	Photos      []string `gorm:"type:jsonb;serializer:json"`
	Cover       *string
}

// ------------------------------------------------------------------------------
// TableName возвращает имя таблицы справочника.
func (pointRow) TableName() string { return "points" }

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
func (r *PointRepository) Create(ctx context.Context, p *catalog.Point) error {
	return r.db.WithContext(ctx).Create((*pointRow)(p)).Error
}

// ------------------------------------------------------------------------------
// List возвращает страницу справочника в стабильном порядке.
func (r *PointRepository) List(ctx context.Context, offset, limit int) ([]catalog.Point, error) {
	var rows []pointRow
	err := r.db.WithContext(ctx).Order("name, id").Offset(offset).Limit(limit).Find(&rows).Error
	points := make([]catalog.Point, len(rows))
	for i := range rows {
		points[i] = catalog.Point(rows[i])
	}
	return points, err
}

// ------------------------------------------------------------------------------
// findPoint преобразует отсутствие записи в ошибку предметной области.
func findPoint(db *gorm.DB, id uuid.UUID) (catalog.Point, error) {
	var p pointRow
	err := db.Take(&p, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = catalog.ErrNotFound
	}
	return catalog.Point(p), err
}

// ------------------------------------------------------------------------------
// Get загружает точку вместе с фотографиями и обложкой.
func (r *PointRepository) Get(ctx context.Context, id uuid.UUID) (catalog.Point, error) {
	return findPoint(r.db.WithContext(ctx), id)
}

// ------------------------------------------------------------------------------
// Update блокирует строку на время проверки и применения изменений.
func (r *PointRepository) Update(ctx context.Context, id uuid.UUID, apply func(*catalog.Point) error) (catalog.Point, error) {
	var result catalog.Point
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		p, err := findPoint(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id)
		if err != nil {
			return err
		}
		if err = apply(&p); err != nil {
			return err
		}
		result = p
		return tx.Select("*").Omit("id").Updates((*pointRow)(&p)).Error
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
		ids := []uuid.UUID{}
		if err = tx.Table("route_points").Where("point_id = ?", id).Distinct().Order("route_id").Pluck("route_id", &ids).Error; err != nil {
			return err
		}
		tours := []uuid.UUID{}
		if err = tx.Table("tours").Where("meeting_point_id = ?", id).Order("id").Pluck("id", &tours).Error; err != nil {
			return err
		}
		if len(ids) > 0 || len(tours) > 0 {
			return &catalog.PointInUse{RouteIDs: ids, TourIDs: tours}
		}
		return tx.Delete((*pointRow)(&p)).Error
	})
}
