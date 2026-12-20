import React, { useState } from 'react'
import { Icon, date, time, useApp, clean } from './ui'
// Условия поиска и сортировки из filters.js прототипа.
const searchText = (v) =>
  String(v ?? '')
    .toLowerCase()
    .replaceAll('ё', 'е')
    .replace(/\s+/g, ' ')
    .trim()
const choicesFor = (values) => values.map((v) => (Array.isArray(v) ? v : [v, v]))
const typeOptions = [
  ['WALKING', 'Пешеходная'],
  ['BUS', 'Автобусная'],
]
export const types = ['Формат', typeOptions]
export const dates = { after: ['Дата с', 'date'], before: ['Дата по', 'date'] }
export const timing = [
  'Начало',
  [
    ['morning', 'До 12:00'],
    ['day', '12:00 – 17:59'],
    ['evening', 'С 18:00'],
  ],
]
export const availability = [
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
export const dayOrder = [
  'Порядок',
  [
    ['late', 'Сначала поздние'],
    ['early', 'Сначала ранние'],
  ],
]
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
export const statuses = ['Запланирована', 'Проводится', 'Проведена', 'Прервана', 'Отменена']
export const catalogFields = {
  format: types,
  ...dates,
  availability,
  timing,
  maxPrice: ['Цена до, ₽', 'number'],
  maxHours: [
    'Длительность',
    [
      [2, 'До 2 часов'],
      [3, 'До 3 часов'],
      [5, 'До 5 часов'],
    ],
  ],
  sort: order,
}
export const routeField = (items) => [
  'Маршрут',
  [...new Map(items.filter((t) => t.route).map((t) => [t.routeId || t.route, t.route]))],
]
export const duration = (t) => Math.round((new Date(t.endsAt) - new Date(t.startsAt)) / 60000)
export const tripData = (t) => {
  const start = time(t.startsAt)
  return {
    search: [
      t.route,
      t.guide,
      t.driver,
      t.plate,
      t.meetingPoint,
      t.pickupPlace,
      t.description,
      ...(t.stops || []).map((p) => p.name),
    ].join(' '),
    route: t.routeId || t.route,
    guide: t.guideId || t.guide,
    driver: t.driverId || t.driver,
    bus: t.busId || t.plate,
    format: t.format,
    status: t.status,
    date: date(t.startsAt),
    start,
    timing: start < '12:00' ? 'morning' : start < '18:00' ? 'day' : 'evening',
    duration: duration(t),
    price: +t.price,
    availability: t.status && t.status !== 'Запланирована' ? 'closed' : t.freeSeats > 0 ? 'yes' : 'no',
  }
}
export function useFilters(key, items, dataFor, initial = {}) {
  const { preferences } = useApp()
  const [values, set] = useState(() => {
    if (key !== 'catalog') return preferences[key] || clean(initial)
    // Состояние конкретной записи истории переживает перезагрузку и возврат назад.
    const params = Object.entries(initial).filter(([k]) => k === 'search' || Object.hasOwn(catalogFields, k))
    return (
      history.state?.catalog ||
      (params.length ? clean(Object.fromEntries(params)) : preferences.catalog || {})
    )
  })
  function change(next) {
    preferences[key] = clean(next)
    if (key === 'catalog') history.replaceState({ ...history.state, catalog: preferences[key] }, '')
    set(preferences[key])
  }
  const rows = filterResults(items, dataFor, values)
  const error =
    values.before && values.after && values.before < values.after
      ? 'Дата окончания должна быть не раньше даты начала.'
      : values.maxPrice < 0 || values.minSeats < 0
        ? 'Цена и количество мест не могут быть отрицательными.'
        : items.length && !rows.length
          ? 'Ничего не найдено. Измените условия или сбросьте фильтры.'
          : ''
  return { values, change, rows, error, total: items.length, count: Object.keys(values).length }
}
export function Filters({ list, fields, placeholder, shown = list.rows.length, total = list.total }) {
  const { values, change, count } = list
  const [expanded, toggle] = useState(false)
  const collapsible = placeholder && Object.keys(fields).length > 2
  function bind(name) {
    return { name, value: values[name] ?? '', onChange: (e) => change({ ...values, [name]: e.target.value }) }
  }
  return (
    <>
      <div className={'filters' + (collapsible && !expanded ? ' compactFilters' : '')}>
        {placeholder && (
          <label className="findField">
            Поиск
            <span>
              <Icon name="search" />
              <input type="search" placeholder={placeholder} {...bind('search')} />
            </span>
          </label>
        )}
        {collapsible && (
          <button
            type="button"
            className="filterToggle"
            aria-expanded={expanded}
            onClick={() => toggle(!expanded)}
          >
            <Icon name="filter" />
            {expanded ? 'Свернуть фильтры' : 'Фильтры'}
            {count > (values.search ? 1 : 0) ? ' · ' + (count - (values.search ? 1 : 0)) : ''}
          </button>
        )}
        {Object.entries(fields).map(([name, [label, options]]) => (
          <label key={name}>
            {label}
            {Array.isArray(options) ? (
              <select {...bind(name)}>
                <option value="">
                  {name === 'sort' ? 'По умолчанию' : name === 'maxHours' ? 'Любая' : 'Все'}
                </option>
                {choicesFor(options).map(([v, text]) => (
                  <option key={v} value={v}>
                    {text}
                  </option>
                ))}
              </select>
            ) : (
              <input
                type={options}
                min={options === 'number' ? 0 : name === 'before' ? values.after : undefined}
                max={name === 'after' ? values.before : undefined}
                step={name === 'maxPrice' ? '0.01' : undefined}
                placeholder="Любое"
                {...bind(name)}
              />
            )}
          </label>
        ))}
      </div>
      <div className="filterInfo">
        <small aria-live="polite">
          Найдено {shown} из {total}
          {count ? ' · Условий: ' + count : ''}
        </small>
        <button className="bare" disabled={!count} onClick={() => change({})}>
          <Icon name="reset" />
          Сбросить
        </button>
      </div>
    </>
  )
}
