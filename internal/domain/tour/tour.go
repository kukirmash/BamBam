package tour

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"bambam/internal/domain/catalog"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// Status соответствует состоянию экскурсии на диаграмме UML.
type Status string

// ------------------------------------------------------------------------------
// Конечные состояния экскурсии не допускают повторного запуска.
const (
	Planned     Status = "Запланирована"
	Running     Status = "Проводится"
	Completed   Status = "Проведена"
	Interrupted Status = "Прервана"
	Cancelled   Status = "Отменена"
)

// ------------------------------------------------------------------------------
// Ошибки изменения состояния экскурсии.
var (
	ErrTransition = errors.New("недопустимый переход статуса экскурсии")
	ErrNotPlanned = errors.New("изменить параметры можно только у запланированной экскурсии")
	ErrRunning    = errors.New("нельзя удалить экскурсию во время проведения")
	ErrPlanInUse  = errors.New("формат маршрута используется активной экскурсией")
)

// ------------------------------------------------------------------------------
// Invalid указывает причину отказа при проверке параметров.
type Invalid string

// ------------------------------------------------------------------------------
// Error возвращает описание нарушения для HTTP-ответа.
func (e Invalid) Error() string { return string(e) }

// ------------------------------------------------------------------------------
// Shortage описывает нехватку подходящего ресурса на заданный интервал.
type Shortage struct {
	Resource   string
	Start, End time.Time
}

// ------------------------------------------------------------------------------
// Error указывает вид недоступного ресурса и требуемый интервал.
func (e *Shortage) Error() string {
	return fmt.Sprintf("Недоступен ресурс «%s» с %s до %s", e.Resource, e.Start.Format(time.RFC3339), e.End.Format(time.RFC3339))
}

// ------------------------------------------------------------------------------
// Plan описывает расписание, место сбора и запрашиваемые назначения.
type Plan struct {
	RouteID        uuid.UUID       `json:"routeId"`
	MeetingPointID uuid.UUID       `json:"meetingPointId"`
	StartsAt       time.Time       `json:"startsAt"`
	EndsAt         time.Time       `json:"endsAt"`
	Price          decimal.Decimal `json:"price"`
	SeatLimit      int32           `json:"seatLimit"`
	GuideID        uuid.UUID       `json:"guideId"`
	DriverID       *uuid.UUID      `json:"driverId"`
	BusID          *uuid.UUID      `json:"busId"`
	PickupPlace    *string         `json:"pickupPlace"`
	PickupAt       *time.Time      `json:"pickupAt"`
}

// ------------------------------------------------------------------------------
// Validate проверяет обязательные поля, интервал и точность денежной суммы.
func (p Plan) Validate() error {
	switch {
	case p.RouteID == uuid.Nil:
		return Invalid("Укажите routeId")
	case p.MeetingPointID == uuid.Nil:
		return Invalid("Укажите meetingPointId")
	case p.StartsAt.IsZero() || p.EndsAt.IsZero() || !p.EndsAt.After(p.StartsAt):
		return Invalid("Окончание должно быть позже начала")
	case !p.Price.IsPositive() || p.Price.Exponent() < -2 || p.Price.Exponent() > 10 || p.Price.GreaterThanOrEqual(decimal.New(1, 10)):
		return Invalid("Укажите положительную цену с точностью до копеек")
	case p.SeatLimit <= 0:
		return Invalid("Лимит мест должен быть положительным целым числом")
	case p.DriverID != nil && *p.DriverID == uuid.Nil || p.BusID != nil && *p.BusID == uuid.Nil:
		return Invalid("Пустой UUID ресурса")
	}
	return nil
}

// ------------------------------------------------------------------------------
// CheckFormat определяет допустимый состав экскурсии по формату маршрута.
func (p Plan) CheckFormat(format catalog.RouteFormat) error {
	switch format {
	case catalog.RouteWalking:
		if p.BusID != nil || p.DriverID != nil || p.PickupPlace != nil || p.PickupAt != nil {
			return Invalid("Пешеходная экскурсия не требует водителя, автобуса и подачи")
		}
	case catalog.RouteBus:
		if p.PickupPlace == nil || strings.TrimSpace(*p.PickupPlace) == "" {
			return Invalid("Укажите место подачи pickupPlace")
		}
		if p.PickupAt == nil || p.PickupAt.IsZero() {
			return Invalid("Укажите время подачи pickupAt")
		}
	default:
		return Invalid("Неизвестный формат маршрута")
	}
	return nil
}

// ------------------------------------------------------------------------------
// State хранит план и фактический результат экскурсии для восстановления агрегата.
type State struct {
	Published      bool      `json:"published"`
	GuideApproval  string    `json:"guideApproval"`
	DriverApproval string    `json:"driverApproval,omitempty"`
	ID             uuid.UUID `json:"id"`
	Plan
	Status               Status     `json:"status"`
	RegistrationClosedAt *time.Time `json:"registrationClosedAt,omitempty"`
	ActualStart          *time.Time `json:"actualStart,omitempty"`
	ActualEnd            *time.Time `json:"actualEnd,omitempty"`
	Reason               *string    `json:"reason,omitempty"`
	Deviations           *string    `json:"deviations,omitempty"`
}

// ------------------------------------------------------------------------------
// Tour управляет расписанием и допустимыми переходами состояния экскурсии.
type Tour struct{ state State }

// ------------------------------------------------------------------------------
// Schedule создаёт запланированную экскурсию только с подтверждённым составом.
func Schedule(id uuid.UUID, plan Plan, format catalog.RouteFormat) (Tour, error) {
	if id == uuid.Nil {
		return Tour{}, Invalid("Отсутствует UUID экскурсии")
	}
	if err := plan.Validate(); err != nil {
		return Tour{}, err
	}
	if err := plan.CheckFormat(format); err != nil {
		return Tour{}, err
	}
	if plan.GuideID == uuid.Nil || format == catalog.RouteBus && (plan.DriverID == nil || plan.BusID == nil) {
		return Tour{}, Invalid("Неполный состав экскурсии")
	}
	return Restore(State{ID: id, Plan: plan, Status: Planned}), nil
}

// ------------------------------------------------------------------------------
// Restore загружает ранее сохранённое состояние без повторного назначения ресурсов.
func Restore(state State) Tour { return Tour{state: state.clone()} }

// ------------------------------------------------------------------------------
// Snapshot возвращает состояние для сохранения или чтения.
func (t Tour) Snapshot() State { return t.state.clone() }

// ------------------------------------------------------------------------------
// clone отделяет изменяемые поля снимка от агрегата и приводит время к UTC.
func (s State) clone() State {
	s.StartsAt = s.StartsAt.UTC()
	s.EndsAt = s.EndsAt.UTC()
	for _, dst := range []**time.Time{&s.PickupAt, &s.RegistrationClosedAt, &s.ActualStart, &s.ActualEnd} {
		if *dst != nil {
			at := (*dst).UTC()
			*dst = &at
		}
	}
	s.BusID = copyValue(s.BusID)
	s.DriverID = copyValue(s.DriverID)
	s.PickupPlace = copyValue(s.PickupPlace)
	s.Reason = copyValue(s.Reason)
	s.Deviations = copyValue(s.Deviations)
	return s
}

// ------------------------------------------------------------------------------
// copyValue копирует значение необязательного поля.
func copyValue[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// ------------------------------------------------------------------------------
// CanReschedule разрешает замену плана до начала или отмены экскурсии.
func (t Tour) CanReschedule() error {
	if t.state.Status != Planned {
		return ErrNotPlanned
	}
	return nil
}

// ------------------------------------------------------------------------------
// CanDelete защищает начатую программу от удаления до фиксации результата.
func (t Tour) CanDelete() error {
	if t.state.Status == Running {
		return ErrRunning
	}
	return nil
}

// ------------------------------------------------------------------------------
// Cancel фиксирует причину отмены до начала программы.
func (t *Tour) Cancel(reason string) error {
	if t.state.Status != Planned {
		return ErrTransition
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Invalid("Укажите причину отмены")
	}
	t.state.Published = false
	t.state.Status = Cancelled
	t.state.Reason = &reason
	return nil
}

// ------------------------------------------------------------------------------
// Start закрывает регистрацию и фиксирует фактическое начало одной командой гида.
func (t *Tour) Start(guide uuid.UUID, now time.Time) error {
	if guide == uuid.Nil || guide != t.state.GuideID {
		return ErrNotAssigned
	}
	if t.state.Status != Planned {
		return ErrTransition
	}
	if !t.state.Published {
		return ErrTransition
	}
	t.state.Published = false
	t.state.RegistrationClosedAt = &now
	t.state.ActualStart = &now
	t.state.Status = Running
	return nil
}

// ------------------------------------------------------------------------------
// Finish принимает итог программы и сохраняет фактическую продолжительность.
func (t *Tour) Finish(guide uuid.UUID, result Status, reason, deviations string, now time.Time) error {
	if guide == uuid.Nil || guide != t.state.GuideID {
		return ErrNotAssigned
	}
	if t.state.Status != Running || (result != Completed && result != Interrupted) {
		return ErrTransition
	}
	if t.state.ActualStart == nil || !now.After(*t.state.ActualStart) {
		return Invalid("Отсутствует положительная фактическая продолжительность")
	}
	reason = strings.TrimSpace(reason)
	if result == Interrupted && reason == "" {
		return Invalid("Укажите причину прерывания")
	}
	if result == Completed && reason != "" {
		return Invalid("Причина допустима только при прерывании")
	}
	if reason != "" {
		t.state.Reason = &reason
	}
	if deviations = strings.TrimSpace(deviations); deviations != "" {
		t.state.Deviations = &deviations
	}
	t.state.ActualEnd = &now
	t.state.Status = result
	return nil
}

// ------------------------------------------------------------------------------
// Filter задаёт пересечение условий выборки расписания по началу экскурсии и ресурсам.
type Filter struct {
	GuideID, DriverID, BusID, RouteID *uuid.UUID
	From, To                          *time.Time
	Status                            Status
}

// ------------------------------------------------------------------------------
// Approve принимает решение только от назначенного сотрудника до публикации.
func (t *Tour) Approve(user uuid.UUID, accept bool) error {
	s := &t.state
	var field *string
	switch {
	case user == s.GuideID:
		field = &s.GuideApproval
	case s.DriverID != nil && user == *s.DriverID:
		field = &s.DriverApproval
	default:
		return ErrNotAssigned
	}
	if s.Status != Planned {
		return ErrTransition
	}
	decision := "declined"
	if accept {
		decision = "accepted"
	}
	if *field == decision {
		return nil
	}
	if s.Published {
		return ErrTransition
	}
	*field = decision
	s.Published = s.GuideApproval == "accepted" && (s.DriverID == nil || s.DriverApproval == "accepted")
	return nil
}

// ------------------------------------------------------------------------------
// KeepApprovals сохраняет решения только для прежнего задания и расписания.
func (t *Tour) KeepApprovals(old State) bool {
	s := &t.state
	if s.RouteID != old.RouteID || s.MeetingPointID != old.MeetingPointID || s.GuideID != old.GuideID ||
		!s.StartsAt.Equal(old.StartsAt) || !s.EndsAt.Equal(old.EndsAt) || !same(s.BusID, old.BusID) || !same(s.DriverID, old.DriverID) || !same(s.PickupPlace, old.PickupPlace) ||
		!same(s.PickupAt, old.PickupAt) {
		return false
	}
	s.Published, s.GuideApproval, s.DriverApproval = old.Published, old.GuideApproval, old.DriverApproval
	return true
}

// ------------------------------------------------------------------------------
// same сравнивает значения необязательных реквизитов назначения.
func same[T comparable](a, b *T) bool { return a == b || a != nil && b != nil && *a == *b }
