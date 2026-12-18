const $ = (s) => document.querySelector(s),
  dialog = $('dialog'),
  main = $('main')
const esc = (v) =>
  String(v ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
const btn = (a, label, cls = '', hint = '') =>
  `<button type="button" class="${cls}" data-action="${a}" ${hint ? 'title="' + hint + '" aria-label="' + hint + '"' : ''}>${label}</button>`
const primary = (a, label) => btn(a, label, 'primary')
const opt = (v, text, selected) =>
  `<option value="${esc(v)}" ${String(v) === String(selected) ? 'selected' : ''}>${esc(text)}</option>`
const field = (label, content) => `<label>${label}${content}</label>`
const input = (label, name, value = '', type = 'text', extra = 'required') =>
  field(label, `<input name="${name}" type="${type}" value="${esc(value)}" ${extra}>`)
const select = (label, name, options) => field(label, `<select name="${name}" required>${options}</select>`)
const row = (...items) =>
  '<div class="row">' +
  items
    .filter(Boolean)
    .map((x) => (String(x).startsWith('<') ? x : '<span>' + x + '</span>'))
    .join(' ') +
  '</div>'
const block = (...items) => '<section>' + items.join('') + '</section>'
const empty = (msg) => '<div class="empty">' + msg + '</div>'
const heading = (text, action = '') => `<div class="spread heading"><h1>${text}</h1>${action}</div>`
const person = (r) =>
  `<span class="person"><i class="avatar a${r.id % 4}">${esc(
    r.name
      .split(' ')
      .map((x) => x[0])
      .slice(0, 2)
      .join(''),
  )}</i>${esc(r.name)}</span>`
const transport = (r) =>
  `<small>${icon(r.bus ? 'bus' : 'walk')}${r.bus ? 'Автобусная' : 'Пешеходная'}</small>`
const summary = (t) =>
  `<h3>${esc(title(t))}</h3><p>${dateLabel(t.date)} · ${t.start} – ${t.end} · ${esc(t.point)}</p>`
const badge = (s) =>
  `<span class="badge ${[done, paid, 'Продажи открыты'].includes(s) ? 'green' : [off, cut, cancelled, expired].includes(s) ? 'red' : s === 'Мест нет' ? 'gray' : ''}">${s}</span>`
let timeout
function toast(text) {
  $('#toast').textContent = text
  clearTimeout(timeout)
  timeout = setTimeout(() => ($('#toast').textContent = ''), 3500)
}
function modal(title, body, submit = '', callback) {
  dialog.className = ''
  dialog.innerHTML = `<div class="spread"><h2>${title}</h2>${btn('close', icon('close'), 'bare', 'Закрыть')}</div><form>${body}<div class="error" role="alert"></div>${submit ? '<button class="primary">' + submit + '</button>' : ''}</form>`
  dialog.querySelector('form').onsubmit = (e) => {
    e.preventDefault()
    const msg = callback?.(Object.fromEntries(new FormData(e.target)))
    if (typeof msg === 'string') dialog.querySelector('.error').textContent = msg
  }
  if (dialog.querySelector('.map')) dialog.classList.add('pointEditor')
  if (dialog.querySelector('.stops')) dialog.classList.add('routeEditor')
  if (!dialog.open) dialog.showModal()
  dialog.scrollTop = 0
}
function finish(msg) {
  save()
  dialog.close()
  render()
  if (msg) toast(msg)
}
const confirmAction = (title, text, action) => modal(title, '<p>' + text + '</p>', 'Подтвердить', action)
const nav = [
  [
    ['calendar', 'Экскурсии'],
    ['route', 'Маршруты'],
    ['team', 'Сотрудники'],
    ['bus', 'Автопарк'],
    ['doc', 'Договоры'],
    ['money', 'Платежи'],
    ['star', 'Отзывы'],
    ['chart', 'Отчёты'],
    ['pin', 'Точки маршрутов'],
    ['bell', 'Происшествия'],
    ['home', 'Главная'],
  ],
  [
    ['route', 'Каталог'],
    ['doc', 'Мои договоры'],
    ['star', 'Мои отзывы'],
    ['team', 'Личный кабинет'],
    ['home', 'Главная'],
  ],
  [
    ['calendar', 'Мои экскурсии'],
    ['list', 'Происшествия и завершение'],
    ['team', 'Личный кабинет'],
    ['home', 'Главная'],
  ],
  [
    ['bus', 'Мои рейсы'],
    ['team', 'Личный кабинет'],
    ['home', 'Главная'],
  ],
]
let role = 0,
  page = 0,
  who = 0,
  from = today,
  scheduleOpen = false,
  calendar = false,
  month = day(1 - new Date().getDate()),
  reportStart = day(-7),
  reportEnd = today
const messages = () => db.notes.filter((n) => n.role === role && (n.who == null || n.who === who))
function render() {
  expire()
  reminders()
  currentList = null
  document.body.classList.remove('opened')
  document.body.classList.toggle('guest', role === 1)
  document.body.classList.toggle('front', role === 1 && page === homes[1] && !currentTrip)
  $('aside').innerHTML =
    `<button class="brand bare" data-action="page:${homes[role]}" aria-label="БамБам — главная"><svg viewBox="0 0 40 44" width="38"><path fill="#3165ed" d="M20 43S2 27 2 19a18 18 0 1 1 36 0q0 10-18 24"/><path fill="white" d="M9 29 16 15 31 8l-7 15z"/><circle cx="20" cy="19" r="3" fill="#3165ed"/></svg><div>БамБам<small>Экскурсионное бюро</small></div></button>
 <nav>${(role === 0
   ? [10, 0, 9, 8, 1, 2, 3, 4, 5, 6, 7]
   : [homes[role], ...nav[role].slice(0, -1).map((_, i) => i)]
 )
   .map((i) => {
     const [ic, name] = nav[role][i]
     return (
       (i === homes[role] ? '<h5>Рабочее место</h5>' : !role && i === 4 ? '<h5>Учёт и аналитика</h5>' : '') +
       btn(
         'page:' + i,
         icon(ic) + name,
         (currentTrip && page === homes[role] ? 0 : page) === i ? 'current' : '',
       )
     )
   })
   .join('')}</nav>
 <div class="bottom">${panorama(0, true)}${btn('credits', 'Авторы фотографий', 'bare')}${btn('reset', icon('reset') + 'Сбросить демо', 'bare')}</div>`
  const name = role === 0 ? 'София Морозова' : role === 1 ? db.profile.name : resource(who).name
  $('header').innerHTML =
    btn('menu', icon('menu'), 'mobile bare', 'Меню') +
    crumbs() +
    btn(
      'notes',
      icon('bell') + (messages().some((n) => !n.read) ? '<i></i>' : ''),
      'bell bare',
      'Уведомления',
    ) +
    btn(
      'role',
      person({ name, id: role }) + `<small>${roles[role]}</small>` + icon('down'),
      'profile bare',
      'Сменить роль',
    )
  if (role === 1) {
    const footer = document.createElement('footer')
    footer.innerHTML = btn('credits', 'Авторы фотографий', 'bare') + btn('reset', 'Сбросить демо', 'bare')
    $('#workspace footer')?.remove()
    $('#workspace').append(footer)
  } else $('#workspace footer')?.remove()
  if (currentTrip) {
    main.innerHTML = tripPage(tour(currentTrip))
    filterRoster()
    return
  }
  main.innerHTML =
    role === 0
      ? [
          schedule,
          () => directory(0),
          () => directory(2),
          () => directory(4),
          contracts,
          finance,
          reviews,
          report,
          pointDirectory,
          operations,
          landing,
        ][page]()
      : role === 1
        ? [catalog, contracts, reviews, account, landing][page]()
        : role === 2
          ? [duties, operations, staffAccount, landing][page]()
          : [duties, staffAccount, landing][page]()
  if (!role && !page) showSchedule()
  else refreshList()
}
function schedule() {
  const query = filterState().search || ''
  return (
    heading('Расписание экскурсий', primary('new', icon('plus') + 'Новая экскурсия')) +
    `<div class="toolbar">${btn('prev', icon('left'), 'square', 'Назад')}${btn('date', icon('calendar') + (calendar ? new Date(month + 'T12:00').toLocaleDateString('ru', { month: 'long', year: 'numeric' }) : dateLabel(from) + ' ' + from.slice(0, 4)), 'date')}${btn('next', icon('right'), 'square', 'Вперёд')}${btn('today', 'Сегодня', 'today')}<div class="space"></div><label class="search">${icon('search')}<input type="search" name="search" placeholder="Поиск экскурсий" aria-label="Поиск экскурсий" value="${esc(query)}"></label>${btn('filter', icon('filter') + '<span>Фильтры</span>', '', 'Фильтры')}<div class="switch">${btn('view:0', icon('list'), calendar ? '' : 'chosen', 'Список')}${btn('view:1', icon('calendar'), calendar ? 'chosen' : '', 'Календарь')}</div></div><div class="scheduleTools" ${scheduleOpen ? '' : 'hidden'}>${scheduleFilters()}</div><div id="schedule"></div>`
  )
}
function showSchedule() {
  const values = filterState()
  const all = sorted()
  const list = filterResults(all, tripData, values)
  const toggle = $('[data-action=filter]')
  const count = Object.keys(values).length
  toggle.classList.toggle('active', scheduleOpen || !!count)
  toggle.setAttribute('aria-expanded', String(scheduleOpen))
  toggle.innerHTML = icon('filter') + '<span>Фильтры</span>' + (count ? '<em>' + count + '</em>' : '')
  if (calendar) {
    const current = (t) => t.date.startsWith(month.slice(0, 7))
    showCount(list.filter(current).length, all.filter(current).length)
  } else showCount(list.filter((t) => t.date >= from).length, all.filter((t) => t.date >= from).length)
  const box = $('#schedule')
  if (calendar) {
    const shift = (new Date(month + 'T12:00').getDay() + 6) % 7
    box.innerHTML =
      '<section class="month">' +
      ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'].map((x) => '<b>' + x + '</b>').join('') +
      repeat(42, (i) => {
        const d = day(i - shift, month + 'T12:00')
        return `<div class="${d.slice(0, 7) === month.slice(0, 7) ? '' : 'muted'}">${btn('day:' + d, d.slice(-2), d === today ? 'primary' : 'bare')}${list
          .filter((t) => t.date === d)
          .map((t) => btn('tour:' + t.id, t.start + ' ' + esc(title(t)), 'event'))
          .join('')}</div>`
      }) +
      '</section>'
    return
  }
  if (values.before && values.before < from) {
    box.innerHTML = empty('Конец периода раньше выбранной даты. ' + btn('clear', 'Сбросить фильтры'))
    return
  }
  const upcoming = list.filter((t) => t.date >= from)
  box.innerHTML =
    [...new Set(upcoming.map((t) => t.date))]
      .map((d) => {
        const rows = upcoming.filter((t) => t.date === d)
        const dayName = new Date(d + 'T12:00').toLocaleDateString('ru', { weekday: 'long' })
        return `<h2 class="day">${d === today ? 'Сегодня, ' : d === day(1) ? 'Завтра, ' : ''}${dateLabel(d)} <span>·</span> <span>${dayName}</span><em>${rows.length}</em></h2>
  <section class="schedule"><div class="grid labels"><span>Время</span><span>Экскурсия</span><span>Гид</span><span>Билеты</span><span>Статус</span></div>
  ${rows
    .map((t) => {
      const n = tickets(t).length,
        pct = (100 * n) / t.cap
      return btn(
        'tour:' + t.id,
        `<span class="time">${t.start}<small>${t.end}</small></span><span class="trip">${cover(route(t.r), true)}<span>${esc(title(t))}${transport(route(t.r))}</span></span>${person(resource(t.g))}<span class="count">${n} <span>/ ${t.cap}</span><i><u style="width:${pct}%;background:${pct === 100 ? '#8391aa' : '#477afa'}"></u></i></span>${badge(t.status === planned ? (free(t) ? 'Продажи открыты' : 'Мест нет') : t.status)}${icon('right')}`,
        'grid triprow',
      )
    })
    .join('')}</section>`
      })
      .join('') || empty('Нет экскурсий с выбранной даты. ' + btn('clear', 'Сбросить поиск'))
}
function directory(k) {
  const entries = (
    k ? db.resources.filter((r) => r.kind === k || (k === 2 && r.kind === 3)) : db.routes
  ).filter((r) => !r.hidden)
  return (
    heading(
      nav[0][page][1],
      primary(
        'edit:' + k,
        icon('plus') + (!k ? 'Новый маршрут' : k === 2 ? 'Добавить сотрудника' : 'Добавить автобус'),
      ),
    ) +
    filterDirectory(entries, k, (filtered) =>
      block(
        ...filtered.map((r) =>
          row(
            !k ? cover(r, true) : '',
            `<div class="grow"><h3>${esc(r.name)}</h3>${k ? '<p>' + [r.kind === 4 ? r.seats + ' мест' : roles[r.kind] + ' · ' + esc(r.phone), r.available ? 'Доступен' : 'Недоступен'].join(' · ') + '</p>' : transport(r) + '<p>' + esc(r.points.join(' → ')) + '</p>'}</div>`,
            btn('edit:' + k + ':' + r.id, 'Изменить'),
          ),
        ),
      ),
    )
  )
}
const linked = (k, id) =>
  db.tours.some((t) => [live, planned].includes(t.status) && (k ? team(t).includes(id) : t.r === id))
function edit(k, id) {
  const old = id == null ? null : k ? resource(id) : route(id),
    r = old || {}
  modal(
    old ? 'Редактирование' : k ? 'Новый ресурс' : 'Новый маршрут',
    input(k === 4 ? 'Модель и госномер' : k ? 'ФИО' : 'Название маршрута', 'name', r.name) +
      (!k
        ? select('Тип', 'bus', opt(0, 'Пешеходная', +r.bus) + opt(1, 'Автобусная', +r.bus)) +
          field(
            'Описание для каталога',
            '<textarea rows="3" name="description">' + esc(r.description) + '</textarea>',
          ) +
          choosePhotos(r) +
          routePicker(r)
        : (k === 4
            ? input('Пассажирских мест', 'seats', r.seats, 'number', 'required min="1"')
            : select('Должность', 'kind', opt(2, 'Гид', r.kind) + opt(3, 'Водитель', r.kind)) +
              input('Телефон', 'phone', r.phone, 'tel')) +
          select(
            'Доступность',
            'available',
            opt(1, 'Доступен', +r.available) + opt(0, 'Недоступен', +r.available),
          )) +
      (old ? btn('archive:' + k + ':' + id, 'Убрать из справочника', 'danger') : ''),
    'Сохранить',
    (v) => {
      const list = k ? db.resources : db.routes
      v.name = v.name.trim()
      if (
        !v.name ||
        list.some((x) => x !== old && !x.hidden && x.name.toLowerCase() === v.name.toLowerCase())
      )
        return 'Заполните название или ФИО без дублирования.'
      if (!k) {
        v.photos = [...dialog.querySelectorAll('.photoChoices input:checked')].map((el) => el.value)
        v.bus = !!+v.bus
        v.points = [...dialog.querySelectorAll('.stops select')].map((el) => el.value)
        if (new Set(v.points).size !== v.points.length) return 'Точки маршрута не должны повторяться.'
        if (!v.points.length) return 'Введите точки маршрута.'
      } else {
        v.kind = +v.kind || 4
        v.available = !!+v.available
        if (k === 4) v.seats = +v.seats
      }
      if (
        old &&
        linked(k, r.id) &&
        ((!k && (r.bus !== v.bus || r.points.join('\n') !== v.points.join('\n'))) ||
          (k && !v.available) ||
          v.kind !== r.kind ||
          db.tours.some((t) => t.v === r.id && [live, planned].includes(t.status) && t.cap > v.seats))
      )
        return 'Есть активные назначения. Сначала замените ресурс или отмените выезд.'
      if (old) Object.assign(r, v)
      else list.push({ ...v, id: list.length })
      finish('Изменения сохранены')
    },
  )
  if (!k) setupPicker()
}
function plan() {
  modal(
    'Новая экскурсия',
    select(
      'Маршрут',
      'r',
      db.routes
        .filter((r) => !r.hidden)
        .map((r) => opt(r.id, r.name))
        .join(''),
    ) +
      input('Дата', 'date', from < today ? today : from, 'date', 'required min="' + today + '"') +
      row(input('Начало', 'start', '10:00', 'time'), input('Окончание', 'end', '13:00', 'time')) +
      row(
        input('Лимит мест', 'cap', 20, 'number', 'required min="1"'),
        input('Цена билета, ₽', 'price', 1500, 'number', 'required min="1"'),
      ) +
      input('Место сбора и подачи', 'point', '', 'text', 'placeholder="По умолчанию первая точка маршрута"'),
    'Подобрать ресурсы',
    (v) => {
      if (v.start >= v.end) return 'Окончание должно быть позже начала.'
      assign({
        ...v,
        id: db.tours.length + 1,
        point: v.point.trim() || route(v.r).points[0],
        r: +v.r,
        cap: +v.cap,
        price: +v.price,
        status: planned,
      })
    },
  )
}
function assign(t) {
  const old = tour(t.id)
  const keys = route(t.r).bus ? ['g', 'd', 'v'] : ['g']
  const labels = { g: 'Гид', d: 'Водитель', v: 'Автобус' }
  const options = keys.map((key, i) => choices(t, i + 2))
  modal(
    old ? 'Заменить ресурсы' : 'Назначение ресурсов',
    summary(t) +
      '<p>' +
      t.cap +
      ' мест · ' +
      money(t.price) +
      ' за билет</p>' +
      keys
        .map((k, i) =>
          select(
            labels[k],
            k,
            options[i]
              .map((r) => opt(r.id, r.name + (r.seats ? ' · ' + r.seats + ' мест' : ''), t[k]))
              .join('') || '<option value="">Нет доступных ресурсов</option>',
          ),
        )
        .join('') +
      (options.some((x) => !x.length)
        ? '<p>Комплект неполный. Измените время, лимит или доступность ресурсов.</p>'
        : '<p>Предложен подходящий состав. Вы можете выбрать замену из доступных вариантов.</p>') +
      (!old ? btn('back', 'Изменить параметры') : ''),
    old ? 'Сохранить назначения' : 'Открыть продажи',
    (v) => {
      if (keys.some((k, i) => !choices(t, i + 2).some((r) => r.id === +v[k]))) return 'Конфликт назначений'
      keys.forEach((k) => (t[k] = +v[k]))
      t.reminded = false
      if (!old) db.tours.push(t)
      for (const id of [t.g, t.d])
        if (id != null)
          notify(resource(id).kind, 'Назначение: ' + title(t) + ' · ' + dateLabel(t.date) + ' ' + t.start, id)
      from = t.date
      calendar = false
      rememberFilters({})
      finish(old ? 'Назначения обновлены' : 'Продажи открыты')
    },
  )
  if (!old)
    $('[data-action="back"]').onclick = () => {
      plan()
      for (const el of dialog.querySelectorAll('[name]')) el.value = t[el.name]
    }
}
function cards(items, action) {
  return items.length
    ? '<div class="cards">' +
        items
          .map(
            (t) =>
              `<section ${role === 1 ? 'class="offer" data-action="offer:' + t.id + '"' : ''}>${cover(route(t.r))}<article>${transport(route(t.r))}${summary(t)}<p>${esc(route(t.r).points.join(' → '))}</p>${action(t)}</article></section>`,
          )
          .join('') +
        '</div>'
    : empty('Нет доступных экскурсий')
}
function contracts() {
  const list = db.bookings.filter((b) => !role || b.mine).reverse()
  return (
    heading(role ? 'Мои договоры' : 'Договоры') +
    filterBookings(list, 'contracts', (list) =>
      block(
        ...list.map((b) =>
          row(
            '<div class="grow"><b>№ ' +
              b.id +
              ' · ' +
              esc(b.name) +
              '</b><p>' +
              esc(title(tour(b.t))) +
              ' · ' +
              dateLabel(tour(b.t).date) +
              '</p></div>',
            badge(b.state),
            btn('book:' + b.id, 'Открыть'),
          ),
        ),
        list.length ? '' : empty('Договоров пока нет'),
      ),
    )
  )
}
function qr(b) {
  const code = qrcode(0, 'M')
  code.addData(String(b.id))
  code.make()
  return code.createSvgTag(5, 16)
}
const bankOptions = () =>
  select(
    'Ответ банка · симуляция',
    'outcome',
    opt('yes', 'Подтверждение') + opt('no', 'Отказ банка') + opt('wait', 'Задержка ответа'),
  )
function documents(b) {
  expire()
  const t = tour(b.t),
    can = role === 1 && b.mine
  const ticking = [reserved, signed].includes(b.state)
  modal(
    (b.state === reserved ? 'Проект договора' : 'Договор') + ' № ' + b.id,
    summary(t) +
      badge(b.state) +
      '<p>' +
      esc(b.name) +
      ' · ' +
      esc(b.phone) +
      (can && b.passport
        ? '<br>Дата рождения · ' + esc(b.birthday) + '<br>Паспорт · ' + esc(b.passport)
        : '') +
      '</p><b>Стоимость услуги · ' +
      money(t.price) +
      '</b>' +
      '<p>До начала программы можно отказаться с полным возвратом. После начала отмена недоступна.</p>' +
      (ticking ? '<b id="timer" data-until="' + b.until + '"></b>' : '') +
      (b.signedAt || b.payment ? '<div>Подписано · Счёт № ' + b.id + ' · ' + money(t.price) + '</div>' : '') +
      (b.payment
        ? '<div>Квитанция № ' +
          b.id +
          ' · ' +
          money(t.price) +
          ' · ' +
          new Date(b.payment).toLocaleString('ru') +
          '</div>'
        : '') +
      (b.state === paid
        ? '<div class="ticket">' + qr(b) + '<b>Билет № ' + b.id + ' · ' + esc(b.name) + '</b></div>'
        : '') +
      (b.refund
        ? badge('Возврат подтверждён')
        : b.issue
          ? 'Возврат на сверке'
          : b.failed
            ? 'Возврат отклонён'
            : '') +
      (can && b.state === reserved
        ? row(btn('profile:' + b.id, 'Данные профиля'), primary('sign:' + b.id, 'Подписать договор'))
        : '') +
      (can && b.state === signed
        ? bankOptions() + primary('pay:' + b.id, 'Оплатить ' + money(t.price))
        : '') +
      (b.state === pending
        ? '<p>Место удерживается до ответа банка. Повторное списание исключено.</p>' +
          bankOptions() +
          primary('pay:' + b.id, 'Уточнить статус')
        : '') +
      (can && active(b) && t.status === planned && !b.cancelRequested
        ? btn('cancel:' + b.id, 'Отказаться от участия', 'danger')
        : '') +
      (b.cancelRequested && b.state === pending ? 'Отмена ожидает ответа банка' : '') +
      (can && t.status === done && b.present && !b.score ? primary('review:' + b.id, 'Оставить отзыв') : '') +
      btn('print', 'Печать / PDF'),
  )
  tick()
}
function finance() {
  return (
    heading('Платежи и возвраты') +
    filterBookings(db.bookings.filter((b) => b.payment || b.state === pending).reverse(), 'finance', (list) =>
      block(
        ...list.map((b) =>
          row(
            '<div class="grow">№ ' +
              b.id +
              ' · ' +
              esc(b.name) +
              '<p>' +
              esc(title(tour(b.t))) +
              ' · ' +
              new Date(b.refund || b.payment || b.until - 900000).toLocaleDateString('ru') +
              '</p></div>',
            money(tour(b.t).price),
            b.issue
              ? primary('retry:' + b.id, 'Сверить возврат')
              : badge(
                  b.failed
                    ? 'Отказ банка'
                    : b.refund
                      ? 'Возвращено'
                      : b.state === pending
                        ? 'В обработке'
                        : paid,
                ),
            btn('book:' + b.id, 'Детали'),
          ),
        ),
      ),
    )
  )
}
function reviews() {
  const list = db.bookings
    .filter((b) => (!role || b.mine) && b.present && tour(b.t).status === done && (role || b.score))
    .reverse()
  return (
    heading(role ? 'Мои отзывы' : 'Отзывы') +
    filterBookings(list, 'reviews', (list) =>
      block(
        ...list.map((b) =>
          row(
            '<div class="grow"><b>' +
              esc(title(tour(b.t))) +
              '</b><p>' +
              esc(b.name) +
              ' · ' +
              dateLabel(tour(b.t).date) +
              '</p>' +
              '<p>' +
              esc(b.text) +
              '</p>' +
              photoThumb(b) +
              '</div>',
            b.score
              ? '<strong class="stars">' + '★'.repeat(b.score) + '</strong>'
              : primary('review:' + b.id, 'Оставить отзыв'),
          ),
        ),
        list.length ? '' : empty('Нет отзывов'),
      ),
    )
  )
}
function duties() {
  return (
    heading(nav[role][0][1]) +
    filterDuties(
      sorted().filter((t) => team(t).includes(who) && t.status !== off),
      (list) =>
        cards(
          list,
          (t) =>
            badge(t.status) +
            '<p>' +
            team(t)
              .map((id) => esc(resource(id).name))
              .join(' · ') +
            '</p>' +
            (role === 3
              ? '<b>Подача в ' + timeBefore(t, 15) + ' · ' + esc(t.point) + '</b>'
              : primary('group:' + t.id, 'Список группы · ' + tickets(t).length)),
        ),
    )
  )
}
function switchRole(n, id) {
  leaveTrip()
  role = n
  who = id ?? db.resources.find((r) => r.kind === role && !r.hidden)?.id
  page = role === 1 ? homes[role] : 0
  history.replaceState({ role, who, page }, '', '#page-' + role + '-' + page)
  finish()
  window.scrollTo(0, 0)
}
document.addEventListener('click', (e) => {
  const button = e.target.closest('[data-action]')
  if (!button) return
  const [action, value, extra] = button.dataset.action.split(':'),
    id = Number(value)
  const t = tour(id),
    b = booking(id)
  switch (action) {
    case 'credits':
      credits()
      break
    case 'slide':
      moveSlide(id)
      break
    case 'csv':
      downloadTable(button)
      break
    case 'contact':
      modal('Контактный телефон', input('Телефон', 'phone', resource(who).phone, 'tel'), 'Сохранить', (v) => {
        if (!/^\+?[0-9 ()-]+$/.test(v.phone) || v.phone.replace(/\D/g, '').length < 10)
          return 'Проверьте номер телефона.'
        resource(who).phone = v.phone.trim()
        finish('Телефон обновлён')
      })
      break
    case 'toRoster':
      $('.rosterTitle').scrollIntoView()
      $('[name=lookup]').focus({ preventScroll: true })
      break
    case 'toTrip':
      window.scrollTo(0, 0)
      break
    case 'return':
      history.back()
      break
    case 'photo':
      modal(
        'Фото к отзыву',
        '<img class="fullPhoto" src="' +
          esc(reviewImage(b)) +
          '" alt="Фото к отзыву">' +
          (b.samplePhoto ? '<p>Демо · ' + credit(b.samplePhoto) + '</p>' : ''),
      )
      break
    case 'offer':
    case 'tour':
    case 'group':
      openTrip(t)
      break
    case 'profile':
      editProfile(b)
      break
    case 'point':
      editPoint(value == null ? null : db.points.find((p) => p.id === id))
      break
    case 'removePoint':
      removePoint(id)
      break
    case 'menu':
      document.body.classList.toggle('opened')
      break
    case 'close':
      dialog.close()
      break
    case 'print':
      window.print()
      break
    case 'reset':
      confirmAction('Сбросить демо?', 'Локальные изменения будут заменены исходными примерами.', () => {
        localStorage.removeItem(key)
        history.replaceState(null, '', location.href.split('#')[0])
        location.reload()
      })
      break
    case 'role':
      modal(
        'Сменить роль',
        '<p>Демонстрационный режим. Все роли используют общие данные в этом браузере.</p>' +
          roles
            .map((name, i) =>
              i < 2
                ? btn('switch:' + i, name)
                : '<h3>' +
                  name +
                  '</h3>' +
                  db.resources
                    .filter((r) => r.kind === i && !r.hidden)
                    .map((r) => btn('switch:' + i + ':' + r.id, person(r)))
                    .join(''),
            )
            .join(''),
      )
      break
    case 'switch':
      {
        const assignment = dialog.open ? null : currentTrip
        switchRole(id, extra == null ? undefined : +extra)
        if (assignment && role === 2 && tour(assignment).g === who) openTrip(tour(assignment))
      }
      break
    case 'format':
      navigate(0, value)
      break
    case 'page':
      navigate(id)
      break
    case 'notes':
      modal(
        'Уведомления',
        messages()
          .map((n) => row(esc(n.text), '<small>' + new Date(n.time).toLocaleTimeString('ru') + '</small>'))
          .join('') || empty('Нет уведомлений'),
      )
      messages().forEach((n) => (n.read = true))
      render()
      break
    case 'prev':
    case 'next': {
      const step = action === 'prev' ? -1 : 1
      if (calendar) {
        const d = new Date(month + 'T12:00')
        d.setMonth(d.getMonth() + step)
        month = day(0, d)
      } else from = day(step, from + 'T12:00')
      render()
      break
    }
    case 'clear':
    case 'resetFilters':
      resetFilters()
      break
    case 'today':
      from = today
      month = today.slice(0, 8) + '01'
      render()
      break
    case 'day':
      from = value
      calendar = false
      render()
      break
    case 'date':
      modal('Перейти к дате', input('Дата', 'date', calendar ? month : from, 'date'), 'Показать', (v) => {
        from = v.date
        month = from.slice(0, 8) + '01'
        finish()
      })
      break
    case 'view':
      calendar = !!id
      month = from.slice(0, 8) + '01'
      render()
      break
    case 'filter':
      scheduleOpen = !scheduleOpen
      $('.scheduleTools').hidden = !scheduleOpen
      showSchedule()
      break

    case 'feature':
      changeFeature(id)
      break
    case 'periodReset':
      if (role) {
        salaryStart = day(-30)
        salaryEnd = today
        salaryRoute = ''
      } else {
        reportStart = day(-7)
        reportEnd = today
        reportRoute = ''
      }
      render()
      break
    case 'new':
      plan()
      break
    case 'edit':
      edit(id, extra)
      break
    case 'archive':
      if (linked(id, +extra)) {
        dialog.querySelector('.error').textContent = 'Есть активные выезды.'
        break
      }
      confirmAction('Убрать запись?', 'История проведённых экскурсий сохранится.', () => {
        Object.assign(id ? resource(extra) : route(extra), { hidden: true, available: false })
        finish()
      })
      break
    case 'assign':
      assign(t)
      break
    case 'remind':
      remind(t)
      finish('Напоминания обработаны без повторной отправки')
      break
    case 'cancelTour':
      modal(
        'Отмена экскурсии',
        summary(t) +
          input('Причина', 'reason') +
          '<p>Продажи закроются. Назначения будут сняты, билеты аннулированы, оплаты возвращены.</p>',
        'Отменить экскурсию',
        (v) => {
          t.status = off
          t.report = v.reason
          group(t).forEach((b) => {
            if (active(b) && b.mine) notify(1, 'Отмена: ' + title(t) + '. ' + v.reason)
            cancel(b)
          })
          for (const id of [t.g, t.d])
            if (id != null) notify(resource(id).kind, 'Выезд отменён: ' + title(t), id)
          finish('Выезд отменён')
        },
      )
      break
    case 'reserve':
      reserve(t)
      break
    case 'book':
      documents(b)
      break
    case 'sign':
      expire()
      if (b.state === reserved) {
        b.state = signed
        b.signedAt = stamp()
      }
      save()
      render()
      documents(b)
      break
    case 'pay': {
      const result = $('[name=outcome]').value
      expire()
      payment(b, result)
      save()
      render()
      documents(b)
      if (result === 'no') $('.error').textContent = 'Банк отклонил платёж. Списания нет.'
      break
    }
    case 'cancel':
      modal(
        'Отказ от участия',
        summary(tour(b.t)) +
          (b.payment
            ? select('Возврат · симуляция', 'outcome', opt('ok', 'Подтверждён') + opt('no', 'Банк отказал'))
            : '<p>Резерв будет снят после завершения банковских операций.</p>'),
        'Подтвердить отказ',
        (v) => {
          cancel(b, v.outcome === 'no')
          finish('Отказ зарегистрирован')
        },
      )
      break
    case 'retry':
      modal(
        'Сверка с банком',
        '<p>Возврат ещё не учтён. Повторный запрос возможен один раз.</p>' +
          select(
            'Результат сверки',
            'result',
            opt(1, 'Причина устранена, повтор успешен') +
              opt(2, 'Уже возвращено банком') +
              opt(3, 'Отказ банка после проверки'),
          ),
        'Зафиксировать',
        (v) => {
          if (v.result === '3') {
            b.issue = false
            b.failed = true
            notify(1, 'Возврат № ' + id + ' отклонён банком после проверки реквизитов.')
          } else refund(b)
          finish('Сверка завершена')
        },
      )
      break
    case 'review':
      reviewForm(b)
      break
    case 'present':
      confirmAction('Подтвердить личность', esc(b.name) + ' · Билет № ' + b.id, () => {
        if (b.state === paid && !b.present && tour(b.t).status === planned) b.present = true
        rosterQuery = ''
        finish('Явка отмечена')
      })
      break
    case 'start':
      if (role !== 2 || who !== t.g || t.status !== planned) break
      if (db.tours.some((o) => o.status === live && team(o).some((r) => team(t).includes(r))))
        return toast('Сначала завершите текущую экскурсию с теми же ресурсами.')
      confirmAction(
        'Начать экскурсию?',
        'Участники без отметки получат статус «Не явился». Продажи закроются.',
        () => {
          if (group(t).some((b) => b.state === pending))
            return 'Дождитесь уточнения платежей в разделе «Платежи».'
          group(t).forEach((b) => {
            if (b.state === paid) b.present = !!b.present
            else cancel(b)
          })
          t.status = live
          t.started = stamp()
          finish('Регистрация закрыта')
        },
      )
      break
    case 'incident':
      if (
        t.status !== live ||
        t.g !== who ||
        role !== 2 ||
        t.decision === 'Прекратить' ||
        (t.incident && !t.decision)
      )
        break
      modal(
        'Происшествие',
        field('Что произошло?', '<textarea name="text" required rows="4"></textarea>'),
        'Сообщить администратору',
        (v) => {
          if (!v.text.trim()) return 'Опишите происшествие.'
          if (t.incident) (t.pastIncidents ??= []).push({ text: t.incident, decision: t.decision })
          t.incident = v.text
          t.decision = ''
          notify(0, 'Инцидент: ' + title(t) + ' · ' + v.text)
          finish('Ожидается решение администратора')
        },
      )
      break
    case 'continue':
    case 'stop':
      t.decision = action === 'stop' ? 'Прекратить' : 'Продолжить'
      notify(2, title(t) + ' · ' + t.decision, t.g)
      finish()
      break
    case 'end':
      if (role !== 2 || t.g !== who || t.status !== live || (t.incident && !t.decision)) break
      modal(
        'Отчёт гида',
        summary(t) +
          select(
            'Результат',
            'status',
            (t.decision === 'Прекратить' ? '' : opt(done, 'Программа выполнена')) +
              opt(cut, 'Программа прервана'),
          ) +
          input(
            'Продолжительность при прерывании, мин',
            'workMinutes',
            duration(t),
            'number',
            'min="0" max="' + duration(t) + '"',
          ) +
          input('Итог, отклонения или причина прекращения', 'text'),
        'Сохранить отчёт',
        (v) => {
          if (!v.text.trim()) return 'Заполните отчёт'
          if (v.status === cut && !v.workMinutes) return 'Укажите фактические минуты.'
          t.workMinutes = v.status === cut ? +v.workMinutes : duration(t)
          t.status = v.status
          t.report = v.text
          t.ended = stamp()
          if (t.status === done && tickets(t).some((b) => b.mine && b.present))
            notify(1, 'Доступен отзыв: ' + title(t))
          finish('Отчёт принят')
        },
      )
      {
        const field = dialog.querySelector('[name=status]')
        field.onchange = () =>
          (dialog.querySelector('[name=workMinutes]').closest('label').hidden = field.value !== cut)
        field.onchange()
      }
      break
    case 'salary':
    case 'report': {
      const a = $('[name=from]').value,
        z = $('[name=to]').value
      if (!a || !z || a > z) return toast('Проверьте границы периода')
      if (action === 'salary') {
        salaryStart = a
        salaryEnd = z
        salaryRoute = $('[name=routeFilter]').value
      } else {
        reportStart = a
        reportEnd = z
        reportRoute = $('[name=routeFilter]').value
      }
      render()
      break
    }
  }
})
document.addEventListener('input', (e) => {
  if (e.target.closest('.filters') || e.target.matches('.toolbar .search input')) applyField(e.target)
  if (e.target.name === 'lookup') {
    rosterQuery = e.target.value
    filterRoster()
  }
  if (e.target.name === 'attendance') {
    rosterStatus = e.target.value
    filterRoster()
  }
})
function tick() {
  const timer = $('#timer')
  if (!timer || !dialog.open) return
  const left = Math.max(0, Math.ceil((+timer.dataset.until - stamp()) / 1000))
  timer.textContent = left ? 'Осталось ' + pad(Math.floor(left / 60)) + ':' + pad(left % 60) : 'Резерв истёк'
}
setInterval(() => {
  tick()
  if (expire()) {
    if (dialog.querySelector('#timer')) dialog.close()
    render()
    toast('Срок резерва истёк')
  }
}, 1000)
setInterval(() => {
  reminders()
  if (!dialog.open && messages().some((n) => !n.read) && !$('.bell i')) render()
}, 30000)
restoreTrip(history.state)
