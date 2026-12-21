import React, { useState } from 'react'
import { api, cache, useList } from './api'
import {
  approval,
  stamp,
  Badge,
  Field,
  Form,
  Icon,
  Metrics,
  Modal,
  Person,
  State,
  Summary,
  Title,
  date,
  fullName,
  minutesLabel,
  money,
  roles,
  useApp,
} from './ui'
import { duration } from './filters'
export function EditProfile({ close }) {
  const { user } = useApp()
  return (
    <Modal title="Личные данные" close={close}>
      <Form
        label="Сохранить"
        save={(v) => {
          const data = { phone: v.phone, email: v.email }
          if (user.role === 'CLIENT') {
            const [lastName, firstName, ...middle] = v.name.trim().split(/\s+/)
            if (!firstName) throw Error('Укажите фамилию и имя.')
            Object.assign(data, { lastName, firstName, middleName: middle.join(' '), birthDate: v.birthDate })
          }
          if (v.passport) {
            const passport = v.passport.replace(/\s/g, '')
            data.passportSeries = passport.slice(0, 4)
            data.passportNumber = passport.slice(4)
          }
          return api('/auth/me', 'PATCH', data)
        }}
        done={(u) => {
          cache.setQueryData(['/auth/me', false], u)
          close()
        }}
      >
        {user.role === 'CLIENT' && (
          <>
            <p>Данные подставляются в новые договоры. Для замены паспорта введите серию и номер.</p>
            <Field label="Фамилия, имя и отчество (при наличии)" name="name" value={fullName(user)} />
            <Field label="Дата рождения" name="birthDate" type="date" value={user.birthDate.slice(0, 10)} />
          </>
        )}
        {user.role !== 'ADMIN' && (
          <>
            {user.role !== 'CLIENT' && (
              <p>Введите серию и номер паспорта. Оставьте поле пустым, чтобы сохранить прежние данные.</p>
            )}
            <Field label="Паспорт · серия и номер" name="passport" optional autoComplete="off" />
          </>
        )}
        <Field label="Телефон" name="phone" type="tel" value={user.phone} />
        <Field
          label="Электронная почта"
          name="email"
          type="email"
          optional
          value={user.email}
          placeholder="Необязательно"
        />
      </Form>
    </Modal>
  )
}
function ProfileCard() {
  const { user } = useApp()
  return (
    <section>
      <div className="row">
        <Person name={fullName(user)} />
        <Badge>{roles[user.role]}</Badge>
      </div>
      {Object.entries({
        'Дата рождения': user.birthDate.slice(0, 10).split('-').reverse().join('.'),
        Паспорт: user.role === 'CLIENT' || user.hasPassport ? '•••• ••••••' : 'Не указан',
        Телефон: user.phone,
        'Электронная почта': user.email || 'Не указана',
      }).map(([k, v]) => (
        <div className="row" key={k}>
          <span>{k}</span>
          <span>{v}</span>
        </div>
      ))}
    </section>
  )
}

export function Profile() {
  const { logout, go, user } = useApp(),
    [edit, set] = useState(false),
    client = user.role === 'CLIENT'
  const trips = useList(client ? '/departures' : null),
    contracts = useList(client ? '/contracts' : null),
    reviews = useList(client ? '/reviews?mine=true' : null),
    eligible = useList(client ? '/reviews/eligible' : null)
  if (!client) return <StaffAccount />
  const active = new Map(
    contracts.rows
      .filter((c) => ['Оплачен', 'Зарезервирован', 'Ожидает оплаты'].includes(c.status))
      .map((c) => [c.tourId, c]),
  )
  const next = trips.rows
    .filter((t) => active.has(t.id) && ['Запланирована', 'Проводится'].includes(t.status))
    .sort((a, b) => new Date(a.startsAt) - new Date(b.startsAt))
  const visited = new Set([...eligible.rows, ...reviews.rows.map((r) => r.tourId)])
  return (
    <>
      <Title
        action={
          <button className="secondary" onClick={() => set(true)}>
            Изменить данные
          </button>
        }
      >
        Личный кабинет
      </Title>
      <div className="account">
        <ProfileCard />
        <section>
          <div className="row">
            <h3>Мои экскурсии</h3>
            <button onClick={() => go('catalog')}>Каталог</button>
          </div>
          <div className="row">
            <span>Предстоящие</span>
            <span>{next.length}</span>
          </div>
          <div className="row">
            <span>Посещённые</span>
            <span>{visited.size}</span>
          </div>
          <div className="row">
            <span>Опубликовано отзывов</span>
            <span>{reviews.rows.length}</span>
          </div>
        </section>
      </div>
      <h2>Ближайшие экскурсии</h2>
      <section>
        <State
          q={[trips, contracts, reviews, eligible].find((q) => q.error || q.isLoading) || trips}
          empty={!next.length && 'Вы пока не выбрали экскурсию.'}
        />
        {next.map((t) => {
          const c = active.get(t.id)
          return (
            <div className="row" key={t.id}>
              <div className="grow">
                <Summary t={t} />
              </div>
              <Badge>{c.status}</Badge>
              <button onClick={() => go('personal', { number: c.number })}>
                {c.ticket ? 'Билет' : 'Договор'}
              </button>
            </div>
          )
        })}
      </section>
      <button className="bare" onClick={logout}>
        Выйти
      </button>
      {edit && <EditProfile close={() => set(false)} />}
    </>
  )
}
function StaffAccount() {
  const [editing, edit] = useState(false)
  const { user, logout, go } = useApp()
  const guide = user.role === 'GUIDE'
  const admin = user.role === 'ADMIN'
  const page = guide ? 'assignments' : 'rides'
  const q = useList(admin ? null : '/assignments')
  const upcoming = q.rows
    .filter((t) => t.status === 'Запланирована' && new Date(t.endsAt) > Date.now())
    .sort((a, b) => new Date(a.startsAt) - new Date(b.startsAt))
  const pending = upcoming.filter((t) => !(guide ? t.guideApproval : t.driverApproval))

  const defaults = { from: date(Date.now() - 30 * 86400000), to: date(Date.now()), route: '' }
  const [period, set] = useState(defaults)
  const rows = q.rows.filter((t) => {
    const d = date(t.actualStart || t.startsAt)
    return d >= period.from && d <= period.to && (!period.route || period.route === t.route)
  })
  const sum = (fn) => rows.reduce((s, t) => s + fn(t), 0),
    minutes = sum((t) => t.minutes),
    pay = sum((t) => Math.round(t.earnings * 100)) / 100
  return (
    <>
      {admin ? (
        <>
          <Title>Личный кабинет</Title>
          <section>
            <div className="row">
              <Person name={fullName(user)} />
              <span>{roles[user.role]}</span>
              <span>
                {user.phone} {user.email}
              </span>
              <button className="secondary" onClick={() => edit(true)}>
                Изменить контакты
              </button>
              {editing && <EditProfile close={() => edit(false)} />}
              <button onClick={logout}>Выйти</button>
            </div>
          </section>
        </>
      ) : (
        <>
          <Title
            action={
              <button className="secondary" onClick={() => edit(true)}>
                Изменить данные
              </button>
            }
          >
            Личный кабинет
          </Title>
          <div className="account">
            <ProfileCard />
            <section>
              <div className="row">
                <h3>{guide ? 'Мои экскурсии' : 'Мои рейсы'}</h3>
                <button onClick={() => go(page)}>Расписание</button>
              </div>
              <div className="row">
                <span>Предстоящие</span>
                <span>{upcoming.length}</span>
              </div>
              <div className="row">
                <span>Ждут ответа</span>
                <span>{pending.length}</span>
              </div>
              <div className="row">
                <span>В пути</span>
                <span>{q.rows.filter((t) => t.status === 'Проводится').length}</span>
              </div>
              <div className="row">
                <span>Завершено</span>
                <span>{q.rows.filter((t) => t.status === 'Проведена').length}</span>
              </div>
            </section>
          </div>
          {editing && <EditProfile close={() => edit(false)} />}
          <h2>{guide ? 'Ближайшие экскурсии' : 'Ближайшие рейсы'}</h2>
          <section>
            <State q={q} empty={!upcoming.length && 'Нет предстоящих экскурсий'} />
            {upcoming.slice(0, 3).map((t) => (
              <div key={t.tourId} className="row">
                <div className="grow">
                  <Summary t={t} />
                  {!guide && t.pickupAt && (
                    <small>
                      Подача · {stamp(t.pickupAt)} · {t.pickupPlace}
                    </small>
                  )}
                </div>
                <Badge>{approval(guide ? t.guideApproval : t.driverApproval)}</Badge>
                <button onClick={() => go(page, { trip: t.tourId })}>Открыть</button>
              </div>
            ))}
          </section>
          <h2>Начисления за период</h2>
          <form
            className="period"
            onReset={() => set(defaults)}
            onSubmit={(e) => {
              e.preventDefault()
              const v = Object.fromEntries(new FormData(e.target))
              set(v)
              q.refetch()
            }}
          >
            <Field label="Начало периода" type="date" name="from" value={defaults.from} />
            <Field label="Конец периода" type="date" name="to" value={defaults.to} />
            <Field label="Маршрут" name="route" optional>
              <option value="">Все маршруты</option>
              {[...new Set(q.rows.map((t) => t.route))].map((r) => (
                <option key={r}>{r}</option>
              ))}
            </Field>
            <button type="reset" aria-label="Сбросить период и маршрут">
              <Icon name="reset" />
            </button>
            <button className="primary">Рассчитать</button>
          </form>

          {period.from > period.to ? (
            <div className="error">Дата окончания должна быть не раньше даты начала.</div>
          ) : (
            <>
              <Metrics
                items={[
                  ['Ставка за час', q.rows.length ? money(q.rows[0].hourlyRate) : '—'],
                  ['Завершено', rows.filter((t) => t.status === 'Проведена').length],
                  ['Учтено времени', minutesLabel(minutes)],
                  ['Начислено', money(pay)],
                ]}
              />
              <p>
                За выполненную программу учитывается плановая длительность, за прерванную — минуты из отчёта
                гида. Начисление равно ставке за час × минуты / 60.
              </p>
              <Table
                name="Мои начисления"
                labels={['Дата', 'Маршрут', 'Статус', 'План, мин', 'Учтено, мин', 'Ставка, ₽/ч', 'Сумма, ₽']}
                rows={rows.map((t) => [
                  date(t.actualStart || t.startsAt),
                  t.route,
                  t.status,
                  duration(t),
                  t.minutes,
                  t.hourlyRate,
                  t.earnings,
                ])}
                totals={['Итого', '', '', sum(duration), minutes, '', pay]}
              />
            </>
          )}
          <button className="bare" onClick={logout}>
            Выйти
          </button>
        </>
      )}
    </>
  )
}
export function Table({ name, labels, rows = [], totals }) {
  function download() {
    const csv = [labels, ...rows, ...(totals ? [totals] : [])]
      .map((row) =>
        row
          .map(
            (v) =>
              '"' +
              String(v)
                .replace(/^[=+@-]/, "'$&")
                .replaceAll('"', '""') +
              '"',
          )
          .join(';'),
      )
      .join('\r\n')
    const a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob(['\ufeff', csv], { type: 'text/csv' }))
    a.download = name + '.csv'
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 30000)
  }
  return (
    <section className="pivot">
      <div className="spread">
        <h2>{name}</h2>
        <button className="bare" onClick={download}>
          CSV ↓
        </button>
      </div>
      <div className="tableWrap">
        <table>
          <thead>
            <tr>
              {labels.map((x) => (
                <th key={x}>{x}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={i}>
                {r.map((v, j) => (
                  <td key={j}>{v}</td>
                ))}
              </tr>
            ))}
          </tbody>
          {totals && (
            <tfoot>
              <tr>
                {totals.map((v, i) => (
                  <td key={i}>{v}</td>
                ))}
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      {!rows.length && <div className="empty">За выбранный период данных нет</div>}
    </section>
  )
}
