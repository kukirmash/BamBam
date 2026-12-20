package report

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestPeriod проверяет границу полуночи и корректность выбора разделов.
func TestPeriod(t *testing.T) {
	q, err := Parse("RPT-06", "2026-12-21", "2026-12-21", "RPT-03,RPT-05", nil)
	if err != nil || !q.End.Equal(time.Date(2026, 12, 21, 21, 0, 0, 0, time.UTC)) || q.End.Sub(q.Start) != 24*time.Hour {
		t.Fatal(q, err)
	}
	if _, err = Parse("RPT-03", "2026-12-22", "2026-12-21", "", nil); err == nil {
		t.Fatal("negative period")
	}
	if _, err = Parse("RPT-06", "2026-12-21", "2026-12-21", "RPT-07", nil); err == nil {
		t.Fatal("invalid section")
	}
}

// ------------------------------------------------------------------------------
// TestRatios исключает усреднение долей и различает нулевую продажу и отсутствие явки.
func TestRatios(t *testing.T) {
	q, _ := Parse("RPT-03", "2026-12-21", "2026-12-21", "", nil)
	id := uuid.New()
	d := Build(q, Snapshot{Trips: []Trip{{RouteID: id, Closed: true, Seats: 10, Tickets: 10}, {RouteID: id, Closed: true, Seats: 30, Tickets: 10}, {RouteID: uuid.New(), Closed: true, Seats: 20}}})
	if d.Tables[1].Rows[0][5] != "50.00" {
		t.Fatal(d.Tables)
	}
	zero := d.Tables[0].Rows[2]
	if zero[8] != "0.00" || zero[9] != "Нет данных" || zero[10] != "Нет данных" {
		t.Fatal(zero)
	}
}
