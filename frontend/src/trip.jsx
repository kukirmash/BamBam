import { calendarEvent } from './calendar'
import React, { useState, useRef, useLayoutEffect } from 'react'
import {
  PrivateImage,
  Action,
  Back,
  Badge,
  Icon,
  Person,
  State,
  Title,
  approval,
  dayLabel,
  money,
  minutesLabel,
  stamp,
  time,
  useApp,
} from './ui'
import { useList } from './api'
import { useTrips } from './trips'
import { duration } from './filters'
import { Format, Reviews } from './catalog'
import { Group, Finish, TourReport, IncidentDecision } from './work'
import { AdminActions } from './admin'
import { captions, panorama } from './art'
import credits from './credits.json'
import { routePhotos } from './photos'
function Gallery({ t }) {
  const photos = routePhotos(t)
  const [index, set] = useState(0),
    start = useRef(null)
  if (!photos.length) return <div dangerouslySetInnerHTML={{ __html: panorama(0, true) }} />
  const i = index % photos.length,
    src = photos[i],
    code = src.split('/').pop().split('.')[0],
    credit = credits[code]
  function turn(delta) {
    set((i + delta + photos.length) % photos.length)
  }
  return (
    <div
      className="gallery"
      tabIndex={0}
      aria-label="Фотографии маршрута"
      onKeyDown={(e) => {
        if (e.key === 'ArrowRight') turn(1)
        if (e.key === 'ArrowLeft') turn(-1)
      }}
    >
      <div
        className="frame"
        data-count={photos.length}
        onTouchStart={(e) => (start.current = e.touches[0])}
        onTouchEnd={(e) => {
          if (!start.current) return
          const d = e.changedTouches[0].clientX - start.current.clientX
          if (Math.abs(d) > 50 && Math.abs(d) > Math.abs(e.changedTouches[0].clientY - start.current.clientY))
            turn(Math.sign(-d))
          start.current = null
        }}
      >
        {src.startsWith('/api/v1/uploads/') ? (
          <PrivateImage key={src} path={src.slice(7)} className="tripPhoto" alt={t.route} />
        ) : (
          <img
            src={src}
            alt={captions[code] || t.route}
            onError={(e) => {
              if (e.currentTarget.getAttribute('src') !== '/photos/0-8.webp') {
                e.currentTarget.src = '/photos/0-8.webp'
              }
            }}
          />
        )}
        {photos.length > 1 && (
          <>
            <button aria-label="Предыдущая фотография" onClick={() => turn(-1)}>
              <Icon name="left" />
            </button>
            <button aria-label="Следующая фотография" onClick={() => turn(1)}>
              <Icon name="right" />
            </button>
            <span>
              {i + 1} / {photos.length}
            </span>
          </>
        )}
      </div>
      {credit && (
        <div className="caption" aria-live="polite">
          {captions[code]}
          <small>
            <a target="_blank" rel="noreferrer" href={credit[0]}>
              {credit[1]}
            </a>{' '}
            ·{' '}
            <a target="_blank" rel="noreferrer" href={credit[3] || credit[0]}>
              {credit[2]}
            </a>
          </small>
        </div>
      )}
    </div>
  )
}
function Team({ t, client }) {
  return (
    <section>
      <div className="tripFacts">
        <h3>{client ? 'Ваш гид' : t.status === 'Отменена' ? 'Назначения сняты' : 'Назначения'}</h3>
        {t.guide && (
          <div className="row">
            <span>Гид</span>
            <Person name={t.guide} />
          </div>
        )}
        {!client && (
          <>
            {t.driver && (
              <div className="row">
                <span>Водитель</span>
                <Person name={t.driver} />
              </div>
            )}
            {t.plate && (
              <div className="row">
                <span>Автобус</span>
                <span>{t.plate}</span>
              </div>
            )}
            {t.pickupAt && (
              <small>
                Подача автобуса в {time(t.pickupAt)} · {t.pickupPlace}
              </small>
            )}
            {t.status === 'Запланирована' && (
              <small>
                Гид · {approval(t.guideApproval)} {t.plate && ' / Водитель · ' + approval(t.driverApproval)}
              </small>
            )}
          </>
        )}
      </div>
    </section>
  )
}
export function Trip({ id }) {
  const { go, back, user, admin, page, setTitle } = useApp(),
    client = user.role === 'CLIENT',
    guide = user.role === 'GUIDE'
  const data = useTrips({ id }),
    t = data.lookup.get(id)
  const contracts = useList(client || admin ? '/contracts?tourId=' + id : null),
    group = useList(guide || admin ? '/tours/' + id + '/group' : null, 15000)
  const incidents = useList(admin || guide ? '/incidents?tourId=' + id : null, 15000)
  const [finish, show] = useState(false),
    [sent, notify] = useState(null)
  useLayoutEffect(() => {
    setTitle(t?.route || 'Экскурсия')
  }, [t?.route, setTitle])
  const label =
    history.state?.from === 'notes'
      ? 'К уведомлениям'
      : history.state?.from === 'personal' || history.state?.from === 'contracts'
        ? 'К договорам'
        : page === 'home'
          ? 'На главную'
          : {
              tours: 'К расписанию',
              catalog: 'В каталог',
              assignments: 'К моим экскурсиям',
              incidents: 'Происшествия',
              rides: 'Мои рейсы',
            }[page] || 'Назад'
  if (!t)
    return (
      <>
        <Back>{label}</Back>
        <State q={data.state} empty="Экскурсия недоступна" />
      </>
    )
  const planned = t.status === 'Запланирована',
    running = t.status === 'Проводится'
  const active = contracts.rows.filter((c) =>
    ['Оплачен', 'Зарезервирован', 'Ожидает оплаты'].includes(c.status),
  )
  const seats = t.freeSeats ?? (t.seatLimit != null ? t.seatLimit - active.length : null)
  const contractsByTicket = new Map(contracts.rows.map((c) => [c.ticket?.number, c.number]))
  const people = admin
    ? group.rows.map((p) => ({ ...p, contract: contractsByTicket.get(p.number) }))
    : group.rows
  const staff = <Team t={t} client={client} />
  return (
    <>
      <Back>{label}</Back>
      <Title
        action={
          !client && people.length > 0 ? (
            <button onClick={() => document.getElementById('roster')?.scrollIntoView()}>
              <Icon name="team" />
              Участники · {people.length}
            </button>
          ) : (
            <small>Экскурсия · {stamp(t.startsAt)}</small>
          )
        }
      >
        {t.route}
      </Title>
      <div className="tripLayout">
        <div>
          <section>
            <Gallery t={t} />
            <div className="tripFacts">
              {t.description && <p>{t.description}</p>}
              <h2>Программа</h2>
              <ol className="itinerary">
                {t.stops?.map((p, i) => (
                  <li key={i}>
                    <b>{p.name}</b>
                    <p>{p.description}</p>
                  </li>
                ))}
              </ol>
            </div>
          </section>
          {!client && staff}
        </div>
        <div>
          <section>
            <div className="tripFacts">
              <div className="row">
                <Format format={t.format} />
                <span>{minutesLabel(duration(t))}</span>
                <Badge>{t.status}</Badge>
              </div>
              <h2>
                {dayLabel(t.startsAt)} · {time(t.startsAt)} – {time(t.endsAt)}
              </h2>
              <p>Место сбора</p>
              <b>{t.meetingPoint}</b>
              {planned && Date.parse(t.startsAt) > Date.now() && (
                <a
                  className="calendarLink"
                  download="excursion.ics"
                  href={'data:text/calendar;charset=utf-8,' + encodeURIComponent(calendarEvent(t))}
                >
                  <Icon name="calendar" />
                  Добавить в календарь
                </a>
              )}
              {planned && seats != null && (
                <div className="row">
                  <span>Свободно мест</span>
                  <span>
                    {seats}
                    {t.seatLimit ? ' из ' + t.seatLimit : ''}
                  </span>
                </div>
              )}
              {t.price != null && (
                <div className="row">
                  <span>Цена за участника</span>
                  <b>{money(t.price)}</b>
                </div>
              )}
              {client ? (
                <>
                  <p>18+ · Полный возврат до начала экскурсии.</p>
                  <State q={contracts} />
                  {active.length ? (
                    <button className="primary" onClick={() => go('personal', { number: active[0].number })}>
                      Мой договор № {active[0].number}
                    </button>
                  ) : planned && seats > 0 && Date.parse(t.startsAt) > Date.now() ? (
                    <button
                      className="primary"
                      disabled={contracts.isLoading || !!contracts.error}
                      onClick={() => go('personal', { checkout: id })}
                    >
                      Оформить договор
                    </button>
                  ) : (
                    <Badge>Продажи закрыты</Badge>
                  )}
                </>
              ) : (
                <>
                  {t.reason && <p>{t.reason}</p>}
                  {incidents.rows.map((r) => (
                    <div key={r.id}>
                      <p>
                        Происшествие · {stamp(r.occurredAt)} · {r.description}
                      </p>
                      {r.decision ? (
                        <Badge>{r.decision}</Badge>
                      ) : admin ? (
                        <IncidentDecision id={r.id} />
                      ) : (
                        <p>Ожидается решение администратора</p>
                      )}
                    </div>
                  ))}
                  {admin ? (
                    <>
                      {planned && t.published && Date.parse(t.startsAt) > Date.now() && (
                        <>
                          <Action
                            path={'/tours/' + id + '/reminders'}
                            ask="Отправить напоминание сотрудникам и участникам с действующими билетами?"
                            done={(v) => notify(v.sent)}
                          >
                            Отправить напоминание
                          </Action>
                          {sent !== null && (
                            <p role="status">
                              {sent
                                ? 'Отправлено напоминаний — ' + sent
                                : 'Все получатели уже получили напоминание'}
                            </p>
                          )}
                        </>
                      )}
                      <AdminActions t={t} data={data} contracts={contracts.rows} />
                    </>
                  ) : (
                    <>
                      {planned && !t.published && (
                        <div className="decisionButtons" role="group" aria-label="Согласование назначения">
                          {[true, false].map((accept) => (
                            <Action
                              key={String(accept)}
                              className={accept ? 'positive' : 'danger'}
                              path={'/tours/' + id + '/approval'}
                              body={{ accept }}
                              ask={accept ? 'Принять назначение?' : 'Отклонить назначение?'}
                            >
                              {accept ? 'Принять' : 'Отклонить'}
                            </Action>
                          ))}
                        </div>
                      )}
                      {guide && (
                        <>
                          {planned && t.published && (
                            <Action
                              className="positive"
                              method="PATCH"
                              path={'/tours/' + id + '/status'}
                              body={{ status: 'Проводится' }}
                              ask="Закрыть регистрацию, отметить неявки и начать экскурсию?"
                            >
                              Закрыть регистрацию и начать
                            </Action>
                          )}
                          {running && (
                            <>
                              <button onClick={() => go('incidents', { tourId: id })}>
                                Сообщить о происшествии
                              </button>
                              <button className="primary" onClick={() => show(true)}>
                                Завершить и сдать отчёт
                              </button>
                              {finish && <Finish id={id} close={back} />}
                            </>
                          )}
                        </>
                      )}
                    </>
                  )}
                </>
              )}
            </div>
          </section>
          {client && staff}
        </div>
      </div>
      {client ? (
        <Reviews routeId={t.routeId} />
      ) : (
        <>
          {(guide || admin) && ['Проведена', 'Прервана'].includes(t.status) && <TourReport id={id} />}
          {(guide || admin) && t.status !== 'Отменена' && (
            <Group id={id} people={people} active={guide && planned && t.published} state={group} />
          )}
        </>
      )}
    </>
  )
}
