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
// reservedContract создаёт проект договора с фиксированным сроком.
func reservedContract(t *testing.T) Contract {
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
	if !c.ExpiresAt.Equal(now.Add(15 * time.Minute)) {
		t.Fatal(c.ExpiresAt)
	}
	return c
}

// ------------------------------------------------------------------------------
// TestDeadline проверяет исключительную границу и удержание места до ответа банка.
func TestDeadline(t *testing.T) {
	c := reservedContract(t)
	if c.Pay(c.Version, c.Amount, c.ExpiresAt) == nil || c.Status != Expired {
		t.Fatal(c)
	}
	c = reservedContract(t)
	if err := c.Pay(c.Version, c.Amount, c.ExpiresAt.Add(-time.Second)); err != nil {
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
	c := reservedContract(t)
	now := c.CreatedAt.Add(13 * time.Minute)
	if err := c.Pay(c.Version, c.Amount, now); err != nil {
		t.Fatal(err)
	}
	id := c.Payments[0].RequestID
	res := Result{RequestID: id, Status: Confirmed, Amount: decimal.NewFromInt(5), BankCode: "P1", ConfirmedAt: &now}
	if err := c.ApplyResult(id, res, false, now); err != nil || c.SignedAt != nil || c.Ticket != nil || c.Payments[0].Status != Reconcile {
		t.Fatal(c, err)
	}
	res.Amount = c.Amount
	if err := c.ApplyResult(id, res, false, now); err != nil || c.SignedAt == nil || !c.SignedAt.Equal(now) || c.Ticket == nil {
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

// TestPaymentSignature проверяет время подписи, повтор ответа и возврат при отмене.
func TestPaymentSignature(t *testing.T) {
	for _, scenario := range []string{"paid", "cancelled", "legacy"} {
		t.Run(scenario, func(t *testing.T) {
			c := reservedContract(t)
			now := c.CreatedAt.Add(10 * time.Minute)
			if err := c.Pay(c.Version, c.Amount, now); err != nil {
				t.Fatal(err)
			}
			if c.SignedAt != nil || c.Invoice == nil || c.Status != Awaiting {
				t.Fatal(c)
			}
			id := c.Payments[0].RequestID
			confirmed := now.Add(time.Minute)
			want := confirmed
			switch scenario {
			case "cancelled":
				if err := c.Cancel("Отказ", now); err != nil {
					t.Fatal(err)
				}
			case "legacy":
				old := now.Add(-time.Minute)
				c.SignedAt = &old
				want = old
			}
			result := Result{RequestID: id, Status: Confirmed, Amount: c.Amount, BankCode: "P1", ConfirmedAt: &confirmed}
			for range 2 {
				if err := c.ApplyResult(id, result, false, c.ExpiresAt.Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
				if c.SignedAt == nil || !c.SignedAt.Equal(want) || c.Payments[0].Receipt == nil {
					t.Fatal(c)
				}
				if scenario == "cancelled" {
					if c.Status != Cancelled || c.Ticket != nil || len(c.Payments[0].Refunds) != 1 {
						t.Fatal(c)
					}
				} else if c.Status != Paid || c.Ticket == nil {
					t.Fatal(c)
				}
			}
		})
	}
}
