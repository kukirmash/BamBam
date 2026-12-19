package identity

import (
	"testing"
	"time"
)

// ------------------------------------------------------------------------------
// TestRegistrationAge проверяет достижение совершеннолетия по московской дате.
func TestRegistrationAge(t *testing.T) {
	u := User{Role: RoleClient, FirstName: "Анна", LastName: "Иванова", Phone: "+79000000000", BirthDate: time.Date(2006, 3, 1, 0, 0, 0, 0, time.UTC)}
	birthday := time.Date(2024, 2, 29, 21, 0, 0, 0, time.UTC)
	if u.CanRegister(birthday.Add(-time.Second)) || !u.CanRegister(birthday) {
		t.Fatal("incorrect age boundary")
	}
}
