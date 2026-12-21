// У каждого раздела и сотрудника свой набор условий.
const filterCache = new Map()
let currentList = null
const filterKey = () => [role, role >= 2 ? who : '', page].join('/')
const filterState = () => filterCache.get(filterKey()) || {}
function rememberFilters(values) {
  const active = Object.fromEntries(Object.entries(values).filter(([, v]) => v !== '' && v != null))
  filterCache.set(filterKey(), active)
  history.replaceState({ ...history.state, filters: active }, '')
}
const searchText = (v) =>
  String(v ?? '')
    .toLowerCase()
    .replaceAll('ё', 'е')
    .replace(/\s+/g, ' ')
    .trim()
const choicesFor = (values) => values.map((v) => (Array.isArray(v) ? v : [v, v]))
const typeOptions = [
  ['walk', 'Пешеходная'],
  ['bus', 'Автобусная'],
]
const types = ['Формат', typeOptions]
const byRoute = () => ['Маршрут', db.routes.map((r) => [r.id, r.name])]
const byResource = (kind, label) => [
  label,
  db.resources.filter((r) => r.kind === kind).map((r) => [r.id, r.name]),
]
const statusField = (...values) => ['Статус', values]
const dates = { after: ['Дата с', 'date'], before: ['Дата по', 'date'] }
const timing = [
  'Начало',
  [
    ['morning', 'До 12:00'],
    ['day', '12:00 – 17:59'],
    ['evening', 'С 18:00'],
  ],
]
const availability = [
  'Места',
  [
    ['yes', 'Есть свободные'],
    ['no', 'Мест нет'],
  ],
]
const order = [
  'Порядок',
  [
    ['cheap', 'Сначала дешевле'],
    ['expensive', 'Сначала дороже'],
    ['short', 'Сначала короче'],
    ['late', 'Сначала поздние'],
  ],
]
const dayOrder = [
  'Порядок',
  [
    ['late', 'Сначала поздние'],
    ['early', 'Сначала ранние'],
  ],
]
function tripData(t) {
  const r = route(t.r)
  return {
    search: [
      title(t),
      t.point,
      t.incident,
      ...r.points,
      t.id,
      ...team(t).map((id) => resource(id).name),
    ].join(' '),
    route: t.r,
    guide: t.g,
    driver: t.d,
    bus: t.v,
    format: r.bus ? 'bus' : 'walk',
    availability: t.status !== planned ? 'closed' : free(t) > 0 ? 'yes' : 'no',
    status: t.status,
    date: t.date,
    start: t.start,
    timing: t.start < '12:00' ? 'morning' : t.start < '18:00' ? 'day' : 'evening',
    price: t.price,
    duration: duration(t),
    incident: t.incident ? (t.decision ? 'closed' : 'open') : 'none',
  }
}
function bookingData(b) {
  const t = tour(b.t)
  return {
    search: [b.name, b.phone, b.id, title(t), b.text].join(' '),
    route: t.r,
    date: t.date,
    start: t.start,
    status: b.state,
    score: b.score || 0,
    photo: reviewImage(b) ? 'yes' : 'no',
    payment: paymentLabel(b),
  }
}
function operationTime(b) {
  const op = operationsFor(b).at(-1)
  return op?.at || op?.sent || b.created
}
function paymentLabel(b) {
  const op = operationsFor(b).at(-1)
  if (b.issue || op?.status === disputed) return 'Сверка'
  if (b.failed || op?.status === rejected) return 'Отказ банка'
  if (op?.status === waiting) return 'В обработке'
  return b.refund ? 'Возвращено' : paid
}
function recordData(r) {
  return {
    search: [r.name, r.phone, r.description, r.address, r.lat, r.lon, ...(r.points || [])].join(' '),
    available: r.available ? 'yes' : 'no',
    job: r.kind,
    format: r.bus ? 'bus' : 'walk',
    seats: r.seats,
    coords: r.lat == null ? 'no' : 'yes',
    used: db.routes.some((route) => !route.hidden && route.points.includes(r.name)) ? 'yes' : 'no',
  }
}
function matches(data, conditions) {
  return Object.entries(conditions).every(([key, v]) => {
    if (!v || key === 'sort') return true
    switch (key) {
      case 'search':
        return searchText(v)
          .split(' ')
          .every((s) => searchText(data.search).includes(s))
      case 'after':
        return data.date >= v
      case 'before':
        return data.date <= v
      case 'minSeats':
        return data.seats >= +v
      case 'maxPrice':
        return data.price <= +v
      case 'maxHours':
        return data.duration <= +v * 60
      default:
        return String(data[key]) === v
    }
  })
}
function filterResults(items, dataFor, conditions) {
  const list = items.map((x) => [x, dataFor(x)]).filter(([, data]) => matches(data, conditions))
  const sort = conditions.sort
  if (sort)
    list.sort(([, a], [, b]) => {
      if (sort === 'cheap') return a.price - b.price
      if (sort === 'expensive') return b.price - a.price
      if (sort === 'short') return a.duration - b.duration
      return (sort === 'late' ? -1 : 1) * (a.date + a.start).localeCompare(b.date + b.start)
    })
  return list.map(([item]) => item)
}
function filterField(name, [label, values], current) {
  if (!Array.isArray(values))
    return input(label, name, current, values, values === 'number' ? 'min="0" placeholder="Любое"' : '')
  const defaultText =
    name === 'routeFilter'
      ? 'Все маршруты'
      : name === 'sort'
        ? 'По умолчанию'
        : name === 'maxHours'
          ? 'Любая'
          : 'Все'
  return field(
    label,
    '<select name="' +
      name +
      '">' +
      opt('', defaultText) +
      choicesFor(values)
        .map(([v, text]) => opt(v, text, current))
        .join('') +
      '</select>',
  )
}
function filterPanel(fields, placeholder, withSearch = true) {
  const values = filterState()
  return (
    '<div class="filters">' +
    (withSearch
      ? '<label class="findField">Поиск<span>' +
        icon('search') +
        '<input name="search" type="search" placeholder="' +
        esc(placeholder) +
        '" value="' +
        esc(values.search) +
        '"></span></label>'
      : '') +
    Object.entries(fields)
      .map(([key, spec]) => filterField(key, spec, values[key]))
      .join('') +
    '</div><div class="filterInfo"><small aria-live="polite"></small>' +
    btn('resetFilters', icon('reset') + 'Сбросить', 'bare') +
    '</div>'
  )
}
function listing(items, fields, dataFor, renderRows, placeholder = 'Название или номер') {
  currentList = { items, dataFor, renderRows }
  return filterPanel(fields, placeholder) + '<div class="listResults"></div>'
}
function showCount(n, total) {
  const info = $('.filterInfo')
  if (!info) return
  const active = Object.keys(filterState()).length
  info.querySelector('small').textContent =
    'Найдено ' + n + ' из ' + total + (active ? ' · Условий: ' + active : '')
  info.querySelector('button').disabled = !active
}
function refreshList() {
  const box = $('.listResults')
  if (!currentList || !box) return
  const { items, dataFor, renderRows } = currentList
  const values = filterState()
  const list = filterResults(items, dataFor, values)
  showCount(list.length, items.length)
  const invalid = values.before && values.after && values.before < values.after
  box.innerHTML = invalid
    ? empty('Дата окончания должна быть не раньше даты начала.')
    : list.length
      ? renderRows(list)
      : empty(
          items.length
            ? 'Ничего не найдено. Измените условия или сбросьте фильтры.'
            : 'Нет записей для отображения.',
        )
}
function applyField(el) {
  if (el.type === 'number' && el.valueAsNumber < 0) el.value = '0'
  const values = { ...filterState(), [el.name]: el.value }
  rememberFilters(values)
  if ($('#schedule')) showSchedule()
  else refreshList()
}
function resetFilters() {
  rememberFilters({})
  if ($('#schedule')) {
    query = ''
    from = today
    month = today.slice(0, 8) + '01'
  }
  render()
}
function filterDirectory(entries, k, fn) {
  const available = [
    'Доступность',
    [
      ['yes', 'Доступен'],
      ['no', 'Недоступен'],
    ],
  ]
  return listing(
    entries,
    k === 4
      ? { available, minSeats: ['Мест от', 'number'] }
      : k === 2
        ? {
            job: [
              'Должность',
              [
                [2, 'Гид'],
                [3, 'Водитель'],
              ],
            ],
            available,
          }
        : { format: types },
    recordData,
    fn,
    k === 4 ? 'Модель или госномер' : k === 2 ? 'ФИО или телефон' : 'Маршрут или точка',
  )
}
function filterBookings(list, mode, fn) {
  const fields =
    mode === 'reviews'
      ? {
          score: [
            'Оценка',
            [
              [5, '5 звёзд'],
              [4, '4 звезды'],
              [3, '3 звезды'],
              [2, '2 звезды'],
              [1, '1 звезда'],
              ...(role ? [[0, 'Без оценки']] : []),
            ],
          ],
          photo: [
            'Фотография',
            [
              ['yes', 'С фото'],
              ['no', 'Без фото'],
            ],
          ],
        }
      : mode === 'finance'
        ? { payment: ['Операция', [paid, 'В обработке', 'Сверка', 'Возвращено', 'Отказ банка']] }
        : { status: statusField(reserved, awaitingPayment, pending, paid, cancelled, expired) }
  return listing(
    list,
    { ...fields, route: byRoute(), ...dates, sort: dayOrder },
    (b) => {
      const data = bookingData(b)
      if (mode === 'finance') {
        const time = operationTime(b)
        data.date = day(0, time)
        data.start = String(time)
      }
      return data
    },
    fn,
    mode === 'reviews' ? 'Автор, маршрут или текст' : 'Номер договора, ФИО или маршрут',
  )
}
function filterDuties(items, fn) {
  return listing(
    items,
    {
      status: statusField(planned, live, done, cut),
      ...dates,
      ...(role === 2
        ? { format: types, driver: byResource(3, 'Водитель') }
        : { guide: byResource(2, 'Гид'), bus: byResource(4, 'Автобус') }),
      timing,
      sort: dayOrder,
    },
    tripData,
    fn,
    'Маршрут, сотрудник или место сбора',
  )
}
function scheduleFilters() {
  return filterPanel(
    {
      status: statusField(planned, live, done, cut, off),
      format: types,
      guide: byResource(2, 'Гид'),
      driver: byResource(3, 'Водитель'),
      bus: byResource(4, 'Автобус'),
      availability,
      timing,
      before: ['Дата по', 'date'],
    },
    '',
    false,
  )
}
