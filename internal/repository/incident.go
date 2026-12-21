package repository

import (
	"context"
	"errors"
	"time"

	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ------------------------------------------------------------------------------
// IncidentRepository сохраняет происшествия и решения в контексте экскурсии.
type IncidentRepository struct{ db *gorm.DB }

// ------------------------------------------------------------------------------
// NewIncidentRepository подключает журнал происшествий к PostgreSQL.
func NewIncidentRepository(db *gorm.DB) *IncidentRepository { return &IncidentRepository{db: db} }

// ------------------------------------------------------------------------------
// incidentRow описывает сериализацию фотографий и необязательного решения в БД.
type incidentRow struct {
	ID          uuid.UUID
	TourID      uuid.UUID
	GuideID     uuid.UUID
	ReportedBy  uuid.UUID
	OccurredAt  time.Time
	Description string
	AdminID     *uuid.UUID
	Decision    *tour.Decision
	Photos      []string `gorm:"type:jsonb;serializer:json"`
}

// ------------------------------------------------------------------------------
// Report проверяет назначение под блокировкой, чтобы замена гида не опередила запись.
func (r *IncidentRepository) Report(ctx context.Context, tourID uuid.UUID, report func(tour.Assignment) (tour.Incident, error)) (tour.Incident, error) {
	var result tour.Incident
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var assignment tour.Assignment
		err := tx.Table("tours").Select("id AS tour_id, guide_id").Clauses(clause.Locking{Strength: "SHARE"}).Take(&assignment, "id = ? AND deleted_at IS NULL", tourID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tour.ErrTourNotFound
		}
		if err != nil {
			return err
		}
		result, err = report(assignment)
		if err != nil {
			return err
		}
		state := result.Snapshot()
		if state.TourID != assignment.TourID || state.GuideID != assignment.GuideID {
			return tour.ErrInvalidIncident
		}
		row := incidentRecord(state)
		if err = tx.Table("incidents").Create(&row).Error; err != nil {
			return err
		}
		return notifyAdmins(tx, state.TourID, "Новое происшествие. "+state.Description)
	})
	if err != nil {
		return tour.Incident{}, err
	}
	return result, nil
}

// ------------------------------------------------------------------------------
// incidentRecord преобразует необязательное решение в пару nullable-столбцов.
func incidentRecord(state tour.IncidentState) incidentRow {
	row := incidentRow{ID: state.ID, TourID: state.TourID, GuideID: state.GuideID, ReportedBy: state.ReportedBy, OccurredAt: state.OccurredAt, Description: state.Description, Photos: state.Photos}
	if state.Decision != "" {
		row.AdminID = &state.AdminID
		row.Decision = &state.Decision
	}
	return row
}

// ------------------------------------------------------------------------------
// incident восстанавливает доменное состояние из строки журнала.
func (row incidentRow) incident() (tour.Incident, error) {
	state := tour.IncidentState{ID: row.ID, TourID: row.TourID, GuideID: row.GuideID, ReportedBy: row.ReportedBy, OccurredAt: row.OccurredAt, Description: row.Description, Photos: row.Photos}
	if row.AdminID != nil {
		state.AdminID = *row.AdminID
	}
	if row.Decision != nil {
		state.Decision = *row.Decision
	}
	return tour.RestoreIncident(state)
}

// ------------------------------------------------------------------------------
// visibleIncidents ограничивает выборку текущими назначениями гида до пагинации.
func visibleIncidents(db *gorm.DB, guideID *uuid.UUID) *gorm.DB {
	q := db.Table("incidents").Select("incidents.*").Where("incidents.deleted_at IS NULL")
	if guideID != nil {
		q = q.Joins("JOIN tours ON tours.id = incidents.tour_id").Where("tours.guide_id = ?", *guideID)
	}
	return q
}

// ------------------------------------------------------------------------------
// findIncident скрывает от гида записи чужих экскурсий.
func findIncident(db *gorm.DB, id uuid.UUID, guideID *uuid.UUID) (tour.Incident, error) {
	var row incidentRow
	err := visibleIncidents(db, guideID).Take(&row, "incidents.id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return tour.Incident{}, tour.ErrIncidentNotFound
	}
	if err != nil {
		return tour.Incident{}, err
	}
	return row.incident()
}

// ------------------------------------------------------------------------------
// Get возвращает доступное пользователю происшествие.
func (r *IncidentRepository) Get(ctx context.Context, id uuid.UUID, guideID *uuid.UUID) (tour.Incident, error) {
	return findIncident(r.db.WithContext(ctx), id, guideID)
}

// ------------------------------------------------------------------------------
// List выдаёт события от новых к старым, при необходимости для одной экскурсии.
func (r *IncidentRepository) List(ctx context.Context, guideID, tourID *uuid.UUID, offset, limit int) ([]tour.Incident, error) {
	q := visibleIncidents(r.db.WithContext(ctx), guideID)
	if tourID != nil {
		q = q.Where("incidents.tour_id = ?", *tourID)
	}
	var rows []incidentRow
	if err := q.Order("incidents.occurred_at DESC, incidents.id").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]tour.Incident, 0, len(rows))
	for _, row := range rows {
		item, err := row.incident()
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// ------------------------------------------------------------------------------
// Update блокирует запись и назначение гида до сохранения изменений.
func (r *IncidentRepository) Update(ctx context.Context, id uuid.UUID, guideID *uuid.UUID, apply func(*tour.Incident) error) (tour.Incident, error) {
	var result tour.Incident
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		item, err := findIncident(tx.Clauses(clause.Locking{Strength: "UPDATE"}), id, guideID)
		if err != nil {
			return err
		}
		oldDecision := item.Snapshot().Decision
		if err = apply(&item); err != nil {
			return err
		}
		row := incidentRecord(item.Snapshot())
		if err = tx.Table("incidents").Select("occurred_at", "description", "photos", "decision", "admin_id").Where("id = ?", id).Updates(&row).Error; err != nil {
			return err
		}
		result = item
		if row.Decision != nil && oldDecision == "" {
			return notify(tx, "decision-"+row.ID.String(), row.GuideID, row.TourID, "Решение по происшествию. "+string(*row.Decision))
		}
		return nil
	})
	return result, err
}

// ------------------------------------------------------------------------------
// Delete исключает запись из журнала без потери сведений для отчёта.
func (r *IncidentRepository) Delete(ctx context.Context, id uuid.UUID) error {
	res := r.db.WithContext(ctx).Table("incidents").Where("id = ? AND deleted_at IS NULL", id).Update("deleted_at", gorm.Expr("now()"))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return tour.ErrIncidentNotFound
	}
	return nil
}
