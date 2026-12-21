package fleet

import (
	"errors"
	"strings"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// Ошибки регистрации и подбора автобуса.
var (
	ErrInvalidBus      = errors.New("проверьте поля plate, capacity и available")
	ErrInvalidID       = errors.New("отсутствует UUID автобуса")
	ErrInvalidPlate    = errors.New("укажите госномер автобуса")
	ErrInvalidCapacity = errors.New("вместимость должна быть положительным целым числом")
	ErrDuplicatePlate  = errors.New("автобус с таким госномером уже зарегистрирован")
	ErrNoBus           = errors.New("нет доступного автобуса нужной вместимости")
	ErrBusNotFound     = errors.New("автобус не найден")
)

// ------------------------------------------------------------------------------
// Bus управляет данными автобуса и его доступностью для назначения.
type Bus struct {
	id        uuid.UUID
	plate     string
	capacity  int32
	available bool
}

// ------------------------------------------------------------------------------
// NewBus регистрирует автобус с новым идентификатором.
func NewBus(plate string, capacity int32, available bool) (Bus, error) {
	return RestoreBus(uuid.New(), plate, capacity, available)
}

// ------------------------------------------------------------------------------
// RestoreBus восстанавливает автобус из хранилища с проверкой его характеристик.
func RestoreBus(id uuid.UUID, plate string, capacity int32, available bool) (Bus, error) {
	if id == uuid.Nil {
		return Bus{}, ErrInvalidID
	}
	plate = strings.ToUpper(strings.Join(strings.Fields(plate), ""))
	if plate == "" {
		return Bus{}, ErrInvalidPlate
	}
	if capacity <= 0 {
		return Bus{}, ErrInvalidCapacity
	}
	return Bus{id: id, plate: plate, capacity: capacity, available: available}, nil
}

// ------------------------------------------------------------------------------
// ID возвращает постоянный код автобуса.
func (b Bus) ID() uuid.UUID { return b.id }

// ------------------------------------------------------------------------------
// Plate возвращает госномер без пробелов.
func (b Bus) Plate() string { return b.plate }

// ------------------------------------------------------------------------------
// Capacity возвращает число пассажирских мест.
func (b Bus) Capacity() int32 { return b.capacity }

// ------------------------------------------------------------------------------
// Available показывает, разрешено ли использовать автобус.
func (b Bus) Available() bool { return b.available }

// ------------------------------------------------------------------------------
// SetAvailable меняет доступность после проверки назначений в расписании.
func (b *Bus) SetAvailable(available bool) { b.available = available }

// ------------------------------------------------------------------------------
// CanCarry проверяет возможность перевезти всю группу одним автобусом.
func (b Bus) CanCarry(limit int32) bool { return b.available && limit > 0 && limit <= b.capacity }

// ------------------------------------------------------------------------------
// SelectBus выбирает минимальную подходящую вместимость среди свободных на время экскурсии автобусов.
func SelectBus(free []Bus, limit int32) (Bus, error) {
	if limit <= 0 {
		return Bus{}, ErrInvalidCapacity
	}
	var best Bus
	for _, b := range free {
		if b.CanCarry(limit) && (best.id == uuid.Nil || b.capacity < best.capacity) {
			best = b
		}
	}
	if best.id == uuid.Nil {
		return Bus{}, ErrNoBus
	}
	return best, nil
}

// ------------------------------------------------------------------------------
// BusInUse перечисляет экскурсии, которым после изменения не хватит доступных мест.
type BusInUse struct{ TourIDs []uuid.UUID }

// ------------------------------------------------------------------------------
// Error поясняет конфликт с действующими назначениями.
func (e *BusInUse) Error() string {
	return "Изменение нарушит действующие назначения автобуса"
}
