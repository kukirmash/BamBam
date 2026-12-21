package tour

import (
	"time"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// Participant показывает гиду данные действующего билета и отметку регистрации.
type Participant struct {
	Number     string `json:"number"`
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	Attendance string `json:"attendance"`
}

// ------------------------------------------------------------------------------
// ReportIncident содержит сведения из журнала для итогового отчёта.
type ReportIncident struct {
	ID          uuid.UUID `json:"id"`
	OccurredAt  time.Time `json:"occurredAt"`
	Description string    `json:"description"`
	Decision    *Decision `json:"decision,omitempty"`
}

// ------------------------------------------------------------------------------
// Report собирает итог программы, отметки явки и решения по происшествиям.
type Report struct {
	TourID      uuid.UUID        `json:"tourId"`
	GuideID     uuid.UUID        `json:"guideId"`
	ActualStart time.Time        `json:"actualStart"`
	ActualEnd   time.Time        `json:"actualEnd"`
	Outcome     Status           `json:"outcome"`
	Deviations  *string          `json:"deviations,omitempty"`
	Reason      *string          `json:"reason,omitempty"`
	Present     int              `json:"present"`
	Absent      int              `json:"absent"`
	Incidents   []ReportIncident `json:"incidents"`
}

// ------------------------------------------------------------------------------
// Report восстанавливает единственный принятый отчёт по данным завершённой экскурсии.
func (t Tour) Report() (Report, error) {
	s := t.Snapshot()
	if (s.Status != Completed && s.Status != Interrupted) || s.ActualStart == nil || s.ActualEnd == nil {
		return Report{}, ErrTransition
	}
	return Report{TourID: s.ID, GuideID: s.GuideID, ActualStart: *s.ActualStart, ActualEnd: *s.ActualEnd, Outcome: s.Status, Deviations: s.Deviations, Reason: s.Reason, Incidents: []ReportIncident{}}, nil
}
