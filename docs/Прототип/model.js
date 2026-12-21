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
  awaitingPayment = 'Ожидает оплаты',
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
  tickets = (t) => group(t).filter((b) => b.state === paid && b.issued != null),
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
    if ([reserved, awaitingPayment].includes(b.state) && b.until <= stamp()) {
      recordChange(b, expired, 'Истечение резерва')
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
    notify(1, text + ' · Бюро +7 000 000-00-00')
    tickets(t).forEach((b) => (b.reminded = true))
  }
  if (!t.reminded) {
    notify(
      2,
      text +
        '. Группа: ' +
        tickets(t).length +
        '. ' +
        route(t.r).points.join(' → ') +
        ' · ' +
        tickets(t)
          .map((b) => '№ ' + b.id + ' ' + b.name)
          .join(', '),
      t.g,
    )
    if (t.d != null) notify(3, title(t) + ' · ' + resource(t.v).name + '. Подача в ' + pickup(t), t.d)
    t.reminded = true
  }
}
function reminders() {
  for (const t of db.tours) {
    if (+new Date(t.date + 'T' + t.start) - stamp() <= 3600000) remind(t)
  }
  save()
}
const kopecks = (n) => Math.round(n * 100)
const momentLabel = (time) => (time ? new Date(time).toLocaleString('ru') : '—')
const pickup = (t) => (t.pickupTime || timeBefore(t, 15)) + ' · ' + (t.pickupPoint || t.point)
const tripDate = (t) => (t.started ? day(0, t.started) : t.date)
const waiting = 'Ожидает подтверждения',
  confirmed = 'Подтверждена',
  rejected = 'Отказ банка',
  disputed = 'На сверке'
function archiveVersion(kind, item) {
  ;(db.versions ??= []).push({ kind, at: stamp(), item: structuredClone(item) })
}
function recordChange(b, next, actor) {
  if (b.state === next) return
  ;(b.changes ??= []).push({ at: stamp(), from: b.state, to: next, actor })
  b.state = next
}
const operationsFor = (b) => db.bank.filter((o) => o.contract === b.id)
const returnedSum = (b) =>
  [
    ...new Map(
      operationsFor(b)
        .filter((o) => o.original && o.status === confirmed)
        .map((o) => [o.code, o.amount]),
    ).values(),
  ].reduce((s, n) => s + n, 0)
function requestBank(b, amount, original = null, time = stamp()) {
  const id = db.bank.length + 1
  const op = {
    request: 'REQ-' + id,
    code: 'BANK-' + id,
    contract: b.id,
    trip: b.t,
    amount,
    original,
    sent: time,
    status: waiting,
  }
  db.bank.push(op)
  return op
}
function settle(op, status, reason = '', at = stamp()) {
  if (op.status === confirmed) return
  ;(op.history ??= []).push({ from: op.status, to: status, reason, at })
  Object.assign(op, { status, reason, at })
}
// Существующие договоры получают реквизиты без повторной продажи.
if (!db.bank) {
  db.bank = []
  for (const b of db.bookings) {
    b.version = 1
    b.created = b.until ? b.until - 900000 : b.payment
    if (b.payment || b.state === pending) {
      b.invoiceAt ??= b.created
      if (b.payment) b.signedAt ??= b.payment
      const op = requestBank(b, kopecks(tour(b.t).price), null, b.payment || b.invoiceAt)
      if (!b.payment) continue
      settle(op, confirmed, '', b.payment)
      b.bankCode = op.code
      b.late = !!b.cancelRequested
      if (!b.late) b.issued = b.payment
      if (b.refund || b.issue || b.failed) {
        const ret = requestBank(b, op.amount, op.code, b.refund || b.payment)
        settle(ret, b.refund ? confirmed : rejected, b.refund ? '' : 'Отказ банка', ret.sent)
      }
    }
  }
}
function refund(b, outcome = 'ok') {
  if (!b.payment || b.failed || (b.issue && !b.retried)) return
  const ops = operationsFor(b)
  const paidOp = ops.find((o) => o.code === b.bankCode && o.status === confirmed)
  if (!paidOp) return
  const due = Math.max(0, Math.min(b.entitlement ?? paidOp.amount, paidOp.amount - returnedSum(b)))
  let op = ops.find((o) => o.original && o.status === waiting)
  if (!op) {
    if (!due) {
      b.zeroRefund = !b.refund
      return
    }
    op = requestBank(b, due, paidOp.code)
  }
  if (outcome === 'wait') return
  if (outcome === 'no') {
    settle(op, rejected, 'Банк отклонил возврат по исходной операции')
    if (b.retried) return finalRefusal(b, op.reason)
    b.issue = true
    notify(0, 'Возврат по договору № ' + b.id + ' · ' + op.code + ' · ' + op.reason)
    return
  }
  settle(op, confirmed)
  b.refund = op.at
  b.issue = false
  if (b.mine) notify(1, 'Возврат по договору № ' + b.id + ' подтверждён. ' + money(op.amount / 100))
}
function finalRefusal(b, reason) {
  b.issue = false
  b.failed = reason
  if (b.mine) notify(1, 'Возврат № ' + b.id + ' отклонён. ' + reason)
}
function cancel(b, outcome = 'ok', actor = 'Бюро') {
  if (!active(b) || b.cancelRequested) return
  b.cancelRequested = stamp()
  if (b.state === pending) return
  recordChange(b, cancelled, actor)
  refund(b, outcome)
}
function payment(b, outcome, amount = tour(b.t).price) {
  expire()
  const t = tour(b.t)
  if (![reserved, awaitingPayment, pending].includes(b.state)) return 'Оплата недоступна · ' + b.state
  let op = operationsFor(b).find((o) => !o.original && [waiting, disputed].includes(o.status))
  if (b.state !== pending) {
    if (t.status !== planned || b.cancelRequested) return 'Продажи закрыты'
    if (kopecks(amount) !== kopecks(t.price)) return 'Оплатите полную сумму счёта · ' + money(t.price)
    b.invoiceAt ??= stamp()
    op = requestBank(b, kopecks(t.price))
    recordChange(b, pending, 'Клиент')
  }
  if (!op || (op.status === disputed && role !== 0)) return 'Требуется сверка администратором'
  if (outcome === 'wait') return
  if (outcome === 'mismatch' || outcome === 'wrongCode') {
    settle(
      op,
      disputed,
      outcome === 'mismatch' ? 'Сумма ответа банка не совпадает со счётом' : 'Код запроса не совпадает',
    )
    notify(0, 'Проверьте платёж ' + op.code + ' по договору № ' + b.id)
    return
  }
  if (outcome === 'no') {
    settle(op, rejected, 'Банк отклонил платёж. Списания нет.')
    recordChange(
      b,
      b.cancelRequested || t.status !== planned ? cancelled : b.until <= stamp() ? expired : awaitingPayment,
      'Банк',
    )
    return op.reason
  }
  settle(op, confirmed)
  b.signedVersion ??= b.version
  b.signedAt ??= op.at
  b.payment = op.at
  b.bankCode = op.code
  if (t.status !== planned || b.cancelRequested) {
    b.late = true
    recordChange(b, cancelled, 'Банк')
    refund(b)
    return
  }
  b.issued = stamp()
  recordChange(b, paid, 'Банк')
  notify(1, 'Выдан билет № ' + b.id + ' · ' + title(t))
}
