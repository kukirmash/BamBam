let salaryRoute = '',
  reportRoute = '',
  salaryStart = day(-30),
  salaryEnd = today
const sumBy = (items, f) => items.reduce((s, x) => s + f(x), 0)
const pct = (a, b) => (b ? Math.round((a * 1000) / b) / 10 + ' %' : '—')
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
          if (/^[-0-9 ]+$/.test(v)) v = v.replaceAll(' ', '')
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
function report() {
  const inPeriod = (d) => d >= reportStart && d <= reportEnd
  const fits = (t) => reportRoute === '' || t.r === +reportRoute
  const tours = sorted().filter((t) => fits(t) && inPeriod(t.date))
  const paidOps = [],
    returned = []
  for (const b of db.bookings) {
    const t = tour(b.t)
    if (!fits(t)) continue
    if (b.payment && inPeriod(day(0, b.payment))) paidOps.push(t)
    if (b.refund && inPeriod(day(0, b.refund))) returned.push(t)
  }
  const financeRow = (name, ps, rs) => {
    const income = sumBy(ps, (t) => t.price),
      out = sumBy(rs, (t) => t.price)
    return [name, ps.length, income, rs.length, out, income - out]
  }
  const totals = financeRow('Итого', paidOps, returned)
  const financial = db.routes
    .filter((r) => [...paidOps, ...returned].some((t) => t.r === r.id))
    .map((r) =>
      financeRow(
        r.name,
        paidOps.filter((t) => t.r === r.id),
        returned.filter((t) => t.r === r.id),
      ),
    )
  const unique = [...new Set(tours.map((t) => t.r))]
  function visitRow(name, items) {
    const active = items.filter((t) => t.status !== off)
    const closed = active.filter((t) => [live, cut, done].includes(t.status))
    const seats = sumBy(active, (t) => t.cap),
      sold = sumBy(active, (t) => tickets(t).length)
    const group = closed.flatMap(tickets),
      present = group.filter((b) => b.present).length
    const scores = group.filter((b) => b.score)
    return [
      name,
      items.length,
      items.filter((t) => t.status === off).length,
      sold,
      seats,
      pct(sold, seats),
      closed.length ? present : '—',
      closed.length ? group.length - present : '—',
      pct(present, group.length),
      scores.length ? (sumBy(scores, (b) => b.score) / scores.length).toFixed(2) : '—',
    ]
  }
  const visitTotals = visitRow('Итого', tours)
  const resources = db.resources
    .map((r) => {
      const jobs = tours.filter((t) => t.status !== off && team(t).includes(r.id))
      return {
        r,
        jobs,
        plan: sumBy(jobs, duration),
        actual: sumBy(jobs, workMinutes),
        pay: sumBy(jobs, (t) => amount(r, t)),
      }
    })
    .filter((x) => x.jobs.length)
  return (
    heading('Отчёты', btn('print', 'Печать / PDF')) +
    periodControls() +
    metrics([
      ['Чистые поступления', money(totals[5])],
      ['Продано билетов', visitTotals[3]],
      ['Заполняемость', visitTotals[5]],
      ['Явка', visitTotals[8]],
    ]) +
    '<p>По датам подтверждения банком. Денежные суммы в рублях.</p>' +
    pivot(
      'Движение средств',
      ['Маршрут', 'Оплат', 'Поступило', 'Возвратов', 'Возвращено', 'Чистые поступления'],
      financial,
      totals,
    ) +
    '<p>По датам выезда. Явка учитывается после закрытия регистрации. Отменённые выезды исключены из расчёта мест и загрузки.</p>' +
    pivot(
      'Посещаемость по маршрутам',
      ['Маршрут', 'Выезды', 'Отмены', 'Билеты', 'Места', 'Заполнение', 'Явились', 'Неявки', 'Явка', 'Оценка'],
      unique.map((id) =>
        visitRow(
          route(id).name,
          tours.filter((t) => t.r === id),
        ),
      ),
      visitTotals,
    ) +
    pivot(
      'Детализация выездов',
      ['Дата', 'Маршрут', 'Статус', 'Билеты', 'Явились', 'Неявки', 'Оценка'],
      tours.map((t) => {
        const v = visitRow('', [t])
        return [t.date + ' ' + t.start, title(t), t.status, v[3], v[6], v[7], v[9]]
      }),
    ) +
    pivot(
      'Загрузка и начисления',
      ['Сотрудник или автобус', 'Тип', 'Выезды', 'План, мин', 'Учтено, мин', 'Начислено, ₽'],
      resources.map((x) => [
        x.r.name,
        roles[x.r.kind] || 'Автобус',
        x.jobs.length,
        x.plan,
        x.actual,
        x.r.kind === 4 ? '—' : x.pay,
      ]),
      [
        'Итого по назначениям',
        '',
        sumBy(resources, (x) => x.jobs.length),
        sumBy(resources, (x) => x.plan),
        sumBy(resources, (x) => x.actual),
        sumBy(resources, (x) => x.pay),
      ],
    )
  )
}
function staffAccount() {
  const r = resource(who)
  const jobs = sorted().filter(
    (t) =>
      (!salaryRoute || t.r === +salaryRoute) &&
      t.date >= salaryStart &&
      t.date <= salaryEnd &&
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
    '<p>Учебный расчёт по дате выезда. За выполненную программу учитывается плановая длительность, за прерванную — минуты из отчёта гида. Начисление равно ставке за час × минуты / 60.</p>' +
    pivot(
      'Мои начисления',
      ['Дата', 'Маршрут', 'Статус', 'План, мин', 'Учтено, мин', 'Сумма, ₽'],
      jobs.map((t) => [
        t.date + ' ' + t.start,
        title(t),
        t.status,
        duration(t),
        workMinutes(t),
        amount(r, t),
      ]),
      ['Итого', '', '', sumBy(jobs, duration), minutes, pay],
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
                btn(role ? 'group:' + t.id : 'tour:' + t.id, 'Открыть выезд') +
                '</div>',
            ),
          )
          .join('')
      : empty('Активных выездов нет')) +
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
