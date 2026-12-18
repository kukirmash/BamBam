const key = 'voyage-demo-1'
const pad = (n) => String(n).padStart(2, '0')
function day(offset = 0, base = new Date()) {
  const d = new Date(base)
  d.setDate(d.getDate() + offset)
  return [d.getFullYear(), pad(d.getMonth() + 1), pad(d.getDate())].join('-')
}
const today = day(),
  dateLabel = (d) => new Date(d + 'T12:00').toLocaleDateString('ru', { day: 'numeric', month: 'long' }),
  money = (n) => n.toLocaleString('ru-RU') + ' ₽',
  stamp = () => Date.now()
const roles = ['Администратор', 'Клиент', 'Гид', 'Водитель']
const planned = 'Запланирована',
  live = 'Проводится',
  done = 'Проведена',
  off = 'Отменена',
  cut = 'Прервана'
const reserved = 'Зарезервирован',
  signed = 'Ожидает оплаты',
  pending = 'Платёж в обработке',
  paid = 'Оплачен',
  cancelled = 'Отменён',
  expired = 'Срок истёк'
const active = (b) => ![expired, cancelled].includes(b.state)
function demo() {
  const routes = [
    'Парадный Петербург',
    'Тайны старых дворов',
    'Эрмитаж и Дворцовая площадь',
    'Вечерние огни Петербурга',
    'Петергоф и Нижний парк',
    'По следам Достоевского',
  ].map((name, id) => ({
    id,
    name,
    bus: [0, 3, 4].includes(id),
    points: [
      'Исаакиевская площадь;Медный всадник;Стрелка Васильевского острова',
      'Владимирская площадь;Дом-кольцо;Толстовский дом',
      'Александровская колонна;Главный штаб;Зимний дворец',
      'Гостиный двор;Казанский собор;Дворцовый мост',
      'Площадь Искусств;Большой дворец;Грот;Монплезир',
      'Сенная площадь;Кокушкин мост;Дом Раскольникова',
    ][id].split(';'),
  }))
  const resources = [
    'Анна Белова',
    'Михаил Орлов',
    'Елена Волкова',
    'Иван Смирнов',
    'Алексей Соколов',
    'Павел Козлов',
    'МАН · А 152 ВО 78',
    'ЛиАЗ · М 284 РУ 78',
    'ПАЗ · К 571 ЕВ 78',
  ].map((name, id) => ({
    id,
    name,
    kind: id < 4 ? 2 : id < 6 ? 3 : 4,
    available: true,
    seats: [32, 45, 20][id - 6],
    phone: id < 6 ? '+7 000 000-00-0' + id : '',
  }))
  const bookings = [],
    tours = []
  function add(delta, r, h, end, g, cap, count, price, v = 6) {
    const id = tours.length + 1,
      finished = delta < 0
    tours.push({
      id,
      r,
      date: day(delta),
      start: h,
      end,
      g,
      cap,
      price,
      v: routes[r].bus ? v : null,
      d: routes[r].bus ? (v === 7 ? 5 : 4) : null,
      status: finished ? done : planned,
      point: routes[r].points[0],
      report: finished ? 'Программа выполнена полностью.' : '',
    })
    for (let j = 0; j < count; j++) {
      const mine = finished && !j
      const name = mine
        ? 'Дарья Миронова'
        : ['Мария', 'Ирина', 'Вера', 'Ольга', 'Валерия', 'Алина'][j % 6] +
          ' ' +
          ['Власова', 'Синицына', 'Романова', 'Крылова', 'Шилова', 'Котова', 'Ильина'][j % 7]
      bookings.push({
        id: 1001 + bookings.length,
        t: id,
        name,
        mine,
        state: paid,
        phone: '+7 000 000-00-' + pad(j),
        payment: +new Date(day(Math.min(delta, 0)) + 'T08:00'),
        present: finished ? j < count - 1 : null,
        score: finished && j > 0 && j < 7 ? 5 - (j % 2) : 0,
      })
    }
  }
  add(0, 0, '09:00', '12:00', 0, 30, 24, 1500)
  add(0, 1, '10:30', '12:30', 1, 15, 12, 900)
  add(0, 2, '13:00', '15:00', 2, 20, 20, 1200)
  add(0, 3, '18:00', '21:00', 3, 40, 18, 1900, 7)
  add(1, 4, '09:00', '15:00', 0, 30, 21, 2500)
  add(1, 5, '11:00', '13:00', 1, 12, 5, 950)
  add(1, 0, '15:30', '18:30', 2, 20, 14, 1500, 8)
  add(2, 1, '12:00', '14:00', 0, 16, 6, 900)
  add(-1, 0, '09:00', '12:00', 0, 30, 23, 1500)
  return {
    routes,
    resources,
    tours,
    bookings,
    notes: [],
    profile: {
      name: 'Дарья Миронова',
      birthday: '1999-05-21',
      passport: '0000 000000',
      phone: '+7 000 000-00-00',
    },
  }
}
let db = JSON.parse(localStorage.getItem(key) || 'null') || demo()
const save = () => localStorage.setItem(key, JSON.stringify(db))
const tour = (id) => db.tours.find((t) => t.id === +id),
  route = (id) => db.routes.find((r) => r.id === +id),
  resource = (id) => db.resources.find((r) => r.id === +id),
  booking = (id) => db.bookings.find((b) => b.id === +id),
  group = (t) => db.bookings.filter((b) => b.t === t.id),
  tickets = (t) => group(t).filter((b) => b.state === paid),
  free = (t) => t.cap - group(t).filter(active).length,
  title = (t) => route(t.r).name,
  team = (t) => [t.g, t.d, t.v].filter((x) => x != null),
  sorted = () => [...db.tours].sort((a, b) => (a.date + a.start).localeCompare(b.date + b.start)),
  minutes = (s) => Number(s.slice(0, 2)) * 60 + Number(s.slice(3)),
  duration = (t) => minutes(t.end) - minutes(t.start)
function notify(role, text, who = null) {
  db.notes.unshift({ role, text, who, time: stamp(), read: false })
}
function expire() {
  let changed = false
  for (const b of db.bookings) {
    if ([reserved, signed].includes(b.state) && b.until <= stamp()) {
      b.state = expired
      changed = true
      notify(1, 'Срок резерва по договору № ' + b.id + ' истёк')
    }
  }
  if (changed) save()
  return changed
}
function choices(t, kind) {
  const others = db.tours.filter((o) => o.id !== t.id && o.date === t.date && o.status !== off)
  const load = (r) => others.filter((o) => team(o).includes(r.id)).reduce((n, o) => n + duration(o), 0)
  return db.resources
    .filter(
      (r) =>
        r.kind === kind &&
        r.available &&
        (kind !== 4 || r.seats >= t.cap) &&
        !others.some((o) => team(o).includes(r.id) && o.start < t.end && t.start < o.end),
    )
    .sort((a, b) => (kind === 4 ? a.seats - b.seats : load(a) - load(b)))
}
function timeBefore(t, n) {
  const d = new Date(t.date + 'T' + t.start)
  d.setMinutes(d.getMinutes() - n)
  return pad(d.getHours()) + ':' + pad(d.getMinutes())
}
function remind(t) {
  if (t.status !== planned) return
  const text = title(t) + ' · ' + dateLabel(t.date) + ' в ' + t.start + '. Сбор: ' + t.point
  if (tickets(t).some((b) => b.mine && !b.reminded)) {
    notify(1, text)
    tickets(t).forEach((b) => (b.reminded = true))
  }
  if (!t.reminded) {
    notify(2, text + '. Группа: ' + tickets(t).length + '. ' + route(t.r).points.join(' → '), t.g)
    if (t.d != null)
      notify(
        3,
        title(t) + ' · ' + resource(t.v).name + '. Подача в ' + timeBefore(t, 15) + ', ' + t.point,
        t.d,
      )
    t.reminded = true
  }
}
function reminders() {
  for (const t of db.tours) {
    if (+new Date(t.date + 'T' + t.start) - stamp() <= 3600000) remind(t)
  }
  save()
}
function refund(b) {
  if (!b.payment || b.refund) return
  b.refund = stamp()
  b.issue = false
  if (b.mine) notify(1, 'Возврат по договору № ' + b.id + ' подтверждён. ' + money(tour(b.t).price))
}
function cancel(b, fail = false) {
  if (!active(b)) return
  if (b.state === pending) {
    b.cancelRequested = true
    return
  }
  b.state = cancelled
  if (fail && b.payment) {
    b.issue = true
    notify(0, 'Банк отклонил возврат № ' + b.id + '. Нужна сверка.')
  } else refund(b)
}
function payment(b, outcome) {
  const t = tour(b.t)
  if (![signed, pending].includes(b.state)) return
  if (outcome === 'wait') {
    b.state = pending
    return
  }
  if (outcome === 'no') {
    b.state = b.cancelRequested || t.status !== planned ? cancelled : b.until <= stamp() ? expired : signed
    return
  }
  b.payment = stamp()
  if (t.status !== planned || b.cancelRequested) {
    b.state = cancelled
    refund(b)
    return
  }
  b.state = paid
  notify(1, 'Выдан билет № ' + b.id + ' · ' + title(t))
}
