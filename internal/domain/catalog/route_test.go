package catalog

import (
	"testing"

	"github.com/google/uuid"
)

// ------------------------------------------------------------------------------
// TestRouteOrder проверяет правила остановок независимо от HTTP и базы данных.
func TestRouteOrder(t *testing.T) {
	r := Route{ID: uuid.New(), Name: " Центр ", Format: RouteWalking}
	if r.Validate() == nil {
		t.Fatal("empty route accepted")
	}
	r.Points = []RoutePoint{{Position: 2, PointID: uuid.New()}, {Position: 1, PointID: uuid.New()}}
	if err := r.Validate(); err != nil || r.Points[0].Position != 1 || r.Points[0].RouteID != r.ID || r.Name != "Центр" {
		t.Fatal(r, err)
	}
	r.Points[1].Position = 1
	if r.Validate() == nil {
		t.Fatal("duplicate position accepted")
	}
}
