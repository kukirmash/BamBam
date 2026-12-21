let salaryRoute = '',
  reportRoute = '',
  salaryStart = day(-30),
  salaryEnd = today
const sumBy = (items, f) => items.reduce((s, x) => s + f(x), 0)
const pct = (a, b) => (b ? Math.round((a * 1000) / b) / 10 + ' %' : 'Нет данных')
const hours = (n) => Math.floor(n / 60) + ' ч ' + pad(n % 60) + ' мин'
const rate = (r) => (r.kind === 2 ? 900 : r.kind === 3 ? 600 : 0)
const workMinutes = (t) => (t.status === done ? duration(t) : t.status === cut ? (t.workMinutes ?? 0) : 0)
const amount = (r, t) => (workMinutes(t) * rate(r)) / 60
function metrics(entries) {
  return (
    '<div class="metrics">' +
    entries
      .map(([key, v]) => '<section><small>' + esc(key) + '</small><strong>' + esc(v) + '</strong></section>')
      .join('') +
    '</div>'
  )
}
function pivot(name, labels, rows, totals) {
  const line = (values, tag = 'td') =>
    '<tr>' +
    values
      .map(
        (value) =>
          '<' +
          tag +
          '>' +
          esc(typeof value === 'number' ? value.toLocaleString('ru') : value) +
          '</' +
          tag +
          '>',
      )
      .join('') +
    '</tr>'
  return (
    '<section class="pivot"><div class="spread"><h2>' +
    esc(name) +
    '</h2>' +
    btn('csv', 'CSV ↓', 'bare', 'Скачать таблицу CSV') +
    '</div><div class="tableWrap"><table><thead>' +
    line(labels, 'th') +
    '</thead><tbody>' +
    rows.map((r) => line(r)).join('') +
    '</tbody>' +
    (totals ? '<tfoot>' + line(totals) + '</tfoot>' : '') +
    '</table></div>' +
    (!rows.length ? empty('За выбранный период данных нет') : '') +
    '</section>'
  )
}
function downloadTable(button) {
  const section = button.closest('.pivot')
  const csv = [...section.querySelectorAll('tr')]
    .map((tr) =>
      [...tr.cells]
        .map((cell) => {
          let v = cell.textContent.replace(/[\u00a0\u202f]/g, ' ')
          if (/^-?[0-9 ]+(,\d+)?$/.test(v)) v = v.replaceAll(' ', '')
          if (/^[=+@-]/.test(v) && !/^-[\d ]+/.test(v)) v = "'" + v
          return '"' + v.replaceAll('"', '""') + '"'
        })
        .join(';'),
    )
    .join('\r\n')
  const link = document.createElement('a')
  link.href = URL.createObjectURL(new Blob(['\ufeff' + csv], { type: 'text/csv;charset=utf-8' }))
  link.download = section.querySelector('h2').textContent + '.csv'
  link.click()
  setTimeout(() => URL.revokeObjectURL(link.href), 1000)
}
function periodControls(staff = false) {
  return (
    '<p class="printPeriod">' +
    (staff
      ? salaryStart + ' — ' + salaryEnd + (salaryRoute ? ' · ' + esc(route(salaryRoute).name) : '')
      : reportStart +
        ' — ' +
        reportEnd +
        ' · ' +
        (reportRoute === '' ? 'Все маршруты' : esc(route(reportRoute).name))) +
    '</p><div class="period">' +
    input('Начало периода', 'from', staff ? salaryStart : reportStart, 'date') +
    input('Конец периода', 'to', staff ? salaryEnd : reportEnd, 'date') +
    filterField('routeFilter', byRoute(), staff ? salaryRoute : reportRoute) +
    btn('periodReset', icon('reset'), '', 'Сбросить период и маршрут') +
    primary(staff ? 'salary' : 'report', 'Рассчитать') +
    '</div>'
  )
}
const sections = { cash: 'Движение средств', visits: 'Посещаемость', load: 'Загрузка', scores: 'Отзывы' }
let indicators = Object.keys(sections)
const noData = 'Нет данных'
const average = (list) =>
  list.length
    ? (sumBy(list, (b) => b.score) / list.length).toLocaleString('ru', { maximumFractionDigits: 2 })
    : noData
function reconcile(from, to, fits) {
  const events = new Map(),
    errors = [],
    contracts = new Map(db.bookings.map((b) => [b.id, b]))
  const originals = new Map(
    db.bank.filter((o) => !o.original && o.status === confirmed).map((o) => [o.code, o]),
  )
  for (const op of db.bank) {
    if (!(op.at >= from && op.at < to) || !fits(tour(op.trip))) continue
    const b = contracts.get(op.contract)
    const issue = (msg) => errors.push({ op, msg })
    if (op.status === disputed) {
      issue(op.reason)
      continue
    }
    if (op.status !== confirmed) continue
    const prior = events.get(op.code)
    if (prior) {
      if (['amount', 'contract', 'original', 'trip'].some((k) => op[k] !== prior[k]))
        issue('Разные реквизиты одного кода операции')
      continue
    }
    events.set(op.code, op)
    if (!tour(op.trip)) issue('Экскурсия не найдена')
    else if (!b || b.t !== op.trip) issue('Нет связанного договора')
    else if (op.original) {
      if (originals.get(op.original)?.contract !== b.id) issue('Не найдена исходная оплата')
    } else if (!b.issued && !b.late) issue('Нет обязательного билета')
    else if (op.amount !== kopecks(tour(b.t).price)) issue('Сумма отличается от счёта')
  }
  return { events: [...events.values()].sort((a, b) => a.at - b.at), errors }
}
function report() {
  const from = +new Date(reportStart + 'T00:00'),
    to = +new Date(day(1, reportEnd + 'T00:00') + 'T00:00')
  const fits = (t) => reportRoute === '' || t?.r === +reportRoute
  const chosen = (k) => indicators.includes(k)
  const { events, errors } = reconcile(from, to, fits)
  const control =
    periodControls() +
    '<fieldset class="indicators"><legend>Показатели</legend>' +
    Object.entries(sections)
      .map(
        ([k, v]) =>
          '<label><input type="checkbox" name="indicator" value="' +
          k +
          '" ' +
          (chosen(k) ? 'checked' : '') +
          '>' +
          v +
          '</label>',
      )
      .join('') +
    '</fieldset>'
  if (errors.length)
    return (
      heading('Сверка операций') +
      control +
      '<p>Выпуск сводки приостановлен. Проверьте документы и повторите сверку.</p>' +
      block(
        ...errors.map(({ op, msg }) =>
          row(
            op.code,
            '№ ' + op.contract,
            esc(msg),
            booking(op.contract) ? btn('book:' + op.contract, 'Договор') : '',
          ),
        ),
      ) +
      primary('report', 'Повторить сверку')
    )
  const all = sorted().filter(fits)
  const trips = all
    .filter((t) => tripDate(t) >= reportStart && tripDate(t) <= reportEnd)
    .sort((a, b) => a.r - b.r || a.status.localeCompare(b.status))
  const byRoute = [...new Set(trips.map((t) => t.r))].map((id) => [
    route(id).name,
    trips.filter((t) => t.r === id),
  ])
  const statuses = [planned, live, done, cut, off]
  const counts = (name, items) => [
    name,
    items.length,
    ...statuses.map((s) => items.filter((t) => t.status === s).length),
  ]
  const registered = new Map(trips.map((t) => [t.id, []]))
  for (const b of db.bookings) if (b.state === paid && b.issued) registered.get(b.t)?.push(b)
  function visits(items) {
    const closed = items.filter((t) => [live, cut, done].includes(t.status))
    const seats = sumBy(closed, (t) => t.cap),
      list = closed.flatMap((t) => registered.get(t.id))
    const present = list.filter((b) => b.present).length
    const scores = list.filter((b) => b.score)
    return [
      seats,
      list.length,
      present,
      list.length - present,
      pct(list.length, seats),
      pct(present, list.length),
      average(scores),
    ]
  }
  const cash = (name, ops) => {
    const income = sumBy(ops, (o) => (o.original ? 0 : o.amount)),
      refunds = sumBy(ops, (o) => (o.original ? o.amount : 0))
    return [name, income / 100, refunds / 100, (income - refunds) / 100]
  }
  const totals = visits(trips),
    balance = cash('Итого', events)
  const summary = []
  if (chosen('cash')) summary.push(['Чистые поступления', money(balance[3])])
  if (chosen('visits'))
    summary.push(['Продано на старте', totals[1]], ['Заполняемость', totals[4]], ['Явка', totals[5]])
  if (chosen('scores') && !chosen('visits')) summary.push(['Средняя оценка', totals[6]])
  let html =
    heading('Отчёты', btn('print', 'Печать / PDF')) +
    control +
    '<h2>БамБам · Сводный отчёт о работе экскурсионного бюро</h2><p>' +
    reportStart +
    ' — ' +
    reportEnd +
    ' · ' +
    (reportRoute === '' ? 'Все маршруты' : esc(route(reportRoute).name)) +
    ' · Сформирован ' +
    momentLabel(stamp()) +
    '</p>' +
    (summary.length ? metrics(summary) : '') +
    pivot(
      'Экскурсии по статусам',
      ['Маршрут', 'Всего', ...statuses],
      byRoute.map((x) => counts(...x)),
      counts('Итого', trips),
    )
  if (chosen('cash')) {
    const routes = [...new Set(events.map((o) => tour(o.trip).r))]
    html +=
      '<p>По датам подтверждения банком. Все суммы в рублях.</p>' +
      pivot(
        'Движение средств',
        ['Маршрут', 'Поступило', 'Возвращено', 'Чистые поступления'],
        routes.map((r) =>
          cash(
            route(r).name,
            events.filter((o) => tour(o.trip).r === r),
          ),
        ),
        balance,
      ) +
      '<details class="bankDetails"><summary>Банковские операции · ' +
      events.length +
      '</summary>' +
      pivot(
        'Реестр операций',
        ['Подтверждение', 'Договор', 'Экскурсия', 'Код банка', 'Исходная оплата', 'Операция', 'Сумма, ₽'],
        events.map((o) => [
          momentLabel(o.at),
          o.contract,
          o.trip,
          o.code,
          o.original || '—',
          o.original ? 'Возврат' : 'Оплата',
          o.amount / 100,
        ]),
      ) +
      '</details>'
  }
  if (chosen('visits')) {
    const columns = (values) => (chosen('scores') ? values : values.slice(0, -1))
    const labels = columns(['Лимит', 'Билеты', 'Явились', 'Неявки', 'Заполняемость', 'Явка', 'Оценка'])
    html +=
      '<p>В итоги входят только начавшиеся экскурсии с закрытой регистрацией. Для предстоящих показаны текущие продажи.</p>' +
      pivot(
        'Посещаемость по маршрутам',
        ['Маршрут', ...labels],
        byRoute.map(([name, items]) => [name, ...columns(visits(items))]),
        ['Итого', ...columns(totals)],
      ) +
      pivot(
        'Детализация экскурсий',
        ['Маршрут', 'Дата', '№', 'Статус', ...labels],
        trips.map((t) => [
          title(t),
          tripDate(t),
          t.id,
          t.status,
          ...columns(
            [off, planned].includes(t.status)
              ? [t.cap, registered.get(t.id).length, '—', '—', '—', '—', noData]
              : visits([t]),
          ),
        ]),
      )
  }
  if (chosen('load')) {
    const jobs = db.resources.flatMap((r) => {
      const list = all.filter(
        (t) => t.status !== off && team(t).includes(r.id) && t.date >= reportStart && t.date <= reportEnd,
      )
      return list.length
        ? [
            [
              r.name,
              roles[r.kind] || 'Автобус',
              list.map((t) => '№ ' + t.id).join(', '),
              hours(sumBy(list, duration)),
              sumBy(list, workMinutes),
              r.kind === 4 ? '—' : sumBy(list, (t) => amount(r, t)),
            ],
          ]
        : []
    })
    html += pivot(
      'Загрузка и начисления',
      ['Сотрудник или автобус', 'Тип', 'Экскурсии', 'Занятость', 'Учтено, мин', 'Начислено, ₽'],
      jobs,
    )
  }
  if (chosen('scores')) {
    const reviews = (items) => items.flatMap((t) => registered.get(t.id)).filter((b) => b.score)
    const scores = (items) => [reviews(items).length, average(reviews(items))]
    html +=
      pivot(
        'Оценки по маршрутам',
        ['Маршрут', 'Отзывов', 'Средняя оценка'],
        byRoute.map(([name, items]) => [name, ...scores(items)]),
        ['Итого', ...scores(trips)],
      ) +
      pivot(
        'Отзывы участников',
        ['Маршрут', 'Экскурсия', 'Отзывов', 'Средняя оценка', 'Комментарии'],
        trips.map((t) => [
          title(t),
          t.id,
          ...scores([t]),
          reviews([t])
            .filter((b) => b.text)
            .map((b) => b.score + ' ★ ' + b.text)
            .join(' • ') || '—',
        ]),
      )
  }
  return html
}
function staffAccount() {
  const r = resource(who)
  const jobs = sorted().filter(
    (t) =>
      (!salaryRoute || t.r === +salaryRoute) &&
      tripDate(t) >= salaryStart &&
      tripDate(t) <= salaryEnd &&
      team(t).includes(who) &&
      t.status !== off,
  )
  const minutes = sumBy(jobs, workMinutes),
    pay = sumBy(jobs, (t) => amount(r, t))
  return (
    heading('Личный кабинет', btn('contact', 'Изменить телефон')) +
    block(row(person(r), roles[role], esc(r.phone), badge(r.available ? 'Доступен' : 'Недоступен'))) +
    periodControls(true) +
    metrics([
      ['Ставка за час', money(rate(r))],
      ['Завершено', jobs.filter((t) => t.status === done).length],
      ['Учтено времени', hours(minutes)],
      ['Начислено', money(pay)],
    ]) +
    '<p>Учебный расчёт по дате экскурсии. За выполненную программу учитывается плановая длительность, за прерванную — минуты из отчёта гида. Начисление равно ставке за час × минуты / 60.</p>' +
    pivot(
      'Мои начисления',
      ['Дата', 'Маршрут', 'Статус', 'План, мин', 'Учтено, мин', 'Ставка, ₽/ч', 'Сумма, ₽'],
      jobs.map((t) => [
        tripDate(t) + ' · № ' + t.id,
        title(t),
        t.status,
        duration(t),
        workMinutes(t),
        rate(r),
        amount(r, t),
      ]),
      ['Итого', '', '', sumBy(jobs, duration), minutes, '', pay],
    )
  )
}
function operations() {
  const tours = sorted().filter((t) => (role === 0 ? t.incident : t.g === who && t.status !== off))
  const relevant = tours.filter((t) => t.incident || [planned, live].includes(t.status))
  return (
    heading(role ? 'Управление экскурсиями' : 'Происшествия') +
    listing(
      relevant,
      {
        incident: [
          'Происшествия',
          [
            ['open', 'Ожидают решения'],
            ['closed', 'Решённые'],
            ...(role ? [['none', 'Без происшествий']] : []),
          ],
        ],
        status: statusField(...(role ? [planned] : []), live, done, cut),
        ...dates,
      },
      tripData,
      operationRows,
      'Маршрут или описание',
    )
  )
}
function operationRows(tours) {
  const current = tours.filter((t) => t.status === live)
  const waiting = tours.filter((t) => t.status === planned)
  const history = tours.filter((t) => t.incident && t.status !== live)
  return (
    (role
      ? '<p>Откройте список группы и закройте регистрацию. Во время экскурсии здесь можно сообщить о происшествии или сдать итоговый отчёт.</p>'
      : '') +
    '<h2>Сейчас проводятся</h2>' +
    (current.length
      ? current
          .map((t) =>
            block(
              '<div class="tripFacts">' +
                summary(t) +
                tripActions(t) +
                btn(role ? 'group:' + t.id : 'tour:' + t.id, 'Открыть экскурсию') +
                '</div>',
            ),
          )
          .join('')
      : empty('Активных экскурсий нет')) +
    (waiting.length
      ? '<h2>Ожидают регистрации</h2>' +
        block(
          ...waiting.map((t) =>
            row('<div class="grow">' + summary(t) + '</div>', btn('group:' + t.id, 'Регистрация')),
          ),
        )
      : '') +
    (history.length
      ? '<h2>История происшествий</h2>' +
        block(
          ...history.map((t) =>
            row(
              '<div class="grow">' +
                summary(t) +
                '<p>' +
                esc(t.incident) +
                ' · ' +
                esc(t.decision) +
                '</p></div>',
              badge(t.status),
            ),
          ),
        )
      : '')
  )
}
