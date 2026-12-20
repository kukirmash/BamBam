package main

import (
	"context"
	"fmt"
	"time"

	"bambam/internal/domain/booking"
	"bambam/internal/domain/catalog"
	"bambam/internal/domain/identity"
	"bambam/internal/domain/review"
	"bambam/internal/domain/tour"
	"bambam/internal/repository"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ------------------------------------------------------------------------------
// trips формирует недавнюю историю и двухнедельное расписание относительно дня запуска.
func (s *seed) trips(ctx context.Context, tx *gorm.DB) {
	day := time.Date(s.now.Year(), s.now.Month(), s.now.Day(), 0, 0, 0, 0, s.now.Location())
	for i := 0; i < 36; i++ {
		offset := i - 20
		hour := []int{10, 12, 15, 11, 9, 13, 16, 14}[i%8]
		at := day.AddDate(0, 0, offset).Add(time.Duration(hour) * time.Hour)
		if offset == 0 {
			at = s.now.Add(110 * time.Minute).Truncate(15 * time.Minute)
		}
		s.trip(ctx, tx, i, offset, at)
	}
	// Демонстрационные события не должны уходить во внешний канал.
	must(tx.Exec(`UPDATE notifications SET webhook_at=now() WHERE tour_id IN
 (SELECT tour_id FROM change_log WHERE actor='seed:spb-v1' AND kind='tour')`).Error)
}

// ------------------------------------------------------------------------------
// trip создаёт выезд, решения сотрудников, продажи, явку и итоговый отчёт.
func (s *seed) trip(ctx context.Context, tx *gorm.DB, i, day int, start time.Time) {
	idx := i % len(routes)
	r := routes[idx]
	plan := tour.Plan{RouteID: s.routes[idx], MeetingPointID: s.points[r.stops[0]], StartsAt: start, EndsAt: start.Add(time.Duration(r.minutes) * time.Minute), Price: decimal.NewFromInt(int64(r.price)), SeatLimit: 14, GuideID: s.guides[(i+i/8)%4]}
	format := catalog.RouteWalking
	if r.bus {
		format = catalog.RouteBus
		j := (i + i/8) % 3
		plan.DriverID = &s.drivers[j]
		plan.BusID = &s.buses[j]
		plan.SeatLimit = []int32{18, 22, 28}[j]
		plan.PickupPlace = new(points[r.stops[0]].name + ", остановка экскурсионных автобусов")
		plan.PickupAt = new(start.Add(-20 * time.Minute))
	}
	item, err := tour.Schedule(uuid.New(), plan, format)
	must(err)
	state := item.Snapshot()
	must(tx.Table("tours").Create(&state).Error)
	id := state.ID
	if day != 12 && day != 15 {
		must(item.Approve(plan.GuideID, true))
		must(tx.Exec("UPDATE tours SET guide_approval='accepted',published=? WHERE id=?", item.Snapshot().Published, id).Error)
		if r.bus && day != 10 {
			must(item.Approve(*plan.DriverID, true))
			must(tx.Exec("UPDATE tours SET driver_approval='accepted',published=true WHERE id=?", id).Error)
		}
	}
	state = item.Snapshot()
	if !state.Published {
		s.notice(tx, id, plan.GuideID, "Назначен новый выезд. Проверьте расписание и подтвердите участие.", s.now.Add(-time.Hour))
		if r.bus {
			s.notice(tx, id, *plan.DriverID, "Новый рейс. Подтвердите участие.", s.now.Add(-time.Hour))
		}
		return
	}
	completed := day < 0 && day != -4 && day != -9
	cancelled := day == -4
	count := 5 + (i*7)%9
	if r.bus {
		count += 4
	}
	if day >= 0 {
		count = 1 + (i*5)%8
	}
	if day == 0 {
		count = 9
	}
	if cancelled {
		count = 4
	}
	if day > 0 {
		s.notice(tx, id, plan.GuideID, "Выезд согласован. Продажи открыты.", s.now.Add(-time.Duration(i)*time.Minute))
	}
	if day >= 0 {
		s.notice(tx, id, plan.GuideID, "Сбор группы. "+r.name, start.Add(-time.Hour))
		if r.bus {
			s.notice(tx, id, *plan.DriverID, "Подача автобуса. "+*plan.PickupPlace, plan.PickupAt.Add(-time.Hour))
		}
	}
	for j := 0; j < count; j++ {
		k := (i*9 + j*3) % len(s.clients)
		if day >= 0 {
			k = (day*3 + j) % len(s.clients)
		}
		client := s.clients[k]
		when := start.Add(-time.Duration(28+(i*13+j*7)%90) * time.Hour)
		if day >= 0 {
			when = s.now.Add(-time.Duration(4+j*3+day%7) * time.Hour)
		}
		mode := "paid"
		switch {
		case cancelled || j == count-1 && i%5 == 1:
			mode = "cancel"
		case j == count-1 && i%7 == 2:
			mode = "expired"
		case day == 1 && j == 0:
			mode = "draft"
			when = s.now
		case day == 2 && j == 0:
			mode = "signed"
			when = s.now.Add(-4 * time.Minute)
		}
		c := s.contract(tx, client, state, when, mode, j == 1 && i%3 == 0)
		if c.Status != booking.Paid {
			continue
		}
		if day >= 0 {
			must(tx.Exec("INSERT INTO notifications(event_key,tour_id,user_id,message,available_at,webhook_at) VALUES(?,?,?,?,?,now())", fmt.Sprintf("reminder-ticket-%d", c.Number), id, client.ID, "Сбор у точки "+points[r.stops[0]].name, start.Add(-time.Hour)).Error)
			continue
		}
		if (j+i)%11 == 0 {
			continue
		}
		must(tx.Exec("INSERT INTO attendance(tour_id,client_id,guide_id,result,marked_at,contract_number) VALUES(?,?,?,'Присутствовал',?,?)", id, client.ID, plan.GuideID, start.Add(-time.Duration(3+j)*time.Minute), c.Number).Error)
	}
	if day >= 0 {
		return
	}
	repo := repository.NewTourRepository(tx)
	if cancelled {
		must(repo.ChangeStatus(ctx, id, func(t *tour.Tour) error {
			return t.Cancel("Ограничение движения из-за сильного ветра")
		}))
		return
	}
	must(repo.ChangeStatus(ctx, id, func(t *tour.Tour) error { return t.Start(plan.GuideID, start) }))
	must(tx.Exec("UPDATE attendance SET marked_at=? WHERE tour_id=? AND result='Не явился'", start, id).Error)
	if day == -9 || day == -6 || day == -2 {
		note := map[int]string{-9: "Из-за гололёда проход к набережной закрыт. Группа вернулась к месту сбора.", -6: "Часть тротуара перекрыта. Группа прошла по противоположной стороне улицы.", -2: "Задержка движения на десять минут из-за дорожных работ."}[day]
		must(tx.Exec("INSERT INTO incidents(id,tour_id,guide_id,reported_by,occurred_at,description) VALUES(?,?,?,?,?,?)", uuid.New(), id, plan.GuideID, plan.GuideID, start.Add(42*time.Minute), note).Error)
	}
	result, end, reason, deviation := tour.Completed, plan.EndsAt, "", ""
	if !completed {
		result, end, reason = tour.Interrupted, start.Add(55*time.Minute), "Гололёд и закрытие прохода к набережной"
	}
	if day == -6 {
		deviation = "Обход ограждения по другой стороне улицы"
	}
	if day == -2 {
		end = end.Add(10 * time.Minute)
		deviation = "Задержка в пути на 10 минут"
	}
	must(repo.ChangeStatus(ctx, id, func(t *tour.Tour) error { return t.Finish(plan.GuideID, result, reason, deviation, end) }))
	if completed {
		s.reviews(ctx, tx, id, end, idx, i)
	}
}

// ------------------------------------------------------------------------------
// notice планирует напоминание либо оставляет сообщение в учебном кабинете.
func (s *seed) notice(tx *gorm.DB, trip, user uuid.UUID, message string, at time.Time) {
	key := uuid.NewString()
	if at.After(s.now) {
		kind := "ticket"
		for _, g := range s.guides {
			if user == g {
				kind = "guide"
			}
		}
		for _, d := range s.drivers {
			if user == d {
				kind = "driver"
			}
		}
		key = "reminder-" + kind + "-" + key
	}
	must(tx.Exec("INSERT INTO notifications(event_key,tour_id,user_id,message,available_at,webhook_at) VALUES(?,?,?,?,?,now())", key, trip, user, message, at).Error)
}

// ------------------------------------------------------------------------------
// reviews публикует отзывы только присутствовавших клиентов через штатную проверку.
func (s *seed) reviews(ctx context.Context, tx *gorm.DB, id uuid.UUID, end time.Time, idx, i int) {
	notes := []string{
		"Понравилось, как гид связал историю колонны и Зимнего дворца. У моста хватило времени на снимки.",
		"Много раз проходила мимо Казанского собора, а про устройство колоннады узнала впервые.",
		"Особенно запомнились арки Толстовского дома. Хорошо, что группа небольшая.",
		"После прогулки захотелось перечитать роман. Очень помогли старые планы кварталов.",
		"В Петергоф поехали впервые. Удобно, что всё сразу объяснили про зимний маршрут.",
		"Лучшая остановка была у крепости. С другого берега центр выглядит совсем иначе.",
		"Интересно было сравнить старые фотографии мостов с тем, что видишь из окна.",
		"Спокойный темп, хорошо слышно гида. По пути успели рассмотреть детали фасадов.",
	}
	extra := []string{"В конце хотелось ещё минут десять на вопросы.", "На первой остановке было шумно, потом всё слышно отлично.", "Удобное место встречи, начали вовремя.", "Брали с собой родителей, темп всем подошёл.", "Остановок для фотографий хватило.", "Гид поделился хорошим списком книг.", "На ветру не хватило короткой паузы на чай.", "Понравился рассказ о жизни горожан."}
	var ids []uuid.UUID
	must(tx.Table("attendance").Where("tour_id=? AND result='Присутствовал'", id).Order("contract_number").Limit(2+i%3).Pluck("client_id", &ids).Error)
	for j, client := range ids {
		comment := ""
		if j == 0 && i < 8 {
			comment = notes[idx]
		} else if j == 1 && i < 8 {
			comment = extra[idx]
		}
		rating := []int{5, 4, 5, 5, 4, 5, 3, 5, 5}[(i+j*2)%9]
		if comment != "" {
			rating = 5
			if j == 1 {
				rating = 4
			}
		}
		_, err := repository.NewReviewRepository(tx).Publish(ctx, client, id, nil, func(status tour.Status, present bool) (review.Review, error) {
			return review.Publish(client, id, status, present, review.Changes{Rating: &rating, Text: &comment}, end.Add(time.Duration(45+63*j)*time.Minute))
		})
		must(err)
	}
}

// ------------------------------------------------------------------------------
// contract проводит проект через подписание и модель тестовой оплаты без обращения к банку.
func (s *seed) contract(tx *gorm.DB, u identity.User, t tour.State, when time.Time, mode string, retry bool) booking.Contract {
	var n int64
	must(tx.Raw("SELECT nextval('contracts_number_seq')").Scan(&n).Error)
	c, err := booking.Reserve(n, u, t, 1, when)
	must(err)
	must(tx.Exec(`INSERT INTO contracts(number,tour_id,client_id,expires_at,document,passport_series,passport_number)
 SELECT ?,?,user_id,?,?::jsonb,passport_series,passport_number FROM clients WHERE user_id=?`, n, t.ID, c.ExpiresAt, jsonText(c), u.ID).Error)
	save := func() { must(tx.Exec("UPDATE contracts SET document=?::jsonb WHERE number=?", jsonText(c), n).Error) }
	if mode == "draft" {
		return c
	}
	if mode == "expired" {
		c.Expire(when.Add(16 * time.Minute))
		save()
		return c
	}
	if retry {
		must(c.Revise(u, when.Add(time.Minute)))
		save()
	}
	must(c.Sign(c.Version, when.Add(3*time.Minute)))
	save()
	if mode == "signed" {
		return c
	}
	settle := func(op booking.Operation, kind, original string, decline bool) {
		at := op.RequestedAt.Add(23 * time.Second)
		res := booking.Result{RequestID: op.RequestID, Amount: op.Amount, Status: booking.Confirmed, BankCode: "demo-" + op.RequestID.String(), ConfirmedAt: &at}
		if decline {
			res.Status = booking.Declined
			res.Reason = "Превышен лимит тестовой карты"
			res.BankCode = ""
			res.ConfirmedAt = nil
		}
		must(tx.Exec("INSERT INTO bank_requests(request_id,contract_number,kind,original_code,amount,requested_at,status) VALUES(?,?,?,?,?,?,?)", op.RequestID, n, kind, original, op.Amount, op.RequestedAt, booking.Waiting).Error)
		must(c.ApplyResult(op.RequestID, res, false, at))
		must(tx.Exec("UPDATE bank_requests SET status=?,bank_code=nullif(?,''),confirmed_at=? WHERE request_id=?", res.Status, res.BankCode, res.ConfirmedAt, op.RequestID).Error)
		save()
	}
	if retry {
		must(c.Pay(c.Amount, when.Add(4*time.Minute)))
		save()
		settle(c.Payments[0].Operation, "payment", "", true)
	}
	must(c.Pay(c.Amount, when.Add(6*time.Minute)))
	p := &c.Payments[len(c.Payments)-1]
	p.Simulation = "approved"
	save()
	settle(p.Operation, "payment", "", false)
	if mode == "cancel" {
		reason := "Изменились планы поездки"
		if t.StartsAt.In(s.now.Location()).Format(time.DateOnly) == s.now.AddDate(0, 0, -4).Format(time.DateOnly) {
			reason = "Отмена выезда из-за сильного ветра"
		}
		must(c.Cancel(reason, when.Add(2*time.Hour)))
		save()
		settle(p.Refunds[0].Operation, "refund", p.BankCode, false)
	}
	return c
}
