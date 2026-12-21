package report

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ------------------------------------------------------------------------------
// Moscow задаёт календарные границы бюро для всех отчётов.
var Moscow = time.FixedZone("MSK", 3*3600)

// ------------------------------------------------------------------------------
// ErrQuery указывает на неверные границы или разделы отчёта.
var ErrQuery = errors.New("укажите корректный период YYYY-MM-DD и разделы RPT-02–RPT-05")

// ------------------------------------------------------------------------------
// Query задаёт полуоткрытый интервал и разделы единого снимка.
type Query struct {
	Code       string
	Start, End time.Time
	RouteID    *uuid.UUID
	Sections   []string
}

// ------------------------------------------------------------------------------
// Parse включает выбранную последнюю дату целиком по московскому времени.
func Parse(code, from, to, sections string, route *uuid.UUID) (Query, error) {
	q := Query{Code: strings.ToUpper(code), RouteID: route}
	start, e1 := time.ParseInLocation(time.DateOnly, from, Moscow)
	last, e2 := time.ParseInLocation(time.DateOnly, to, Moscow)
	if e1 != nil || e2 != nil || last.Before(start) || start.Year() < 1 || last.Year() > 9998 {
		return q, ErrQuery
	}
	q.Start, q.End = start, last.AddDate(0, 0, 1)
	all := []string{"RPT-02", "RPT-03", "RPT-04", "RPT-05"}
	switch {
	case q.Code == "RPT-06" && sections == "":
		q.Sections = all
	case q.Code == "RPT-06":
		q.Sections = strings.Split(strings.ToUpper(sections), ",")
	case slices.Contains(all, q.Code) && sections == "":
		q.Sections = []string{q.Code}
	default:
		return q, ErrQuery
	}
	for _, part := range q.Sections {
		if !slices.Contains(all, part) {
			return q, ErrQuery
		}
	}
	return q, nil
}

// ------------------------------------------------------------------------------
// Table содержит общие данные для JSON, CSV, печати и PDF.
type Table struct {
	Code    string     `json:"code"`
	Title   string     `json:"title"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// ------------------------------------------------------------------------------
// Document описывает параметры и результат сверки до выпуска сводки.
type Document struct {
	Code        string    `json:"code"`
	From        string    `json:"from"`
	To          string    `json:"to"`
	Route       string    `json:"route"`
	GeneratedAt time.Time `json:"generatedAt"`
	Sections    []string  `json:"sections"`
	Issues      []Issue   `json:"issues"`
	Tables      []Table   `json:"tables"`
}

// ------------------------------------------------------------------------------
// Issue идентифицирует спорную операцию банка.
type Issue struct {
	RequestID      uuid.UUID `json:"requestId"`
	ContractNumber int64     `json:"contractNumber"`
	Reason         string    `json:"reason"`
}

// ------------------------------------------------------------------------------
// Money описывает одну уникальную подтверждённую операцию.
type Money struct {
	ContractNumber        int64
	BankCode, Kind, Route string
	Amount                decimal.Decimal
	ConfirmedAt           time.Time
}

// ------------------------------------------------------------------------------
// Trip хранит исходные числа до группировки, включая сумму всех оценок.
type Trip struct {
	ID, RouteID                             uuid.UUID
	Route, Status                           string
	Start                                   time.Time
	Closed                                  bool
	Seats, Tickets, Present, Score, Reviews int64
	Comments                                string
}

// ------------------------------------------------------------------------------
// Load отражает пересечение назначения с отчётным интервалом.
type Load struct {
	ResourceID, TourID uuid.UUID
	Kind, Name, Route  string
	Seconds            decimal.Decimal
}

// ------------------------------------------------------------------------------
// Snapshot объединяет строки из одной транзакции чтения.
type Snapshot struct {
	At     time.Time
	Route  string
	Money  []Money
	Trips  []Trip
	Loads  []Load
	Issues []Issue
}

// ------------------------------------------------------------------------------
// table создаёт таблицу с непустыми заголовками даже при отсутствии записей.
func table(code, title string, cols ...string) Table { return Table{code, title, cols, [][]string{}} }

// ------------------------------------------------------------------------------
// add добавляет строку с текстовым представлением значений.
func (t *Table) add(values ...any) {
	row := make([]string, len(values))
	for i, v := range values {
		row[i] = fmt.Sprint(v)
	}
	t.Rows = append(t.Rows, row)
}

// ------------------------------------------------------------------------------
// ratio различает нулевое значение и отсутствие знаменателя.
func ratio(n, d, scale int64) string {
	if d == 0 {
		return "Нет данных"
	}
	return decimal.NewFromInt(n).Mul(decimal.NewFromInt(scale)).DivRound(decimal.NewFromInt(d), 2).StringFixed(2)
}

// ------------------------------------------------------------------------------
// stamp выводит время события в часовом поясе отчёта.
func stamp(t time.Time) string { return t.In(Moscow).Format("02.01.2006 15:04:05") }

// ------------------------------------------------------------------------------
// Build формирует выбранные разделы, исключая выпуск несверенной сводки.
func Build(q Query, s Snapshot) Document {
	d := Document{Code: q.Code, From: q.Start.Format(time.DateOnly), To: q.End.AddDate(0, 0, -1).Format(time.DateOnly), GeneratedAt: s.At.In(Moscow), Route: s.Route, Sections: q.Sections, Issues: s.Issues, Tables: []Table{}}
	if d.Issues == nil {
		d.Issues = []Issue{}
	}
	if q.Code == "RPT-06" && len(s.Issues) > 0 {
		return d
	}
	if q.Code == "RPT-06" {
		counts := map[string]int{}
		for _, t := range s.Trips {
			counts[t.Status]++
		}
		totals := table(q.Code, "Экскурсии по статусам", "Статус", "Экскурсии")
		totals.add("Всего", len(s.Trips))
		keys := []string{}
		for status := range counts {
			keys = append(keys, status)
		}
		slices.Sort(keys)
		for _, k := range keys {
			totals.add(k, counts[k])
		}
		d.Tables = append(d.Tables, totals)
	}
	if slices.Contains(q.Sections, "RPT-02") {
		detail := table("RPT-02", "Движение средств", "Подтверждение", "Маршрут", "Договор", "Код банка", "Операция", "Сумма, ₽")
		var income, refunds decimal.Decimal
		for _, m := range s.Money {
			kind := "Оплата"
			if m.Kind == "refund" {
				refunds = refunds.Add(m.Amount)
				kind = "Возврат"
			} else {
				income = income.Add(m.Amount)
			}
			detail.add(stamp(m.ConfirmedAt), m.Route, m.ContractNumber, m.BankCode, kind, m.Amount.StringFixed(2))
		}
		totals := table("RPT-02", "Итоги расчётов", "Поступления, ₽", "Возвраты, ₽", "Чистые поступления, ₽")
		totals.add(income.StringFixed(2), refunds.StringFixed(2), income.Sub(refunds).StringFixed(2))
		d.Tables = append(d.Tables, totals, detail)
	}
	groups := map[uuid.UUID]*Trip{}
	order := []uuid.UUID{}
	for _, t := range s.Trips {
		g := groups[t.RouteID]
		if g == nil {
			g = &Trip{Route: t.Route}
			groups[t.RouteID] = g
			order = append(order, t.RouteID)
		}
		if t.Closed {
			g.Seats += t.Seats
			g.Tickets += t.Tickets
			g.Present += t.Present
		}
		g.Score += t.Score
		g.Reviews += t.Reviews
	}
	if slices.Contains(q.Sections, "RPT-03") {
		rows := table("RPT-03", "Продажи и посещаемость", "Начало", "Маршрут", "Экскурсия", "Статус", "Лимит", "Билеты", "Явка", "Неявка", "Места, %", "Явка, %", "Оценка")
		for _, t := range s.Trips {
			present, absent, share := "Нет данных", "Нет данных", "Нет данных"
			if t.Closed {
				present = strconv.FormatInt(t.Present, 10)
				absent = strconv.FormatInt(t.Tickets-t.Present, 10)
				share = ratio(t.Present, t.Tickets, 100)
			}
			rows.add(stamp(t.Start), t.Route, t.ID, t.Status, t.Seats, t.Tickets, present, absent, ratio(t.Tickets, t.Seats, 100), share, ratio(t.Score, t.Reviews, 1))
		}
		summary := table("RPT-03", "Итоги прошедшей регистрации", "Маршрут", "Лимит", "Билеты", "Явка", "Неявка", "Места, %", "Явка, %")
		for _, id := range order {
			g := groups[id]
			summary.add(g.Route, g.Seats, g.Tickets, g.Present, g.Tickets-g.Present, ratio(g.Tickets, g.Seats, 100), ratio(g.Present, g.Tickets, 100))
		}
		d.Tables = append(d.Tables, rows, summary)
	}
	if slices.Contains(q.Sections, "RPT-04") {
		rows := table("RPT-04", "Загрузка ресурсов", "Ресурс", "Имя или номер", "UUID ресурса", "Маршрут", "Экскурсия", "Часы")
		totals := table("RPT-04", "Итого по ресурсам", "Ресурс", "Имя или номер", "UUID ресурса", "Часы")
		sums := map[uuid.UUID]decimal.Decimal{}
		var resources []Load
		for _, l := range s.Loads {
			if _, ok := sums[l.ResourceID]; !ok {
				resources = append(resources, l)
			}
			sums[l.ResourceID] = sums[l.ResourceID].Add(l.Seconds)
			rows.add(l.Kind, l.Name, l.ResourceID, l.Route, l.TourID, l.Seconds.DivRound(decimal.NewFromInt(3600), 2).StringFixed(2))
		}
		for _, l := range resources {
			totals.add(l.Kind, l.Name, l.ResourceID, sums[l.ResourceID].DivRound(decimal.NewFromInt(3600), 2).StringFixed(2))
		}
		d.Tables = append(d.Tables, rows, totals)
	}
	if slices.Contains(q.Sections, "RPT-05") {
		rows := table("RPT-05", "Отзывы по экскурсиям", "Маршрут", "Экскурсия", "Число отзывов", "Оценка", "Комментарии")
		for _, t := range s.Trips {
			rows.add(t.Route, t.ID, t.Reviews, ratio(t.Score, t.Reviews, 1), t.Comments)
		}
		totals := table("RPT-05", "Отзывы по маршрутам", "Маршрут", "Число отзывов", "Оценка")
		for _, id := range order {
			g := groups[id]
			totals.add(g.Route, g.Reviews, ratio(g.Score, g.Reviews, 1))
		}
		d.Tables = append(d.Tables, rows, totals)
	}
	return d
}
