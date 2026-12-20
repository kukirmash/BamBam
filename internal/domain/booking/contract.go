package booking

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/tour"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// Статусы договора и именного билета на диаграмме состояний.
const (
	Reserved  = "Зарезервирован"
	Awaiting  = "Ожидает оплаты"
	Paid      = "Оплачен"
	Expired   = "Срок истёк"
	Cancelled = "Отменён"
	Active    = "Действует"
	Void      = "Аннулирован"
	Terms     = "До начала выезда возможна отмена с полным возвратом."
)

// ------------------------------------------------------------------------------
// Ошибки доступа и поиска документов.
var (
	ErrMissing   = errors.New("документ не найден")
	ErrForbidden = errors.New("нет доступа к документу")
	ErrProfile   = errors.New("требуется заполненный профиль совершеннолетнего клиента с паспортом")
	ErrInput     = errors.New("проверьте обязательные поля запроса")
)

// ------------------------------------------------------------------------------
// Conflict объясняет невозможность выполнить команду в текущем состоянии.
type Conflict string

// ------------------------------------------------------------------------------
// Error возвращает причину отказа.
func (e Conflict) Error() string { return string(e) }

// ------------------------------------------------------------------------------
// Passenger фиксирует данные участника на момент оформления версии.
type Passenger struct {
	FirstName  string  `json:"firstName"`
	LastName   string  `json:"lastName"`
	MiddleName *string `json:"middleName,omitempty"`
	Name       string  `json:"name"`
	Phone      string  `json:"phone"`
	BirthDate  string  `json:"birthDate"`
	Email      *string `json:"email,omitempty"`
}

// ------------------------------------------------------------------------------
// Invoice выставляется один раз при подписании договора.
type Invoice struct {
	Number         string          `json:"number"`
	ContractNumber int64           `json:"contractNumber"`
	IssuedAt       time.Time       `json:"issuedAt"`
	Amount         decimal.Decimal `json:"amount"`
}

// ------------------------------------------------------------------------------
// Ticket содержит случайный идентификатор для QR без персональных данных.
type Ticket struct {
	Number   string     `json:"number"`
	Name     string     `json:"name"`
	TourID   uuid.UUID  `json:"tourId"`
	QRCode   uuid.UUID  `json:"qrCode"`
	IssuedAt time.Time  `json:"issuedAt"`
	Status   string     `json:"status"`
	VoidedAt *time.Time `json:"voidedAt,omitempty"`
}

// ------------------------------------------------------------------------------
// Contract объединяет неизменяемые после подписания условия и историю расчётов.
type Contract struct {
	Number             int64           `json:"number"`
	Version            int             `json:"version"`
	ClientID           uuid.UUID       `json:"clientId"`
	TourID             uuid.UUID       `json:"tourId"`
	Passenger          Passenger       `json:"passenger"`
	Amount             decimal.Decimal `json:"amount"`
	CreatedAt          time.Time       `json:"createdAt"`
	ExpiresAt          time.Time       `json:"expiresAt"`
	SignedAt           *time.Time      `json:"signedAt,omitempty"`
	Status             string          `json:"status"`
	Terms              string          `json:"terms"`
	CancellationReason string          `json:"cancellationReason,omitempty"`
	Invoice            *Invoice        `json:"invoice,omitempty"`
	Ticket             *Ticket         `json:"ticket,omitempty"`
	Payments           []Payment       `json:"payments"`
}

// ------------------------------------------------------------------------------
// Reserve проверяет доступность выезда и закрепляет цену на срок резерва.
func Reserve(number int64, u identity.User, t tour.State, free int, now time.Time) (Contract, error) {
	if !t.Published || t.Status != tour.Planned || !now.Before(t.StartsAt) {
		return Contract{}, Conflict("продажи закрыты")
	}
	if free <= 0 {
		return Contract{}, Conflict("мест нет, выберите другую дату")
	}
	c := Contract{Number: number, ClientID: u.ID, TourID: t.ID, Amount: t.Price, CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute), Status: Reserved, Terms: Terms, Payments: []Payment{}}
	if err := c.Revise(u, now); err != nil {
		return Contract{}, err
	}
	return c, nil
}

// ------------------------------------------------------------------------------
// Revise обновляет снимок профиля без продления срока.
func (c *Contract) Revise(u identity.User, now time.Time) error {
	if u.ID != c.ClientID || u.Role != identity.RoleClient {
		return ErrForbidden
	}
	if c.Status != Reserved || !now.Before(c.ExpiresAt) {
		return Conflict("проект уже подписан или резерв завершён")
	}
	if !u.CanRegister(now) {
		return ErrProfile
	}
	name := u.LastName + " " + u.FirstName
	if u.MiddleName != nil {
		name += " " + *u.MiddleName
	}
	c.Passenger = Passenger{FirstName: u.FirstName, LastName: u.LastName, MiddleName: u.MiddleName, Name: strings.TrimSpace(name), Phone: u.Phone, BirthDate: u.BirthDate.Format(time.DateOnly), Email: u.Email}
	c.Version++
	return nil
}

// ------------------------------------------------------------------------------
// Expire освобождает неоплаченный резерв только после завершения банковской операции.
func (c *Contract) Expire(now time.Time) {
	if (c.Status == Reserved || c.Status == Awaiting) && !now.Before(c.ExpiresAt) && c.CancellationReason == "" && !c.Pending() {
		c.Status = Expired
	}
}

// ------------------------------------------------------------------------------
// Sign связывает подтверждение с номером, актуальной версией и временем.
func (c *Contract) Sign(version int, now time.Time) error {
	c.Expire(now)
	if c.Status != Reserved {
		return Conflict("подписание недоступно")
	}
	if c.Version != version {
		return Conflict(fmt.Sprintf("актуальная версия договора — %d", c.Version))
	}
	c.SignedAt = &now
	c.Status = Awaiting
	c.Invoice = &Invoice{fmt.Sprintf("INV-%d", c.Number), c.Number, now, c.Amount}
	return nil
}

// ------------------------------------------------------------------------------
// Cancel запоминает отказ во время оплаты и аннулирует выданный билет независимо от возврата.
func (c *Contract) Cancel(reason string, now time.Time) error {
	c.Expire(now)
	if c.Status == Expired {
		return Conflict("срок резерва истёк")
	}
	if c.Status == Cancelled {
		return nil
	}
	if c.CancellationReason == "" {
		reason = strings.TrimSpace(reason)
		if reason == "" {
			return ErrInput
		}
		c.CancellationReason = reason
	}
	if c.Pending() {
		return nil
	}
	c.Status = Cancelled
	if c.Ticket != nil {
		c.Ticket.Status = Void
		c.Ticket.VoidedAt = &now
	}
	for i := range c.Payments {
		p := &c.Payments[i]
		if p.Status == Confirmed {
			p.requestRefund(c.Amount, now)
		}
	}
	return nil
}

// ------------------------------------------------------------------------------
// Correct применяет изменения поверх текущей версии договора без изменения профиля.
func (c *Contract) Correct(profile identity.User, version int, edit identity.PersonalEdit, now time.Time) error {
	if version != c.Version {
		return Conflict(fmt.Sprintf("актуальная версия договора — %d", c.Version))
	}
	p := c.Passenger
	if p.FirstName != "" {
		profile.FirstName, profile.LastName, profile.MiddleName = p.FirstName, p.LastName, p.MiddleName
		profile.Phone, profile.Email = p.Phone, p.Email
		profile.BirthDate, _ = time.Parse(time.DateOnly, p.BirthDate)
	}
	if !edit.Apply(&profile, now) {
		return ErrProfile
	}
	return c.Revise(profile, now)
}
