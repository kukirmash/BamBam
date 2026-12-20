package transport

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"html/template"
	"strings"

	"bambam/internal/domain/identity"
	"bambam/internal/domain/report"

	"github.com/gin-gonic/gin"
	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"golang.org/x/image/font/gofont/goregular"
)

// ------------------------------------------------------------------------------
// ReportService предоставляет отчёт в выбранном срезе.
type ReportService interface {
	Generate(context.Context, identity.User, report.Query) (report.Document, error)
}

// ------------------------------------------------------------------------------
// reports формирует все представления из одинаковой модели отчёта.
func reports(s ReportService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var route *uuid.UUID
		if raw, set := c.GetQuery("routeId"); set {
			id, err := uuid.Parse(raw)
			if err != nil || id == uuid.Nil {
				problem(c, 400, "Некорректный routeId")
				return
			}
			route = &id
		}
		q, err := report.Parse(c.Param("code"), c.Query("from"), c.Query("to"), c.Query("sections"), route)
		if err != nil {
			problem(c, 400, err.Error())
			return
		}
		doc, err := s.Generate(c.Request.Context(), actor(c), q)
		if err != nil {
			bookingError(c, err)
			return
		}
		if doc.Code == "RPT-06" && len(doc.Issues) > 0 {
			c.JSON(409, doc)
			return
		}
		var buf bytes.Buffer
		switch c.DefaultQuery("format", "json") {
		case "json":
			c.JSON(200, doc)
			return
		case "csv":
			err = writeCSV(&buf, doc)
			if err == nil {
				c.Header("Content-Disposition", "attachment; filename="+doc.Code+".csv")
				c.Data(200, "text/csv; charset=utf-8", buf.Bytes())
				return
			}
		case "print":
			err = printReport.Execute(&buf, doc)
			if err == nil {
				c.Data(200, "text/html; charset=utf-8", buf.Bytes())
				return
			}
		case "pdf":
			err = writePDF(&buf, doc)
			if err == nil {
				c.Header("Content-Disposition", "attachment; filename="+doc.Code+".pdf")
				c.Data(200, "application/pdf", buf.Bytes())
				return
			}
		default:
			problem(c, 400, "Форматы отчёта — json, csv, print, pdf")
			return
		}
		fail(c, err)
	}
}

// ------------------------------------------------------------------------------
// writeCSV добавляет метку UTF-8 и экранирует пользовательские формулы таблиц.
func writeCSV(buf *bytes.Buffer, d report.Document) error {
	buf.WriteString("\ufeff")
	w := csv.NewWriter(buf)
	w.Comma = ';'
	for _, t := range d.Tables {
		for _, row := range append([][]string{{t.Title}, t.Columns}, t.Rows...) {
			cells := append([]string{}, row...)
			for i, v := range row {
				if strings.ContainsAny(firstRune(v), "=+-@") {
					cells[i] = "'" + v
				}
			}
			if err := w.Write(cells); err != nil {
				return err
			}
		}
	}
	w.Flush()
	return w.Error()
}

// ------------------------------------------------------------------------------
// firstRune находит первый значимый символ ячейки.
func firstRune(s string) string {
	for _, r := range strings.TrimSpace(s) {
		return string(r)
	}
	return ""
}

// ------------------------------------------------------------------------------
// printReport экранирует пользовательские поля перед печатью.
var printReport = template.Must(template.New("report").Parse(`<!doctype html><html lang="ru"><meta charset="utf-8">
<title>БамБам · {{.Code}}</title>
<style>@page{size:A4 landscape;margin:12mm;@bottom-right{content:"Стр. " counter(page)}}body{font:13px sans-serif;color:#142d40}table{width:100%;border-collapse:collapse;table-layout:fixed}td,th{border:1px solid #aac2d0;padding:5px;overflow-wrap:anywhere;white-space:pre-wrap}th{background:#e5f1f3}tr{break-inside:avoid}h2{break-after:avoid}</style>
<h1>БамБам · {{if eq .Code "RPT-06"}}Сводный отчёт о работе экскурсионного бюро{{else}}{{.Code}}{{end}}</h1>
<p>{{.From}} — {{.To}} · {{.Route}} · Сформирован {{.GeneratedAt.Format "02.01.2006 15:04 МСК"}}</p>
{{range .Tables}}<h2>{{.Title}}</h2><table><thead><tr>{{range .Columns}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table>{{end}}</html>`))

// ------------------------------------------------------------------------------
// writePDF переносит длинные строки и повторяет шапку таблицы на каждой странице.
func writePDF(buf *bytes.Buffer, d report.Document) error {
	p := fpdf.New("L", "mm", "A4", "")
	p.SetAutoPageBreak(false, 10)
	p.AddUTF8FontFromBytes("Go", "", goregular.TTF)
	p.SetFont("Go", "", 9)
	if p.Error() != nil {
		return p.Error()
	}
	title := "БамБам · " + d.Code
	if d.Code == "RPT-06" {
		title += " · Сводный отчёт о работе экскурсионного бюро"
	}
	p.SetFooterFunc(func() {
		p.SetXY(10, 200)
		p.SetFont("Go", "", 8)
		p.Cell(275, 5, fmt.Sprintf("Сформирован %s МСК     ·     Страница %d", d.GeneratedAt.Format("02.01.2006 15:04"), p.PageNo()))
	})
	for _, t := range d.Tables {
		width := 277 / float64(len(t.Columns))
		header := func() {
			p.AddPage()
			p.SetXY(10, 8)
			p.SetTextColor(17, 48, 68)
			p.SetFont("Go", "", 13)
			p.Cell(277, 7, title)
			p.SetXY(10, 16)
			p.SetFont("Go", "", 9)
			p.Cell(277, 6, fmt.Sprintf("%s — %s     %s     %s", d.From, d.To, shortLabel(d.Route), t.Title))
			p.SetFillColor(21, 79, 93)
			p.SetTextColor(255, 255, 255)
			p.SetFont("Go", "", 8)
			p.SetXY(10, 24)
			for _, v := range t.Columns {
				p.CellFormat(width, 8, v, "", 0, "L", true, 0, "")
			}
			p.SetTextColor(15, 35, 51)
			p.SetXY(10, 32)
		}
		header()
		for i, row := range t.Rows {
			lines := make([][]string, len(row))
			count := 1
			for j, v := range row {
				lines[j] = p.SplitText(strings.Map(func(r rune) rune {
					if r > 65535 {
						return '?'
					}
					return r
				}, v), width-1)
				count = max(count, len(lines[j]))
			}
			if i%2 == 0 {
				p.SetFillColor(232, 242, 245)
			} else {
				p.SetFillColor(249, 250, 251)
			}
			for k := 0; k < count; k++ {
				if p.GetY() > 192 {
					header()
					p.SetFillColor(232, 242, 245)
				}
				y := p.GetY()
				for _, cell := range lines {
					v := ""
					if k < len(cell) {
						v = cell[k]
					}
					p.CellFormat(width, 4.6, v, "", 0, "L", true, 0, "")
				}
				p.SetXY(10, y+4.6)
			}
		}
	}
	return p.Output(buf)
}

// ------------------------------------------------------------------------------
// shortLabel ограничивает длину реквизита в шапке PDF.
func shortLabel(s string) string {
	r := []rune(s)
	if len(r) > 60 {
		return string(r[:59]) + "…"
	}
	return s
}
