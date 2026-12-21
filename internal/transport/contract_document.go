package transport

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"bambam/internal/domain/booking"
	"github.com/gin-gonic/gin"
	"github.com/go-pdf/fpdf"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

type contractPart struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}
type contractPaper struct {
	Title string         `json:"title"`
	Meta  string         `json:"meta"`
	Parts []contractPart `json:"parts"`
}

// makePaper задаёт единое содержание для экрана, печати и PDF.
func makePaper(c booking.Contract, trip booking.Departure) contractPaper {
	zone := time.FixedZone("MSK", 3*3600)
	stamp := func(v time.Time) string { return v.In(zone).Format("02.01.2006 в 15:04") }
	title := "Договор"
	confirmation := "Договор не подписан."
	if c.SignedAt != nil {
		confirmation = fmt.Sprintf("Клиент подтвердил версию %d договора № %d %s.", c.Version, c.Number, stamp(*c.SignedAt))
	} else if c.Status == booking.Reserved || c.Status == booking.Awaiting {
		title = "Проект договора"
		confirmation = "Оплата означает согласие с условиями договора. Договор считается подписанным после подтверждения полной оплаты банком. Срок резерва до " + stamp(c.ExpiresAt) + "."
	}
	p := contractPaper{
		Title: fmt.Sprintf("%s № %d", title, c.Number),
		Meta:  fmt.Sprintf("Составлен %s   ·   Версия %d   ·   %s", stamp(c.CreatedAt), c.Version, c.Status),
	}
	add := func(name string, lines ...string) {
		p.Parts = append(p.Parts, contractPart{fmt.Sprintf("%d. %s", len(p.Parts)+1, name), lines})
	}
	person := c.Passenger
	birth := person.BirthDate
	if d, err := time.Parse(time.DateOnly, birth); err == nil {
		birth = d.Format("02.01.2006")
	}
	contacts := "Телефон " + person.Phone
	if person.Email != nil && *person.Email != "" {
		contacts += "   ·   " + *person.Email
	}
	add("Стороны договора", "Исполнитель — экскурсионное бюро «БамБам».", "Клиент — "+person.Name+", дата рождения "+birth+".", contacts)
	kind := "пешеходной"
	if trip.Format == "BUS" {
		kind = "автобусной"
	}
	end := trip.EndsAt.In(zone).Format("15:04")
	if trip.StartsAt.In(zone).Format(time.DateOnly) != trip.EndsAt.In(zone).Format(time.DateOnly) {
		end = stamp(trip.EndsAt)
	}
	add("Предмет договора", "Бюро организует участие клиента в "+kind+" экскурсии «"+trip.Route+"» для одного человека.",
		"По текущему расписанию начало "+stamp(trip.StartsAt)+", окончание "+end+".", "Место сбора — "+trip.MeetingPoint+".")
	amount := strings.Replace(c.Amount.StringFixed(2), ".", ",", 1)
	payment := []string{"Стоимость участия — " + amount + " руб.", c.Terms}
	if c.Invoice != nil {
		payment = append(payment, "Счёт № "+c.Invoice.Number+" от "+stamp(c.Invoice.IssuedAt)+".")
	}
	for _, op := range c.Payments {
		if r := op.Receipt; r != nil {
			payment = append(payment, "Квитанция № "+r.Number+" от "+stamp(r.IssuedAt)+".")
		}
	}
	if c.CancellationReason != "" {
		payment = append(payment, "Причина отмены — "+c.CancellationReason)
	}
	add("Стоимость и условия отмены", payment...)
	add("Подтверждение клиента", confirmation)
	return p
}

func (h bookingHandler) contractDocument(pdf bool) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		n, ok := contractNumber(ctx)
		if !ok {
			return
		}
		c, t, err := h.bookings.ContractDocument(ctx.Request.Context(), actor(ctx), n)
		if err != nil {
			bookingError(ctx, err)
			return
		}
		paper := makePaper(c, t)
		ctx.Header("Cache-Control", "private, no-store")
		if !pdf {
			ctx.JSON(200, struct {
				contractView
				Paper contractPaper `json:"paper"`
			}{viewContract(c), paper})
			return
		}
		var buf bytes.Buffer
		if err := writeContractPDF(&buf, paper); err != nil {
			fail(ctx, err)
			return
		}
		ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=contract-%d-v%d.pdf", c.Number, c.Version))
		ctx.Data(200, "application/pdf", buf.Bytes())
	}
}

func writeContractPDF(buf *bytes.Buffer, paper contractPaper) error {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetMargins(20, 19, 20)
	p.SetAutoPageBreak(true, 22)
	p.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	p.AddUTF8FontFromBytes("Go", "B", gobold.TTF)
	p.SetTitle(paper.Title, true)
	p.SetDrawColor(184, 198, 219)
	p.SetFooterFunc(func() {
		p.SetY(-17)
		p.Line(20, p.GetY(), 190, p.GetY())
		p.SetFont("Go", "", 9)
		p.SetTextColor(72, 88, 112)
		p.CellFormat(130, 10, paper.Title+"   ·   Время указано по Москве (UTC+3).", "", 0, "L", false, 0, "")
		p.CellFormat(40, 10, fmt.Sprintf("Стр. %d", p.PageNo()), "", 0, "R", false, 0, "")
	})
	p.AddPage()
	p.SetTextColor(32, 79, 194)
	p.SetFont("Go", "B", 17)
	p.CellFormat(55, 10, "БамБам", "", 0, "L", false, 0, "")
	p.SetFont("Go", "", 10)
	p.CellFormat(115, 10, "Экскурсионное бюро", "", 1, "R", false, 0, "")
	p.Line(20, p.GetY()+2, 190, p.GetY()+2)
	p.Ln(10)
	p.SetTextColor(23, 36, 61)
	p.SetFont("Go", "B", 21)
	p.CellFormat(0, 11, paper.Title, "", 1, "C", false, 0, "")
	p.SetFont("Go", "", 12)
	p.CellFormat(0, 7, "на оказание экскурсионных услуг", "", 1, "C", false, 0, "")
	p.Ln(4)
	p.SetFont("Go", "", 10)
	p.MultiCell(0, 6, paper.Meta, "", "C", false)
	for _, part := range paper.Parts {
		if p.GetY() > 249 {
			p.AddPage()
		}
		p.Ln(7)
		p.SetFont("Go", "B", 13)
		p.MultiCell(0, 8, part.Title, "", "L", false)
		p.SetFont("Go", "", 11)
		for _, line := range part.Lines {
			p.MultiCell(0, 6.4, line, "", "L", false)
		}
	}
	return p.Output(buf)
}
