import { useTrips } from './trips'
import { Summary } from './ui'
import { Cover, Format } from './catalog'
import { Filters, useFilters, dates, dayOrder, tripData, types, timing, statuses } from './filters'
import React, { useEffect, useRef, useState } from 'react'
import { api, useData, useList, useSave } from './api'
import {
  Action,
  Upload,
  PrivateImage,
  Badge,
  Field,
  Form,
  Modal,
  State,
  Title,
  iso,
  local,
  matches,
  stamp,
  useApp,
} from './ui'
export function TourReport({ id }) {
  const q = useData('/tours/' + id + '/report'),
    r = q.data
  return (
    <>
      <State q={q} />
      {r && (
        <section className="panel">
          <h3>Отчёт гида · {r.outcome}</h3>
          <p>
            {stamp(r.actualStart)} — {stamp(r.actualEnd)}
          </p>
          <p>
            Явка · {r.present} / Неявка · {r.absent}
          </p>
          <p>
            {r.reason} {r.deviations}
          </p>
          {r.incidents?.map((i) => (
            <p key={i.id}>
              {stamp(i.occurredAt)} · {i.description} · {i.decision || 'Без решения'}
            </p>
          ))}
        </section>
      )}
    </>
  )
}
function Scanner({ onCode }) {
  const ref = useRef(),
    [error, set] = useState('')
  useEffect(() => {
    let stream,
      timeout,
      stopped = false
    const stop = () => {
      clearTimeout(timeout)
      stream?.getTracks().forEach((t) => t.stop())
    }
    async function scan() {
      try {
        const { default: decode } = await import('jsqr')
        if (stopped) return
        stream = await navigator.mediaDevices.getUserMedia({
          video: { facingMode: { ideal: 'environment' } },
        })
        if (stopped) return stop()
        const video = ref.current,
          canvas = document.createElement('canvas'),
          ctx = canvas.getContext('2d', { willReadFrequently: true })
        video.srcObject = stream
        await video.play()
        function frame() {
          if (stopped) return
          if (video.videoWidth && video.videoHeight) {
            const w = (canvas.width = Math.min(800, video.videoWidth)),
              h = (canvas.height = Math.round((w * video.videoHeight) / video.videoWidth))
            ctx.drawImage(video, 0, 0, w, h)
            const result = decode(ctx.getImageData(0, 0, w, h).data, w, h)
            if (result) {
              stop()
              onCode(result.data)
              return
            }
          }
          timeout = setTimeout(frame, 180)
        }
        frame()
      } catch {
        stop()
        set('Камера недоступна. Разрешите доступ по HTTPS или введите номер вручную.')
      }
    }
    scan()
    return () => {
      stopped = true
      stop()
    }
  }, [])
  return error ? <p className="error">{error}</p> : <video playsInline muted ref={ref} />
}
export function Group({ id, active, people, state }) {
  const { admin, go } = useApp()
  const [attendance, filter] = useState(''),
    [query, find] = useState(''),
    [scan, set] = useState(false),
    [selected, choose] = useState(null)
  const path = '/tours/' + id,
    remote = useData(!admin && query.trim() ? path + '/group?q=' + encodeURIComponent(query.trim()) : null)
  const byPhone = people.filter((p) => p.phone.includes(query.trim()))
  const local = admin
    ? people.filter((p) => matches(query, p.name, p.phone, p.number))
    : !query.trim()
      ? people
      : [...new Map([...remote.rows, ...byPhone].map((p) => [p.number, p])).values()]
  const participants = local.filter((p) => !attendance || attendance === p.attendance)
  return (
    <div id="roster">
      <div className="spread rosterTitle">
        <div className="rosterCounts">
          <h2>Участники · {people.length}</h2>
          <b>
            Явка · {people.filter((p) => p.attendance === 'Присутствовал').length} из {people.length}
          </b>
        </div>
        <div className="rosterActions">
          {active && (
            <button className="secondary" onClick={() => set(!scan)}>
              {scan ? 'Выключить камеру' : 'Проверить QR или номер'}
            </button>
          )}
          <button className="bare" onClick={() => window.scrollTo(0, 0)}>
            К экскурсии ↑
          </button>
        </div>
      </div>
      <div className="rosterFilters">
        <label>
          Поиск участника
          <input
            type="search"
            value={query}
            onChange={(e) => find(e.target.value)}
            placeholder="ФИО, билет или телефон"
          />
        </label>
        <label>
          Явка
          <select value={attendance} onChange={(e) => filter(e.target.value)}>
            <option value="">Все участники</option>
            <option value="Присутствовал">Присутствовали</option>
            <option>Не проверен</option>
            <option value="Не явился">Не явились</option>
          </select>
        </label>
      </div>
      {scan && (
        <Scanner
          onCode={(v) => {
            find(v)
            filter('')
            set(false)
          }}
        />
      )}
      <State
        q={remote.isLoading || remote.error ? remote : state}
        empty={
          !participants.length &&
          (people.length ? 'Никого не нашли. Проверьте поиск и фильтр.' : 'Нет действующих билетов')
        }
      />
      <section className="participants">
        <div className="member captions">
          <span>Билет</span>
          <span>Участник</span>
          <span>Телефон</span>
          <span>{admin ? 'Явка и договор' : 'Регистрация'}</span>
        </div>
        {participants.map((p) => (
          <div key={p.number} className="member">
            <span>№ {p.number}</span>
            <b>{p.name}</b>
            <span>{p.phone}</span>
            <div>
              {admin ? (
                <>
                  <Badge>{p.attendance}</Badge>
                  {p.contract && (
                    <button onClick={() => go('contracts', { number: p.contract })}>№ {p.contract}</button>
                  )}
                </>
              ) : active && p.attendance === 'Не проверен' ? (
                <>
                  <small>Не проверен</small>
                  <button className="secondary" onClick={() => choose(p)}>
                    Отметить
                  </button>
                </>
              ) : (
                <Badge>{p.attendance}</Badge>
              )}
            </div>
          </div>
        ))}
      </section>
      {selected && (
        <Modal title={selected.name} close={() => choose(null)}>
          <Form
            save={() => api(path + '/check-in', 'POST', { ticket: selected.number, identityConfirmed: true })}
            label="Зарегистрировать"
            submitClass="positive"
            done={() => {
              choose(null)
              find('')
            }}
          >
            <p>
              {selected.number} · {selected.phone}
            </p>
            <label>
              <input type="checkbox" required />
              Личность и билет проверены
            </label>
          </Form>
        </Modal>
      )}
    </div>
  )
}
export function Finish({ id, close }) {
  const [interrupted, set] = useState(false)
  return (
    <Form
      label="Отправить итоговый отчёт"
      submitClass={interrupted ? 'destructive' : 'positive'}
      done={close}
      save={(v) => api('/tours/' + id + '/report', 'POST', v)}
    >
      <Field name="status" label="Итог" onChange={(e) => set(e.target.value === 'Прервана')}>
        <option>Проведена</option>
        <option>Прервана</option>
      </Field>
      {interrupted && <Field name="reason" label="Причина прерывания" />}
      <Field label="Отклонения от программы" name="deviations" type="textarea" optional />
    </Form>
  )
}
export function Assignments() {
  const { user, go, page } = useApp(),
    guide = user.role === 'GUIDE',
    data = useTrips()
  const fields = {
    status: ['Статус', statuses.slice(0, 4)],
    ...dates,
    ...(guide
      ? { format: types }
      : {
          guide: ['Гид', [...new Set(data.rows.map((t) => t.guide))]],
          bus: ['Автобус', [...new Set(data.rows.map((t) => t.plate).filter(Boolean))]],
        }),
    timing,
    sort: dayOrder,
  }
  const list = useFilters(page, data.rows, tripData)
  return (
    <>
      <Title>{guide ? 'Мои экскурсии' : 'Мои рейсы'}</Title>
      <Filters list={list} fields={fields} placeholder="Маршрут, сотрудник или место сбора" />
      <State q={data.state} empty={list.error || (!list.rows.length && 'Нет доступных экскурсий')} />
      <div className="cards">
        {list.rows.map((t) => (
          <section key={t.id}>
            <Cover item={t} />
            <article>
              <Format format={t.format} />
              <Summary t={t} />
              <p>{t.stops?.map((p) => p.name).join(' → ')}</p>
              <Badge>{t.status}</Badge>
              <p>{[t.guide, t.plate].filter(Boolean).join(' · ')}</p>
              {!guide && (
                <p>
                  <b>
                    Подача в {stamp(t.pickupAt)} · {t.pickupPlace}
                  </b>
                </p>
              )}
              <button className="primary" onClick={() => go(page, { trip: t.id })}>
                {!t.published && t.status === 'Запланирована'
                  ? 'Согласование'
                  : guide
                    ? 'Список группы'
                    : 'Открыть'}
              </button>
            </article>
          </section>
        ))}
      </div>
    </>
  )
}
const links = (v) => v.split(/\s+/).filter(Boolean)
function IncidentPhotos({ photos }) {
  const [urls, set] = useState(photos?.join('\n') || '')
  return (
    <>
      <Upload
        purpose="incident"
        onUploaded={(url) => set((old) => [old.trim(), url].filter(Boolean).join('\n'))}
      />
      <label>
        Ссылки на фото, по одной в строке
        <textarea name="photos" value={urls} onChange={(e) => set(e.target.value)} />
      </label>
    </>
  )
}
export function IncidentDecision({ id }) {
  const request = useSave((decision) => api('/incidents/' + id, 'PATCH', { decision }))
  return (
    <div className="decisionButtons" role="group" aria-label="Решение по экскурсии">
      {['Продолжить', 'Прекратить'].map((decision) => (
        <button
          type="button"
          key={decision}
          className={decision === 'Продолжить' ? 'positive' : 'danger'}
          disabled={request.isPending}
          onClick={() => {
            if (confirm(decision + ' экскурсию? Решение нельзя изменить.')) request.mutate(decision)
          }}
        >
          {decision}
        </button>
      ))}
      {request.error && (
        <span role="alert" className="error">
          {request.error.message}
        </span>
      )}
    </div>
  )
}
export function Incidents({ initial }) {
  const { admin, go } = useApp(),
    [edit, open] = useState(null),
    trips = useTrips()
  const q = useList('/incidents', 20000),
    options = trips.rows.map((t) => (
      <option key={t.id} value={t.id}>
        {stamp(t.startsAt)} · {t.route}
      </option>
    ))
  const all = q.rows.map((i) => ({ ...i, trip: trips.lookup.get(i.tourId) }))
  if (!admin)
    for (const t of trips.rows)
      if (['Проводится', 'Запланирована'].includes(t.status) && !all.some((i) => i.tourId === t.id))
        all.push({ tourId: t.id, trip: t })
  const list = useFilters(
    'incidents',
    all,
    (i) => ({
      ...tripData(i.trip || {}),
      tour: i.tourId,
      search: [i.trip?.route, i.description].join(' '),
      incident: !i.id ? 'none' : i.decision ? 'closed' : 'open',
    }),
    { tour: initial || '' },
  )
  const tour = list.values.tour || ''
  const fields = {
    incident: [
      'Происшествия',
      [
        ['open', 'Ожидают решения'],
        ['closed', 'Решённые'],
        ...(!admin ? [['none', 'Без происшествий']] : []),
      ],
    ],
    status: ['Статус', statuses],
    ...dates,
    tour: ['Экскурсия', trips.rows.map((t) => [t.id, stamp(t.startsAt) + ' · ' + t.route])],
  }
  const close = () => open(null)
  return (
    <>
      <Title
        action={
          <button className="primary" onClick={() => open({ tourId: tour })}>
            Новое происшествие
          </button>
        }
      >
        {admin ? 'Происшествия' : 'Управление экскурсиями'}
      </Title>
      <Filters fields={fields} list={list} placeholder="Маршрут или описание" />
      <State q={trips.state} />
      <State q={q} empty={list.error || (!list.rows.length && 'Нет происшествий')} />
      {list.rows.map((i) =>
        !i.id ? (
          <section key={i.tourId}>
            <div className="row">
              <div className="grow">
                <Summary t={i.trip} />
              </div>
              <Badge>{i.trip.status}</Badge>
              <button onClick={() => go('incidents', { trip: i.tourId })}>Открыть экскурсию</button>
            </div>
          </section>
        ) : (
          <section className="panel incidentCard" key={i.id}>
            <button className="bare textLink" onClick={() => go('incidents', { trip: i.tourId })}>
              {i.trip?.route || 'Открыть экскурсию'}
            </button>
            <small>{stamp(i.occurredAt)}</small>
            <h3>{i.description}</h3>
            {i.photos?.map((url) =>
              url.startsWith('/api/v1/uploads/') ? (
                <PrivateImage preview key={url} path={url.slice(7)} alt="Фото происшествия" />
              ) : (
                <a href={url} target="_blank" rel="noreferrer" key={url}>
                  <img src={url} className="private" alt="Фото происшествия" />
                </a>
              ),
            )}
            <div className="incidentActions">
              <Badge>{i.decision || 'Ожидает решения'}</Badge>
              {admin && !i.decision && <IncidentDecision id={i.id} />}
              <div className="recordButtons" role="group" aria-label="Запись о происшествии">
                <button className="secondary" onClick={() => open(i)}>
                  Изменить
                </button>
                {admin && (
                  <Action path={'/incidents/' + i.id} method="DELETE" ask="Удалить запись?">
                    Удалить
                  </Action>
                )}
              </div>
            </div>
          </section>
        ),
      )}
      {edit && (
        <Modal title="Происшествие" close={close}>
          <Form
            done={close}
            save={(v) =>
              api('/incidents' + (edit.id ? '/' + edit.id : ''), edit.id ? 'PUT' : 'POST', {
                ...v,
                occurredAt: iso(v.occurredAt),
                photos: links(v.photos),
              })
            }
          >
            {!edit.id && (
              <Field label="Экскурсия" name="tourId" value={edit.tourId}>
                {options}
              </Field>
            )}
            <Field
              label="Время по Москве"
              name="occurredAt"
              type="datetime-local"
              value={local(edit.occurredAt || Date.now())}
            />
            <Field label="Описание" name="description" type="textarea" value={edit.description} />
            <IncidentPhotos photos={edit.photos} />{' '}
          </Form>
        </Modal>
      )}
    </>
  )
}
