package tour

import (
	"errors"
	"slices"
	"strings"
	"time"

	"bambam/internal/domain/media"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// Decision задаёт действие по результатам рассмотрения происшествия.
type Decision string

// ------------------------------------------------------------------------------
// Допустимые решения администратора по ФТ-49.2.
const (
	Continue Decision = "Продолжить"
	Stop     Decision = "Прекратить"
)

// ------------------------------------------------------------------------------
// Ошибки регистрации и рассмотрения происшествия.
var (
	ErrNotAssigned      = errors.New("гид не назначен на эту экскурсию")
	ErrInvalidIncident  = errors.New("проверьте экскурсию, время, описание и фотографии происшествия")
	ErrInvalidDecision  = errors.New("укажите администратора и решение «Продолжить» или «Прекратить»")
	ErrAlreadyDecided   = errors.New("решение уже принято")
	ErrIncidentNotFound = errors.New("происшествие не найдено")
	ErrTourNotFound     = errors.New("экскурсия не найдена")
)

// ------------------------------------------------------------------------------
// Assignment содержит данные экскурсии, необходимые для проверки полномочий гида.
type Assignment struct {
	TourID  uuid.UUID
	GuideID uuid.UUID
}

// ------------------------------------------------------------------------------
// Incident хранит сведения о событии конкретной экскурсии и принятое по нему решение.
type Incident struct {
	state IncidentState
}

// ------------------------------------------------------------------------------
// IncidentState представляет снимок происшествия для сохранения и восстановления.
type IncidentState struct {
	ID          uuid.UUID
	TourID      uuid.UUID
	GuideID     uuid.UUID
	ReportedBy  uuid.UUID
	OccurredAt  time.Time
	Description string
	Photos      []string
	AdminID     uuid.UUID
	Decision    Decision
}

// ------------------------------------------------------------------------------
// ReportIncident регистрирует сообщение только от назначенного на экскурсию гида.
func (a Assignment) ReportIncident(guideID uuid.UUID, at time.Time, description string, photos []string) (Incident, error) {
	if guideID == uuid.Nil || guideID != a.GuideID {
		return Incident{}, ErrNotAssigned
	}
	return a.record(guideID, at, description, photos)
}

// ------------------------------------------------------------------------------
// RecordByAdmin отмечает администратора как автора, сохраняя назначенного гида.
func (a Assignment) RecordByAdmin(adminID uuid.UUID, at time.Time, description string, photos []string) (Incident, error) {
	return a.record(adminID, at, description, photos)
}

// ------------------------------------------------------------------------------
// record создаёт запись с неизменяемой привязкой к экскурсии и автору.
func (a Assignment) record(author uuid.UUID, at time.Time, description string, photos []string) (Incident, error) {
	return RestoreIncident(IncidentState{ID: uuid.New(), TourID: a.TourID, GuideID: a.GuideID, ReportedBy: author, OccurredAt: at, Description: description, Photos: photos})
}

// ------------------------------------------------------------------------------
// RestoreIncident проверяет обязательные поля и согласованность решения с автором.
func RestoreIncident(state IncidentState) (Incident, error) {
	state.OccurredAt = state.OccurredAt.UTC().Truncate(time.Microsecond)
	state.Description = strings.TrimSpace(state.Description)
	if state.ID == uuid.Nil || state.ReportedBy == uuid.Nil || state.TourID == uuid.Nil || state.GuideID == uuid.Nil || state.OccurredAt.IsZero() || state.Description == "" || !media.ValidGallery(state.Photos, nil) {
		return Incident{}, ErrInvalidIncident
	}
	state.Photos = append([]string{}, state.Photos...)
	if (state.Decision != "" || state.AdminID != uuid.Nil) && !validDecision(state.AdminID, state.Decision) {
		return Incident{}, ErrInvalidDecision
	}
	return Incident{state: state}, nil
}

// ------------------------------------------------------------------------------
// validDecision проверяет допустимое сочетание автора и решения.
func validDecision(adminID uuid.UUID, decision Decision) bool {
	return adminID != uuid.Nil && (decision == Continue || decision == Stop)
}

// ------------------------------------------------------------------------------
// Decide фиксирует единственное решение вместе с кодом ответственного администратора.
func (i *Incident) Decide(adminID uuid.UUID, decision Decision) error {
	if i.state.ID == uuid.Nil {
		return ErrInvalidIncident
	}
	if i.state.Decision != "" {
		return ErrAlreadyDecided
	}
	if !validDecision(adminID, decision) {
		return ErrInvalidDecision
	}
	i.state.AdminID = adminID
	i.state.Decision = decision
	return nil
}

// ------------------------------------------------------------------------------
// Snapshot возвращает копию состояния без доступа к внутреннему списку фотографий.
func (i Incident) Snapshot() IncidentState {
	state := i.state
	state.Photos = slices.Clone(state.Photos)
	return state
}

// ------------------------------------------------------------------------------
// Edit проверяет исправления сообщения, сохраняя его автора, экскурсию и решение.
func (i *Incident) Edit(at time.Time, description string, photos []string) error {
	next := i.state
	next.OccurredAt = at
	next.Description = description
	next.Photos = photos
	updated, err := RestoreIncident(next)
	if err != nil {
		return err
	}
	*i = updated
	return nil
}
