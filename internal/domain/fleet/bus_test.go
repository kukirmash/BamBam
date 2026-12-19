package fleet

import (
	"errors"
	"testing"
)

// ------------------------------------------------------------------------------
// TestBusSelection проверяет выбор автобуса для группы из 20 человек по сценарию К-02.
func TestBusSelection(t *testing.T) {
	for _, capacity := range []int32{0, -1} {
		if _, err := NewBus("А123ВС", capacity, true); !errors.Is(err, ErrInvalidCapacity) {
			t.Fatal(err)
		}
	}
	if _, err := NewBus("  ", 10, true); !errors.Is(err, ErrInvalidPlate) {
		t.Fatal(err)
	}
	var buses []Bus
	for index, capacity := range []int32{18, 22, 40, 20} {
		bus, err := NewBus([]string{"А1", " а 2 ", "А3", "А4"}[index], capacity, true)
		if err != nil {
			t.Fatal(err)
		}
		buses = append(buses, bus)
	}
	buses[3].SetAvailable(false)
	best, err := SelectBus(buses, 20)
	if err != nil || best.Capacity() != 22 || best.Plate() != "А2" || !best.CanCarry(22) {
		t.Fatal(best, err)
	}
	if _, err = SelectBus(buses, 41); !errors.Is(err, ErrNoBus) {
		t.Fatal(err)
	}
}
