package tour

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestIncident проверяет полномочия гида, неизменность фотографий и однократное решение.
func TestIncident(t *testing.T) {
	a := Assignment{TourID: uuid.New(), GuideID: uuid.New()}
	now := time.Now()
	if _, err := a.ReportIncident(uuid.New(), now, "Событие", nil); !errors.Is(err, ErrNotAssigned) {
		t.Fatal(err)
	}
	for _, input := range []struct {
		at     time.Time
		desc   string
		photos []string
	}{
		{time.Time{}, "Событие", nil}, {now, " ", nil}, {now, "Событие", []string{"invalid"}},
	} {
		if _, err := a.ReportIncident(a.GuideID, input.at, input.desc, input.photos); !errors.Is(err, ErrInvalidIncident) {
			t.Fatal(err)
		}
	}
	photos := []string{"https://example.org/1.jpg"}
	incident, err := a.ReportIncident(a.GuideID, now, " Событие ", photos)
	if err != nil {
		t.Fatal(err)
	}
	photos[0] = "changed"
	incident.Snapshot().Photos[0] = "changed"
	state := incident.Snapshot()
	if state.Photos[0] != "https://example.org/1.jpg" || state.Description != "Событие" || state.AdminID != uuid.Nil {
		t.Fatal(state)
	}
	admin := uuid.New()
	if !errors.Is(incident.Decide(uuid.Nil, Stop), ErrInvalidDecision) || !errors.Is(incident.Decide(admin, "Ожидать"), ErrInvalidDecision) {
		t.Fatal("invalid decision accepted")
	}
	if err = incident.Decide(admin, Continue); err != nil {
		t.Fatal(err)
	}
	if err = incident.Decide(uuid.New(), Stop); !errors.Is(err, ErrAlreadyDecided) || incident.Snapshot().AdminID != admin {
		t.Fatal(err)
	}
}
