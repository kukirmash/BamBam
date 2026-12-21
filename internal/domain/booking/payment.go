package booking

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// Состояния обмена с банком.
const (
	Waiting   = "Ожидает подтверждения"
	Confirmed = "Подтверждена"
	Declined  = "Отклонена"
	Reconcile = "На сверке"
)

// ------------------------------------------------------------------------------
// Operation объединяет общие реквизиты обращения в банк.
type Operation struct {
	RequestID   uuid.UUID       `json:"requestId"`
	RequestedAt time.Time       `json:"requestedAt"`
	Amount      decimal.Decimal `json:"amount"`
	Status      string          `json:"status"`
	BankCode    string          `json:"bankCode,omitempty"`
	ConfirmedAt *time.Time      `json:"confirmedAt,omitempty"`
	Reason      string          `json:"reason,omitempty"`
}

// ------------------------------------------------------------------------------
// Payment хранит результат одной попытки оплаты счёта.
type Payment struct {
	Simulation string `json:"simulation,omitempty"`
	Operation
	Receipt *Receipt `json:"receipt,omitempty"`
	Refunds []Refund `json:"refunds"`
}

// ------------------------------------------------------------------------------
// Receipt подтверждает единственное зачисление по платежу.
type Receipt struct {
	Number   string          `json:"number"`
	IssuedAt time.Time       `json:"issuedAt"`
	BankCode string          `json:"bankCode"`
	Amount   decimal.Decimal `json:"amount"`
}

// ------------------------------------------------------------------------------
// Refund связывает возврат с банковским кодом исходного списания.
type Refund struct {
	Operation
	OriginalCode   string `json:"originalCode"`
	AbsenceChecked bool   `json:"absenceChecked"`
}

// ------------------------------------------------------------------------------
// Result поступает только от доверенного банковского адаптера.
type Result struct {
	RequestID      uuid.UUID       `json:"requestId"`
	Amount         decimal.Decimal `json:"amount"`
	Status         string          `json:"status"`
	BankCode       string          `json:"bankCode"`
	ConfirmedAt    *time.Time      `json:"confirmedAt"`
	Reason         string          `json:"reason"`
	AbsenceChecked bool            `json:"absenceChecked"`
}

// ------------------------------------------------------------------------------
// startOperation закрепляет неизменный ключ запроса до обращения к банку.
func startOperation(amount decimal.Decimal, now time.Time) Operation {
	return Operation{RequestID: uuid.New(), RequestedAt: now, Amount: amount, Status: Waiting}
}

// ------------------------------------------------------------------------------
// Pending исключает повторное списание до получения однозначного результата.
func (c Contract) Pending() bool {
	if len(c.Payments) == 0 {
		return false
	}
	status := c.Payments[len(c.Payments)-1].Status
	return status == Waiting || status == Reconcile
}

// ------------------------------------------------------------------------------
// Pay принимает только полную сумму и сохраняет незавершённую попытку при повторе.
func (c *Contract) Pay(version int, amount decimal.Decimal, now time.Time) error {
	c.Expire(now)
	if (c.Status != Reserved && c.Status != Awaiting) || c.CancellationReason != "" {
		return Conflict("оплата недоступна")
	}
	if version != c.Version {
		return Conflict(fmt.Sprintf("актуальная версия договора — %d", c.Version))
	}
	if !validAmount(amount) || !amount.Equal(c.Amount) {
		return Conflict("сумма счёта — " + c.Amount.StringFixed(2))
	}
	if c.Pending() {
		return nil
	}
	if c.Status == Reserved {
		c.Invoice = &Invoice{fmt.Sprintf("INV-%d", c.Number), c.Number, now, c.Amount}
		c.Status = Awaiting
	}
	c.Payments = append(c.Payments, Payment{Operation: startOperation(amount, now), Refunds: []Refund{}})
	return nil
}

// ------------------------------------------------------------------------------
// validAmount ограничивает точность и порядок до сравнения денежных сумм.
func validAmount(a decimal.Decimal) bool {
	return a.IsPositive() && a.Exponent() >= -2 && a.Exponent() <= 10
}

// ------------------------------------------------------------------------------
// RefundAmount ограничивает выплату остатком подтверждённого платежа.
func (p Payment) RefundAmount(due decimal.Decimal) decimal.Decimal {
	left := p.Amount
	for _, r := range p.Refunds {
		if r.Status == Confirmed {
			left = left.Sub(r.Amount)
		}
	}
	return decimal.Max(decimal.Zero, decimal.Min(due, left))
}

// ------------------------------------------------------------------------------
// requestRefund создаёт запрос только при положительной сумме.
func (p *Payment) requestRefund(due decimal.Decimal, now time.Time) {
	amount := p.RefundAmount(due)
	if amount.IsPositive() {
		p.Refunds = append(p.Refunds, Refund{Operation: startOperation(amount, now), OriginalCode: p.BankCode})
	}
}

// ------------------------------------------------------------------------------
// RetryRefund разрешает администратору единственный повтор после сверки с банком.
func (c *Contract) RetryRefund(id uuid.UUID, now time.Time) error {
	for i := range c.Payments {
		p := &c.Payments[i]
		if len(p.Refunds) == 1 {
			r := p.Refunds[0]
			if r.RequestID == id && r.Status == Declined && r.AbsenceChecked {
				p.requestRefund(c.Amount, now)
				return nil
			}
		}
	}
	return Conflict("повтор недоступен до сверки либо уже использован")
}

// ------------------------------------------------------------------------------
// ApplyResult проверяет реквизиты и выдаёт документы только при первом подтверждении.
func (c *Contract) ApplyResult(id uuid.UUID, res Result, duplicateCode bool, now time.Time) error {
	for i := range c.Payments {
		p := &c.Payments[i]
		for j := range p.Refunds {
			r := &p.Refunds[j]
			if r.RequestID != id {
				continue
			}
			wasDeclined := r.Status == Declined
			if err := r.apply(res, duplicateCode); err != nil {
				return err
			}
			if wasDeclined && r.Status == Declined && res.Status == Declined && res.AbsenceChecked {
				r.AbsenceChecked = true
			}
			return nil
		}
		if p.RequestID != id {
			continue
		}
		if err := p.apply(res, duplicateCode); err != nil {
			return err
		}
		if p.Status == Confirmed && p.Receipt == nil {
			// Сохраняем дату у договоров, подписанных по прежним правилам.
			if c.SignedAt == nil {
				signed := *p.ConfirmedAt
				c.SignedAt = &signed
			}
			p.Receipt = &Receipt{fmt.Sprintf("REC-%d", c.Number), *p.ConfirmedAt, p.BankCode, p.Amount}
			if c.CancellationReason == "" {
				c.Status = Paid
				c.Ticket = &Ticket{fmt.Sprintf("T-%d", c.Number), c.Passenger.Name, c.TourID, uuid.New(), now, Active, nil}
			}
		}
		if c.CancellationReason != "" && !c.Pending() {
			return c.Cancel(c.CancellationReason, now)
		}
		c.Expire(now)
		return nil
	}
	return ErrMissing
}

// ------------------------------------------------------------------------------
// apply сохраняет первую окончательную операцию и направляет расхождения на сверку.
func (o *Operation) apply(r Result, duplicateCode bool) error {
	mismatch := r.RequestID != o.RequestID || !validAmount(r.Amount) || !r.Amount.Equal(o.Amount) || duplicateCode
	if o.Status == Confirmed || o.Status == Declined {
		if mismatch || o.Status != r.Status || o.BankCode != r.BankCode {
			return Conflict("противоречивый ответ банка")
		}
		return nil
	}
	if mismatch {
		o.Status = Reconcile
		o.Reason = "расхождение кода запроса, суммы или кода операции"
		return nil
	}
	switch r.Status {
	case Confirmed:
		if strings.TrimSpace(r.BankCode) == "" || r.ConfirmedAt == nil || r.ConfirmedAt.Before(o.RequestedAt) {
			return ErrInput
		}
		o.ConfirmedAt = r.ConfirmedAt
		o.BankCode = r.BankCode
		o.Reason = ""
	case Declined:
		if strings.TrimSpace(r.Reason) == "" {
			return ErrInput
		}
		o.Reason = r.Reason
	case Waiting:
		return nil
	default:
		return ErrInput
	}
	o.Status = r.Status
	return nil
}

// ------------------------------------------------------------------------------
// Request представляет исходящую операцию без персональных данных клиента.
type Request struct {
	RequestID      uuid.UUID       `json:"requestId"`
	ContractNumber int64           `json:"contractNumber"`
	Kind           string          `json:"kind"`
	Amount         decimal.Decimal `json:"amount"`
	OriginalCode   string          `json:"originalCode,omitempty"`
	RequestedAt    time.Time       `json:"requestedAt"`
	Status         string          `json:"status"`
	Discrepancy    string          `json:"discrepancy,omitempty"`
}
