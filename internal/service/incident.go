package service

import (
	"context"
	"time"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// IncidentRepository обеспечивает регистрацию в рамках актуального назначения гида.
type IncidentRepository interface {
	Report(context.Context, uuid.UUID, func(tour.Assignment) (tour.Incident, error)) (tour.Incident, error)
	Get(context.Context, uuid.UUID, *uuid.UUID) (tour.Incident, error)
	List(context.Context, *uuid.UUID, *uuid.UUID, int, int) ([]tour.Incident, error)
	Update(context.Context, uuid.UUID, *uuid.UUID, func(*tour.Incident) error) (tour.Incident, error)
	Delete(context.Context, uuid.UUID) error
}

// ------------------------------------------------------------------------------
// IncidentService проверяет права пользователя и координирует работу с журналом.
type IncidentService struct{ repo IncidentRepository }

// ------------------------------------------------------------------------------
// NewIncidentService принимает хранилище журнала происшествий.
func NewIncidentService(repo IncidentRepository) *IncidentService {
	return &IncidentService{repo: repo}
}

// ------------------------------------------------------------------------------
// IncidentInput содержит только поля, которые клиент может передать при записи.
type IncidentInput struct {
	TourID      *uuid.UUID     `json:"tourId"`
	OccurredAt  *time.Time     `json:"occurredAt"`
	Description *string        `json:"description"`
	Photos      *[]string      `json:"photos"`
	Decision    *tour.Decision `json:"decision"`
}

// ------------------------------------------------------------------------------
// journalScope возвращает фильтр по гиду или полный доступ администратора.
func journalScope(actor identity.User) (*uuid.UUID, error) {
	switch actor.Role {
	case identity.RoleAdmin:
		return nil, nil
	case identity.RoleGuide:
		return &actor.ID, nil
	default:
		return nil, ErrForbidden
	}
}

// ------------------------------------------------------------------------------
// Report регистрирует происшествие без решения.
func (s *IncidentService) Report(ctx context.Context, actor identity.User, tourID uuid.UUID, at time.Time, description string, photos []string) (tour.Incident, error) {
	return s.Create(ctx, actor, IncidentInput{TourID: &tourID, OccurredAt: &at, Description: &description, Photos: &photos})
}

// ------------------------------------------------------------------------------
// Create регистрирует сообщение от администратора или назначенного гида.
func (s *IncidentService) Create(ctx context.Context, actor identity.User, in IncidentInput) (tour.Incident, error) {
	if _, err := journalScope(actor); err != nil || in.Decision != nil && actor.Role != identity.RoleAdmin {
		return tour.Incident{}, ErrForbidden
	}
	if in.TourID == nil || *in.TourID == uuid.Nil || in.OccurredAt == nil || in.Description == nil {
		return tour.Incident{}, tour.ErrInvalidIncident
	}
	var photos []string
	if in.Photos != nil {
		photos = *in.Photos
	}
	return s.repo.Report(ctx, *in.TourID, func(a tour.Assignment) (tour.Incident, error) {
		if actor.Role == identity.RoleGuide {
			return a.ReportIncident(actor.ID, *in.OccurredAt, *in.Description, photos)
		}
		item, err := a.RecordByAdmin(actor.ID, *in.OccurredAt, *in.Description, photos)
		if err == nil && in.Decision != nil {
			err = item.Decide(actor.ID, *in.Decision)
		}
		return item, err
	})
}

// ------------------------------------------------------------------------------
// Get проверяет право доступа к записи по актуальному назначению.
func (s *IncidentService) Get(ctx context.Context, actor identity.User, id uuid.UUID) (tour.Incident, error) {
	guide, err := journalScope(actor)
	if err != nil {
		return tour.Incident{}, err
	}
	return s.repo.Get(ctx, id, guide)
}

// ------------------------------------------------------------------------------
// List ограничивает журнал выбранной экскурсией и областью доступа пользователя.
func (s *IncidentService) List(ctx context.Context, actor identity.User, tourID *uuid.UUID, page, limit int) ([]tour.Incident, error) {
	guide, err := journalScope(actor)
	if err != nil {
		return nil, err
	}
	return s.repo.List(ctx, guide, tourID, (page-1)*limit, limit)
}

// ------------------------------------------------------------------------------
// Update сохраняет привязку к экскурсии, автора записи и уже принятое решение.
func (s *IncidentService) Update(ctx context.Context, actor identity.User, id uuid.UUID, in IncidentInput, replace bool) (tour.Incident, error) {
	guide, err := journalScope(actor)
	if err != nil || in.Decision != nil && actor.Role != identity.RoleAdmin {
		return tour.Incident{}, ErrForbidden
	}
	if in.OccurredAt == nil && in.Description == nil && in.Photos == nil && in.Decision == nil || replace && (in.OccurredAt == nil || in.Description == nil) {
		return tour.Incident{}, tour.ErrInvalidIncident
	}
	return s.repo.Update(ctx, id, guide, func(item *tour.Incident) error {
		state := item.Snapshot()
		if in.TourID != nil && *in.TourID != state.TourID {
			return tour.ErrInvalidIncident
		}
		if in.OccurredAt != nil {
			state.OccurredAt = *in.OccurredAt
		}
		if in.Description != nil {
			state.Description = *in.Description
		}
		if replace {
			state.Photos = nil
		}
		if in.Photos != nil {
			state.Photos = *in.Photos
		}
		if err := item.Edit(state.OccurredAt, state.Description, state.Photos); err != nil {
			return err
		}
		if in.Decision != nil {
			return item.Decide(actor.ID, *in.Decision)
		}
		return nil
	})
}

// ------------------------------------------------------------------------------
// Decide фиксирует решение администратора в той же транзакции, что и обычное обновление.
func (s *IncidentService) Decide(ctx context.Context, actor identity.User, id uuid.UUID, decision tour.Decision) error {
	_, err := s.Update(ctx, actor, id, IncidentInput{Decision: &decision}, false)
	return err
}

// ------------------------------------------------------------------------------
// Delete разрешает удаление записи только администратору.
func (s *IncidentService) Delete(ctx context.Context, actor identity.User, id uuid.UUID) error {
	if actor.Role != identity.RoleAdmin {
		return ErrForbidden
	}
	return s.repo.Delete(ctx, id)
}
