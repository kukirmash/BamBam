package identity

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// actorKey исключает пересечение ключа инициатора с другими значениями контекста.
type actorKey struct{}

// ------------------------------------------------------------------------------
// WithActor передаёт проверенного инициатора в транзакционный журнал.
func WithActor(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, actorKey{}, id)
}

// ------------------------------------------------------------------------------
// Initiator возвращает пользователя или системное событие для фоновой операции.
func Initiator(ctx context.Context) string {
	id, _ := ctx.Value(actorKey{}).(string)
	if id == "" {
		return "system"
	}
	return id
}

// ------------------------------------------------------------------------------
// Change хранит версии до и после изменения без реквизитов доступа.
type Change struct {
	ID             int64           `json:"id"`
	OccurredAt     time.Time       `json:"occurredAt"`
	Actor          string          `json:"actor"`
	Kind           string          `json:"kind"`
	ObjectID       string          `json:"objectId"`
	TourID         *uuid.UUID      `json:"tourId,omitempty"`
	ContractNumber *int64          `json:"contractNumber,omitempty"`
	Previous       json.RawMessage `json:"previous"`
	CurrentState   json.RawMessage `json:"currentState"`
}

// ------------------------------------------------------------------------------
// HistoryFilter отбирает изменения конкретного объекта, ресурса или экскурсии.
type HistoryFilter struct {
	Kind               string
	ObjectID           string
	TourID, ResourceID *uuid.UUID
	Number             int64
}

// ------------------------------------------------------------------------------
// StaffBusy перечисляет назначения, мешающие отключению сотрудника.
type StaffBusy struct{ TourIDs []uuid.UUID }

// ------------------------------------------------------------------------------
// Error сообщает, почему сотрудника нельзя отключить.
func (e *StaffBusy) Error() string {
	return "сначала замените сотрудника на действующих экскурсиях"
}
