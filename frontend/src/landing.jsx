import { Cover } from './catalog'
import React from 'react'
import { useList } from './api'
import { useTrips } from './trips'
import { Badge, Metrics, State, Summary, Title, date, useApp } from './ui'
export function Dashboard() {
  const { admin, go, user } = useApp(),
    guide = user.role === 'GUIDE',
    trips = useTrips(),
    incidents = useList(admin ? '/incidents' : null)
  const current = trips.rows.filter((t) => t.status === 'Проводится'),
    future = trips.rows.filter((t) => t.status === 'Запланирована' && date(t.startsAt) >= date(Date.now()))
  const items = [...current, ...future].slice(0, 6),
    link = admin ? 'tours' : guide ? 'assignments' : 'rides'
  return (
    <>
      <Title
        action={
          <button className="primary" onClick={() => go(link)}>
            {admin ? 'Экскурсии' : guide ? 'Мои экскурсии' : 'Мои рейсы'}
          </button>
        }
      >
        Главная
      </Title>
      <Metrics
        items={[
          [
            'Сегодня',
            trips.rows.filter((t) => date(t.startsAt) === date(Date.now()) && t.status !== 'Отменена').length,
          ],
          ['В пути', current.length],
          ['Запланировано', future.length],
          ['Завершено', trips.rows.filter((t) => t.status === 'Проведена').length],
        ]}
      />
      <button onClick={() => go(admin || guide ? 'incidents' : 'profile')}>
        {admin
          ? 'Происшествия без решения · ' + incidents.rows.filter((i) => !i.decision).length
          : guide
            ? 'Управление экскурсиями'
            : 'Мои начисления'}
      </button>
      <h2>Текущие и ближайшие экскурсии</h2>
      <section>
        <State q={trips.state} empty={!items.length && 'Нет ближайших экскурсий'} />
        {items.map((t) => (
          <div className="row" key={t.id}>
            {!admin && (t.cover || t.photos?.length > 0) && <Cover compact item={t} />}
            <div className="grow">
              <Summary t={t} />
            </div>
            <Badge>{t.status}</Badge>
            <button onClick={() => go('home', { trip: t.id })}>
              {!admin && !t.published && t.status === 'Запланирована' ? 'Согласование' : 'Открыть'}
            </button>
          </div>
        ))}
      </section>
    </>
  )
}
