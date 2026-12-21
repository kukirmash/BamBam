import { useTrips } from './trips'
import { Filters, useFilters, availability, types, timing, statuses, tripData } from './filters'
import { Person } from './ui'
export { Dashboard } from './landing'
import React, { useState } from 'react'
import { api, useList } from './api'
import {
  Action,
  Badge,
  Field,
  Form,
  Icon,
  Modal,
  State,
  Title,
  clean,
  date,
  fullName,
  iso,
  local,
  time,
  useApp,
} from './ui'
import { Cover, Format } from './catalog'
import { History } from './history'

export const Directory = React.lazy(() => import('./directory').then((m) => ({ default: m.Directory })))
export { Reports } from './reports'
const today = () => date(Date.now())
const shift = (day, n) => date(+new Date(day + 'T12:00Z') + n * 86400000)
function Plan({ t, routes, staff, close }) {
  const points = useList('/points'),
    buses = useList('/buses'),
    [route, set] = useState(t.routeId || '')
  const bus = routes.find((r) => r.id === route)?.format === 'BUS'
  const [result, show] = useState(null)
  const revision = React.useRef(0)
  function payload(v) {
    const data = clean({ ...v, seatLimit: +v.seatLimit, startsAt: iso(v.startsAt), endsAt: iso(v.endsAt) })
    if (bus) data.pickupAt = iso(v.pickupAt)
    return data
  }
  async function preview(e) {
    const form = e.currentTarget.form
    if (!form.reportValidity()) return
    const current = ++revision.current
    show('Подбираем ресурсы…')
    try {
      const p = await api('/tours/preview', 'POST', {
        ...payload(Object.fromEntries(new FormData(form))),
        tourId: t.id,
      })
      if (current !== revision.current) return
      for (const key of ['guideId', 'driverId', 'busId']) {
        if (p[key]) form.elements.namedItem(key).value = p[key]
      }
      show('Предложение подставлено в форму. При сохранении доступность будет проверена повторно.')
    } catch (err) {
      if (current === revision.current) show(err.message)
    }
  }
  function save(v) {
    const data = payload(v)
    return api('/tours' + (t.id ? '/' + t.id : ''), t.id ? 'PUT' : 'POST', data)
  }
  function resource(label, name, items) {
    return (
      <Field label={label} optional name={name} value={t[name]}>
        <option value="">Подобрать автоматически</option>
        {items.map((x) => (
          <option key={x.id} value={x.id} disabled={!x.available}>
            {x.plate ? x.plate + ' · ' + x.capacity + ' мест' : fullName(x)}
            {!x.available ? ' · недоступен' : ''}
          </option>
        ))}
      </Field>
    )
  }
  return (
    <Form
      onChange={() => {
        revision.current++
        show(null)
      }}
      done={close}
      save={save}
      label="Сохранить экскурсию"
    >
      <State q={points} />
      <State q={buses} />
      <Field name="routeId" label="Маршрут" value={route} onChange={(e) => set(e.target.value)}>
        <option value="">Выберите маршрут</option>
        {routes.map((r) => (
          <option value={r.id} key={r.id}>
            {r.name}
          </option>
        ))}
      </Field>
      <Field key={points.rows.length} label="Место встречи" name="meetingPointId" value={t.meetingPointId}>
        <option value="">Выберите точку</option>
        {points.rows.map((p) => (
          <option key={p.id} value={p.id}>
            {p.name}
          </option>
        ))}
      </Field>
      <div className="row">
        <Field name="startsAt" label="Начало, МСК" type="datetime-local" value={local(t.startsAt)} />
        <Field name="endsAt" label="Окончание, МСК" type="datetime-local" value={local(t.endsAt)} />
      </div>
      <div className="row planPrice">
        <Field name="price" label="Цена, ₽" type="number" step=".01" min=".01" value={t.price} />
        <Field name="seatLimit" label="Лимит мест" type="number" min="1" value={t.seatLimit} />
      </div>
      {resource(
        'Гид',
        'guideId',
        staff.filter((x) => x.role === 'GUIDE'),
      )}
      {bus && (
        <>
          {resource(
            'Водитель',
            'driverId',
            staff.filter((x) => x.role === 'DRIVER'),
          )}
          <div key={buses.rows.length}>{resource('Автобус', 'busId', buses.rows)}</div>
          <div className="row">
            <Field name="pickupPlace" label="Место подачи" value={t.pickupPlace} />
            <Field name="pickupAt" label="Подача, МСК" type="datetime-local" value={local(t.pickupAt)} />
          </div>
        </>
      )}
      <button type="button" onClick={preview} disabled={points.isPending || buses.isPending}>
        Предпросмотр подбора
      </button>
      {result && <p role="status">{result}</p>}
    </Form>
  )
}
export function AdminActions({ t, data, contracts }) {
  const { go, back } = useApp(),
    [mode, set] = useState(''),
    close = () => set(''),
    path = '/tours/' + t.id
  return (
    <>
      <details>
        <summary>Договоры · {contracts.length}</summary>
        {contracts.map((c) => (
          <div className="row" key={c.number}>
            <button onClick={() => go('contracts', { number: c.number })}>№ {c.number}</button>
            {c.passenger.name}
            <Badge>{c.status}</Badge>
          </div>
        ))}
      </details>
      <History filter={{ tourId: t.id }} />
      <div className="tripControls">
        {t.status === 'Запланирована' && (
          <button className="secondary" onClick={() => set('edit')}>
            Замена ресурсов
          </button>
        )}
        <button onClick={() => go('incidents', { tourId: t.id })}>Происшествия</button>
        {t.status === 'Запланирована' && (
          <button className="danger" onClick={() => set('cancel')}>
            Отменить экскурсию
          </button>
        )}
        <Action path={path} method="DELETE" ask="Архивировать экскурсию?" done={back}>
          Архивировать
        </Action>
      </div>
      {mode === 'edit' && (
        <Modal title="Изменить план" close={close} wide>
          <Plan t={t} routes={data.routes} staff={data.staff} close={close} />
        </Modal>
      )}
      {mode === 'cancel' && (
        <Modal title="Отмена экскурсии" close={close}>
          <Form
            label="Отменить экскурсию"
            submitClass="destructive"
            done={close}
            save={(v) => api(path + '/status', 'PATCH', { ...v, status: 'Отменена' })}
          >
            <Field label="Причина отмены" name="reason" />
          </Form>
        </Modal>
      )}
    </>
  )
}
function Month({ from, rows, open, choose }) {
  const first = from.slice(0, 7) + '-01',
    offset = (new Date(first).getUTCDay() + 6) % 7
  return (
    <section className="month">
      {['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'].map((d) => (
        <b key={d}>{d}</b>
      ))}
      {Array.from({ length: 42 }, (_, i) => {
        const d = shift(first, i - offset)
        return (
          <div key={d} className={d.slice(0, 7) === first.slice(0, 7) ? '' : 'muted'}>
            <button className={d === today() ? 'primary' : 'bare'} onClick={() => choose(d)}>
              {d.slice(-2)}
            </button>
            {rows
              .filter((t) => date(t.startsAt) === d)
              .map((t) => (
                <button key={t.id} className="event" onClick={() => open(t.id)}>
                  {time(t.startsAt)} {t.route}
                </button>
              ))}
          </div>
        )
      })}
    </section>
  )
}
export function Schedule() {
  const { go, preferences } = useApp(),
    data = useTrips(),
    contracts = useList('/contracts', 30000)
  const [settings, update] = useState(
      preferences.scheduleView || { from: today(), calendar: false, expanded: false },
    ),
    { from, calendar, expanded } = settings
  function change(key, value) {
    preferences.scheduleView = { ...(preferences.scheduleView || settings), [key]: value }
    update(preferences.scheduleView)
  }
  const set = (d) => change('from', d),
    toggle = (v) => change('calendar', v),
    [creating, create] = useState(false),
    open = (id) => go('tours', { trip: id })
  const occupied = new Map(),
    tickets = new Map()
  for (const c of contracts.rows) {
    if (c.ticket?.status === 'Действует') tickets.set(c.tourId, (tickets.get(c.tourId) || 0) + 1)
    if (['Зарезервирован', 'Ожидает оплаты', 'Оплачен'].includes(c.status))
      occupied.set(c.tourId, (occupied.get(c.tourId) || 0) + 1)
  }
  const resource = (role) => data.staff.filter((s) => s.role === role).map((s) => [s.id, fullName(s)])
  const fields = {
    status: ['Статус', statuses],
    format: types,
    guide: ['Гид', resource('GUIDE')],
    driver: ['Водитель', resource('DRIVER')],
    bus: ['Автобус', data.buses.map((b) => [b.id, b.plate])],
    availability,
    timing,
    before: ['Дата по', 'date'],
  }
  const filters = useFilters('schedule', data.rows, (t) =>
    tripData({ ...t, freeSeats: t.seatLimit - (occupied.get(t.id) || 0) }),
  )
  const rows = filters.rows,
    within = (t) => (calendar ? date(t.startsAt).startsWith(from.slice(0, 7)) : date(t.startsAt) >= from),
    list = rows.filter(within)
  function move(n) {
    if (calendar) {
      const d = new Date(from.slice(0, 7) + '-01')
      d.setUTCMonth(d.getUTCMonth() + n)
      set(date(d))
    } else set(shift(from, n))
  }
  return (
    <>
      <Title
        action={
          <button className="primary" onClick={() => create(true)}>
            <Icon name="plus" />
            Новая экскурсия
          </button>
        }
      >
        Экскурсии
      </Title>
      <div className="toolbar">
        <button className="square" aria-label="Назад" onClick={() => move(-1)}>
          <Icon name="left" />
        </button>
        <label className="calendarPicker">
          <Icon name="calendar" />
          {new Date(from).toLocaleDateString('ru', {
            month: 'long',
            year: 'numeric',
            day: calendar ? undefined : 'numeric',
          })}
          <input
            aria-label="Дата"
            type="date"
            value={from}
            onChange={(e) => set(e.target.value || today())}
          />
        </label>
        <button className="square" aria-label="Вперёд" onClick={() => move(1)}>
          <Icon name="right" />
        </button>
        <button className="today" onClick={() => set(today())}>
          Сегодня
        </button>
        <div className="space" />
        <label className="search">
          <Icon name="search" />
          <input
            type="search"
            aria-label="Поиск экскурсий"
            placeholder="Поиск экскурсий"
            value={filters.values.search || ''}
            onChange={(e) => filters.change({ ...filters.values, search: e.target.value })}
          />
        </label>
        <button
          data-action="filter"
          aria-label="Фильтры"
          aria-expanded={expanded}
          className={expanded || filters.count ? 'active' : ''}
          onClick={() => change('expanded', !expanded)}
        >
          <Icon name="filter" />
          <span>Фильтры</span>
          {filters.count > 0 && <em>{filters.count}</em>}
        </button>
        <div className="switch">
          {['list', 'calendar'].map((name, i) => (
            <button
              key={name}
              className={calendar === !!i ? 'chosen' : ''}
              aria-label={i ? 'Календарь' : 'Список'}
              onClick={() => toggle(!!i)}
            >
              <Icon name={name} />
            </button>
          ))}
        </div>
      </div>
      {expanded && (
        <div className="scheduleTools">
          <Filters
            list={filters}
            fields={fields}
            shown={list.length}
            total={data.rows.filter(within).length}
          />
        </div>
      )}
      <State q={contracts} />
      <State q={data.state} empty={!calendar && !list.length && 'Нет экскурсий с выбранной даты'} />
      {calendar ? (
        <Month
          from={from}
          rows={rows}
          open={open}
          choose={(d) => {
            set(d)
            toggle(false)
          }}
        />
      ) : (
        [...new Set(list.map((t) => date(t.startsAt)))].map((d) => (
          <React.Fragment key={d}>
            <h2 className="day">
              {d === today() ? 'Сегодня, ' : ''}
              {new Date(d).toLocaleDateString('ru', { month: 'long', day: 'numeric' })} <span>·</span>
              <span>{new Date(d).toLocaleDateString('ru', { weekday: 'long' })}</span>
              <em>{list.filter((t) => date(t.startsAt) === d).length}</em>
            </h2>
            <section className="schedule">
              <div className="grid labels">
                <span>Время</span>
                <span>Экскурсия</span>
                <span>Гид</span>
                <span>Билеты</span>
                <span>Статус</span>
              </div>
              {list
                .filter((t) => date(t.startsAt) === d)
                .map((t) => (
                  <button className="grid triprow" key={t.id} onClick={() => open(t.id)}>
                    <span className="time">
                      {time(t.startsAt)}
                      <small>{time(t.endsAt)}</small>
                    </span>
                    <span className="trip">
                      <Cover item={t} compact />
                      <span>
                        {t.route}
                        <Format format={t.format} />
                      </span>
                    </span>
                    <Person name={t.guide} />
                    <span className="count">
                      {tickets.get(t.id) || 0} <span>/ {t.seatLimit}</span>
                      <i>
                        <u
                          style={{
                            width: (100 * (tickets.get(t.id) || 0)) / t.seatLimit + '%',
                            background: '#477afa',
                          }}
                        />
                      </i>
                    </span>
                    <Badge>
                      {t.published
                        ? t.seatLimit > (occupied.get(t.id) || 0)
                          ? 'Продажи открыты'
                          : 'Мест нет'
                        : t.status === 'Запланирована'
                          ? 'Согласование'
                          : t.status}
                    </Badge>
                    <Icon name="right" />
                  </button>
                ))}
            </section>
          </React.Fragment>
        ))
      )}
      {creating && (
        <Modal title="Новая экскурсия" wide close={() => create(false)}>
          <Plan t={{}} routes={data.routes} staff={data.staff} close={() => create(false)} />
        </Modal>
      )}
    </>
  )
}
