package booking

import (
	"testing"
	"time"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// signedContract создаёт подписанный договор с фиксированным сроком.
func signedContract(t *testing.T) Contract {
	t.Helper()
	now := time.Date(2030, 7, 10, 9, 0, 0, 0, time.UTC)
	u := identity.User{ID: uuid.New(), Role: identity.RoleClient, FirstName: "Анна", LastName: "Иванова", Phone: "+79000000000", BirthDate: now.AddDate(-18, 0, 0).Truncate(24 * time.Hour)}
	event := tour.State{ID: uuid.New(), Published: true, Status: tour.Planned, Plan: tour.Plan{Price: decimal.NewFromInt(1500), StartsAt: now.Add(time.Hour)}}
	c, err := Reserve(1, u, event, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = c.Revise(u, now.Add(8*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err = c.Sign(2, now.Add(12*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if !c.ExpiresAt.Equal(now.Add(15 * time.Minute)) {
		t.Fatal(c.ExpiresAt)
	}
	return c
}

// ------------------------------------------------------------------------------
// TestDeadline проверяет исключительную границу и удержание места до ответа банка.
func TestDeadline(t *testing.T) {
	c := signedContract(t)
	if c.Pay(c.Amount, c.ExpiresAt) == nil || c.Status != Expired {
		t.Fatal(c)
	}
	c = signedContract(t)
	if err := c.Pay(c.Amount, c.ExpiresAt.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	later := c.ExpiresAt.Add(time.Minute)
	c.Expire(later)
	if c.Status != Awaiting {
		t.Fatal(c)
	}
	id := c.Payments[0].RequestID
	if err := c.ApplyResult(id, Result{RequestID: id, Status: Declined, Reason: "Отказ", Amount: c.Amount}, false, later); err != nil || c.Status != Expired {
		t.Fatal(err, c)
	}
}

// ------------------------------------------------------------------------------
// TestReconciliation запрещает выдачу по несовпадающей сумме и повторное зачисление.
func TestReconciliation(t *testing.T) {
	c := signedContract(t)
	now := c.CreatedAt.Add(13 * time.Minute)
	if err := c.Pay(c.Amount, now); err != nil {
		t.Fatal(err)
	}
	id := c.Payments[0].RequestID
	res := Result{RequestID: id, Status: Confirmed, Amount: decimal.NewFromInt(5), BankCode: "P1", ConfirmedAt: &now}
	if err := c.ApplyResult(id, res, false, now); err != nil || c.Ticket != nil || c.Payments[0].Status != Reconcile {
		t.Fatal(c, err)
	}
	res.Amount = c.Amount
	if err := c.ApplyResult(id, res, false, now); err != nil || c.Ticket == nil {
		t.Fatal(c, err)
	}
	if err := c.Cancel("Отказ клиента", now); err != nil {
		t.Fatal(err)
	}
	if err := c.Cancel("Отказ клиента", now); err != nil || len(c.Payments[0].Refunds) != 1 || c.Ticket.Status != Void {
		t.Fatal(c, err)
	}
	rid := c.Payments[0].Refunds[0].RequestID
	res.RequestID = rid
	res.BankCode = "R1"
	for range 2 {
		if err := c.ApplyResult(rid, res, false, now); err != nil {
			t.Fatal(err)
		}
	}
	if !c.Payments[0].RefundAmount(c.Amount).IsZero() {
		t.Fatal("duplicate refund")
	}
}

// ------------------------------------------------------------------------------
// TestRefundLimit ограничивает возврат по БП-07 остатком после предыдущих выплат.
func TestRefundLimit(t *testing.T) {
	p := Payment{Operation: Operation{Amount: decimal.NewFromInt(1500)}, Refunds: []Refund{{Operation: Operation{Amount: decimal.NewFromInt(500), Status: Confirmed}}}}
	if !p.RefundAmount(decimal.NewFromInt(1200)).Equal(decimal.NewFromInt(1000)) {
		t.Fatal("refund exceeds balance")
	}
}
