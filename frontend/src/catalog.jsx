import { useTrips } from './trips'
import { dayLabel, minutesLabel, fullName, Summary } from './ui'
import { Filters, useFilters, catalogFields, tripData, routeField, dates, dayOrder } from './filters'
import React, { useState, useEffect, useRef } from 'react'
import { api, useList } from './api'
import {
  Action,
  Field,
  Form,
  Icon,
  Modal,
  PrivateImage,
  photoError,
  State,
  Title,
  date,
  money,
  stamp,
  time,
  useApp,
} from './ui'
import { faq, panorama } from './art'
import { routePhotos } from './photos'
export function Cover({ item, compact = false, index = 0 }) {
  const src = routePhotos(item)[index]
  if (src?.startsWith('/api/v1/uploads/'))
    return <PrivateImage path={src.slice(7)} alt="" className={compact ? 'scene' : 'cover'} />
  if (!src)
    return (
      <span
        className={compact ? 'artSmall' : 'artWide'}
        dangerouslySetInnerHTML={{ __html: panorama(0, !compact) }}
      />
    )
  const fallback = '/photos/' + (item?.format === 'BUS' ? '0-3' : '0-8') + '.webp'
  return (
    <img
      loading="lazy"
      decoding="async"
      className={compact ? 'scene' : 'cover'}
      alt=""
      src={src || fallback}
      onError={(e) => {
        if (e.currentTarget.getAttribute('src') !== fallback) e.currentTarget.src = fallback
      }}
    />
  )
}
export function Format({ format }) {
  return (
    <small>
      <Icon name={format === 'BUS' ? 'bus' : 'walk'} />
      {format === 'BUS' ? 'Автобусная' : 'Пешеходная'}
    </small>
  )
}
function Finder() {
  const { go } = useApp()
  return (
    <form
      className="tripFinder"
      onSubmit={(e) => {
        e.preventDefault()
        const { date, format, maxPrice } = Object.fromEntries(new FormData(e.target))
        go('catalog', { after: date, before: date, format, maxPrice, availability: 'yes' })
      }}
    >
      <Field label="Когда поедем?" name="date" type="date" optional min={date(Date.now())} />
      <Field label="Формат" name="format" optional>
        <option value="">Любой формат</option>
        <option value="WALKING">Пешком</option>
        <option value="BUS">На автобусе</option>
      </Field>
      <Field label="Цена за человека" name="maxPrice" optional>
        <option value="">Любая цена</option>
        {[1000, 1500, 2000, 2500].map((v) => (
          <option key={v} value={v}>
            До {money(v)}
          </option>
        ))}
      </Field>
      <button className="primary">
        <Icon name="search" />
        Найти экскурсии
      </button>
    </form>
  )
}
function Intro({ items, open }) {
  const [index, set] = useState(0),
    i = index % Math.max(1, items.length),
    t = items[i]
  return (
    <div className="discovery">
      <div className="intro">
        <span className="city">
          <Icon name="pin" /> Санкт-Петербург и Петергоф
        </span>
        <h1>
          Петербург
          <br />
          <i>в деталях</i>
        </h1>
        <p>
          Пройдите сквозь арки старых дворов, посмотрите на город с набережных или отправьтесь к фонтанам
          Петергофа вместе с местным гидом.
        </p>
      </div>
      <div className="featureImage" aria-live="polite">
        {t ? (
          <button className="postcard" onClick={() => open(t)}>
            <Cover item={t} />
            <span>
              <small>
                Маршруты · {i + 1} / {items.length}
              </small>
              <strong>
                {t.route} <Icon name="right" />
              </strong>
            </span>
          </button>
        ) : (
          <Cover />
        )}
        {items.length > 1 && (
          <div className="turn">
            {[-1, 1].map((d) => (
              <button
                key={d}
                aria-label={d < 0 ? 'Предыдущий маршрут' : 'Следующий маршрут'}
                onClick={() => set(i + d + items.length)}
              >
                <Icon name={d < 0 ? 'left' : 'right'} />
              </button>
            ))}
          </div>
        )}
      </div>
      <Finder />
    </div>
  )
}
export function Catalog({ home, initial }) {
  const { go, page, preferences } = useApp()
  const open = (t) => go(page, { trip: t.id })
  const q = useList(home ? '/catalog' : '/catalog?availability=all', 30000),
    contracts = useList('/contracts'),
    own = useList(home ? '/departures' : null)
  const list = useFilters(home ? 'features' : 'catalog', q.rows, tripData, Object.fromEntries(initial || []))
  const items = list.rows
  const unique = [...new Map([...items].reverse().map((t) => [t.routeId, t])).values()].sort((a, b) =>
    a.startsAt.localeCompare(b.startsAt),
  )
  const active = contracts.rows.filter((c) =>
    ['Оплачен', 'Зарезервирован', 'Ожидает оплаты'].includes(c.status),
  )
  const next = own.rows
    .filter((t) => t.status === 'Запланирована' && active.some((c) => c.tourId === t.id))
    .sort((a, b) => new Date(a.startsAt) - new Date(b.startsAt))[0]
  return (
    <>
      {home ? (
        <>
          <Intro items={unique} open={open} />
          {next && (
            <section className="nextBooking">
              <div className="row">
                <Icon name="calendar" />
                <div className="grow">
                  <small>Ваша ближайшая экскурсия</small>
                  <h3>{next.route}</h3>
                  {stamp(next.startsAt)} · {next.meetingPoint}
                </div>
                <button
                  onClick={() => go('personal', { number: active.find((c) => c.tourId === next.id).number })}
                >
                  К договору
                </button>
              </div>
            </section>
          )}
          <div className="spread homeHeading">
            <h2>Ближайшие экскурсии</h2>
            <button
              className="bare"
              onClick={() => {
                delete preferences.catalog
                go('catalog')
              }}
            >
              Весь каталог <Icon name="right" />
            </button>
          </div>
        </>
      ) : (
        <>
          <Title>Каталог экскурсий</Title>
          <Filters list={list} fields={catalogFields} placeholder="Маршрут, место или гид" />
        </>
      )}
      <State q={q} empty={list.error || (!items.length && 'Пока нет подходящих экскурсий')} />
      <div className="catalogGrid">
        {(home ? unique.slice(0, 3) : items).map((t) => (
          <button key={t.id} className="tourCard offer" onClick={() => open(t)}>
            <span className="tourArt">
              <Cover item={t} />
              <Format format={t.format} />
            </span>
            <span className="tourBody">
              <small>
                {dayLabel(t.startsAt)} · {time(t.startsAt)} <span>·</span> {minutesLabel(t.minutes)}
              </small>
              <strong>{t.route}</strong>
              <span className="meeting">
                <Icon name="pin" />
                {t.meetingPoint}
              </span>
              <span className="fare">
                <b>{money(t.price)}</b>
                <span>{t.freeSeats ? 'Свободно ' + t.freeSeats + ' из ' + t.seatLimit : 'Мест нет'}</span>
                <Icon name="right" />
              </span>
            </span>
          </button>
        ))}
      </div>
      {home && (
        <>
          <div className="storyBand">
            <img src="/photos/0-8.webp" alt="Дома вдоль набережной Мойки" />
            <div>
              <small>О бюро «БамБам»</small>
              <h2>От Сенной до Петергофа</h2>
              <p>
                Наши гиды показывают, как устроен город. На прогулке по дворам вы узнаете, зачем архитектору
                понадобился круглый двор. На Сенной сравните современный Петербург с описаниями в романе
                Достоевского.
              </p>
              <p>
                Пешком удобно исследовать один квартал. Чтобы посмотреть оба берега Невы или съездить за
                город, выбирайте поездку на автобусе с остановками. У бюро свой автопарк. Все программы
                рассчитаны на взрослых от 18 лет.
              </p>
              <div>
                <button onClick={() => go('catalog', { format: 'WALKING' })}>
                  <Icon name="walk" />
                  Пешком
                </button>
                <button onClick={() => go('catalog', { format: 'BUS' })}>
                  <Icon name="bus" />
                  На автобусе
                </button>
              </div>
            </div>
          </div>
          <div className="travelNotes">
            <div>
              <h2>Перед поездкой</h2>
              <p>Проверьте время встречи и сохраните билет на телефоне.</p>
            </div>
            <section>
              {faq.map(([a, b]) => (
                <details key={a}>
                  <summary>{a}</summary>
                  <p>{b}</p>
                </details>
              ))}
            </section>
          </div>
        </>
      )}
    </>
  )
}
export function Reviews({ routeId }) {
  const { admin, user, go, page } = useApp(),
    mine = !admin && !routeId,
    [edit, set] = useState(null)
  const q = useList('/reviews' + (mine ? '?mine=true' : routeId ? '?routeId=' + routeId : '')),
    eligible = useList(mine ? '/reviews/eligible' : null)
  const trips = useTrips({ skip: !!routeId }),
    contracts = useList(admin || mine ? '/contracts' : null)
  const authors = new Map(contracts.rows.map((c) => [c.tourId + c.clientId, c.passenger.name]))
  const all = [...eligible.rows.map((tourId) => ({ tourId, rating: 0, clientId: user.id })), ...q.rows].map(
    (r) => ({
      ...r,
      trip: trips.lookup.get(r.tourId),
      author:
        r.author ||
        authors.get(r.tourId + r.clientId) ||
        (r.clientId === user.id ? fullName(user) : 'Участник экскурсии'),
    }),
  )
  const list = useFilters(routeId ? 'routeReviews' : 'reviews', all, (r) => ({
    ...tripData(r.trip || {}),
    score: r.rating,
    photo: r.photo ? 'yes' : 'no',
    search: [r.author, r.trip?.route, r.text].join(' '),
  }))
  const fields = {
    score: [
      'Оценка',
      [
        [5, '5 звёзд'],
        [4, '4 звезды'],
        [3, '3 звезды'],
        [2, '2 звезды'],
        [1, '1 звезда'],
        ...(mine ? [[0, 'Без оценки']] : []),
      ],
    ],
    photo: [
      'Фотография',
      [
        ['yes', 'С фото'],
        ['no', 'Без фото'],
      ],
    ],
    route: routeField(all.map((r) => r.trip).filter(Boolean)),
    ...dates,
    sort: dayOrder,
  }
  function save(v) {
    const data = new FormData()
    for (const [k, val] of Object.entries(v)) if (k !== 'photo' || val.size) data.append(k, val)
    return api('/reviews' + (edit.id ? '/' + edit.id : ''), edit.id ? 'PATCH' : 'POST', data)
  }
  return (
    <>
      {routeId ? (
        <h2>
          Отзывы
          {all.length > 0 && (
            <>
              {' '}
              · {all.length}{' '}
              <span className="rating">
                ★ {(all.reduce((s, r) => s + r.rating, 0) / all.length).toFixed(1)}
              </span>
            </>
          )}
        </h2>
      ) : (
        <>
          <Title>{mine ? 'Мои отзывы' : 'Отзывы'}</Title>
          <Filters list={list} fields={fields} placeholder="Автор, маршрут или текст" />
          <State q={trips.state} />
          <State q={eligible} />
        </>
      )}
      <State
        q={q}
        empty={list.error || (!all.length && (routeId ? 'У этого маршрута пока нет оценок.' : 'Нет отзывов'))}
      />
      <section>
        {list.rows.map((r) => (
          <div className="row" key={r.id || r.tourId}>
            <div className="grow">
              {routeId ? (
                <b>{r.author}</b>
              ) : (
                <>
                  <b>
                    {r.trip ? (
                      <button className="bare textLink" onClick={() => go(page, { trip: r.tourId })}>
                        {r.trip.route}
                      </button>
                    ) : (
                      'Экскурсия'
                    )}
                  </b>
                  <p>
                    {r.author}
                    {r.trip && ' · ' + dayLabel(r.trip.startsAt)}
                  </p>
                </>
              )}
              <p>{r.text}</p>
              {r.photo && <PrivateImage preview path={'/reviews/' + r.id + '/photo'} alt="Фото отзыва" />}
            </div>
            {r.rating ? (
              <>
                <strong className="stars">{'★'.repeat(r.rating)}</strong>
                {mine && (
                  <button className="secondary" onClick={() => set(r)}>
                    Изменить
                  </button>
                )}
              </>
            ) : (
              <button className="primary" onClick={() => set(r)}>
                Оставить отзыв
              </button>
            )}
          </div>
        ))}
      </section>
      {edit && (
        <Modal title="Отзыв об экскурсии" close={() => set(null)}>
          <Form save={save} done={() => set(null)} label="Опубликовать">
            {!edit.id && <input type="hidden" name="tourId" value={edit.tourId} />}
            {edit.trip && <Summary t={edit.trip} />}
            <fieldset className="ratingPicker">
              <legend>Оценка</legend>
              {[1, 2, 3, 4, 5].map((n) => (
                <label key={n}>
                  <input
                    type="radio"
                    name="rating"
                    value={n}
                    aria-label={n + ' из 5'}
                    defaultChecked={n === (edit.rating || 5)}
                  />
                  <span>★</span>
                </label>
              ))}
            </fieldset>
            <Field label="Комментарий" type="textarea" optional name="text" value={edit.text} />
            <ReviewPhoto current={edit.photo} />
            {edit.id && (
              <Action
                path={'/reviews/' + edit.id}
                method="DELETE"
                ask="Удалить отзыв?"
                done={() => set(null)}
              >
                Удалить отзыв
              </Action>
            )}
          </Form>
        </Modal>
      )}
    </>
  )
}

function ReviewPhoto({ current }) {
  const input = useRef()
  const [src, set] = useState('')
  const [error, fail] = useState('')
  const [remove, clear] = useState(false)
  useEffect(
    () => () => {
      if (src) URL.revokeObjectURL(src)
    },
    [src],
  )
  function choose(file) {
    const message = photoError(file)
    input.current.setCustomValidity(message)
    fail(message)
    set(file && !message ? URL.createObjectURL(file) : '')
    if (!file) input.current.value = ''
  }
  return (
    <>
      <label>
        {current ? 'Заменить фото' : 'Фото'} · до 12 МБ
        <input
          ref={input}
          type="file"
          name="photo"
          accept="image/jpeg,image/png,image/webp"
          disabled={remove}
          onChange={(e) => choose(e.target.files[0])}
        />
      </label>
      {error && (
        <span className="error" role="alert">
          {error}
        </span>
      )}
      {(src || error) && (
        <div className="preview">
          {src && <img src={src} alt="Предпросмотр фото" />}
          <button type="button" onClick={() => choose(null)}>
            Отменить выбор
          </button>
        </div>
      )}
      {current && !src && !error && (
        <label>
          <input
            type="checkbox"
            name="removePhoto"
            value="true"
            checked={remove}
            onChange={(e) => clear(e.target.checked)}
          />
          Удалить фотографию
        </label>
      )}
    </>
  )
}
