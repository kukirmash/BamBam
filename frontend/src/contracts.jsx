import { Cover, Format } from './catalog'
import { useTrips } from './trips'
import { EditProfile } from './account'
import { Filters, useFilters, dates, dayOrder, tripData, routeField } from './filters'
import { Back, Summary, date, dayLabel, fullName } from './ui'
import React, { useEffect, useState } from 'react'
import { api, useList, useData } from './api'
import { Action, Badge, Field, Form, PrivateImage, State, Title, clean, money, stamp, useApp } from './ui'
function Timer({ seconds, updated, refresh }) {
  const left = () => Math.max(0, seconds - Math.floor((Date.now() - updated) / 1000))
  const [n, set] = useState(left)
  useEffect(() => {
    set(left())
    const id = setInterval(() => {
      set(left())
      if (!left()) {
        clearInterval(id)
        refresh()
      }
    }, 1000)
    return () => clearInterval(id)
  }, [updated, seconds])
  return (
    <b>
      До начала оплаты · {Math.floor(n / 60)}:{String(n % 60).padStart(2, '0')}
    </b>
  )
}
export function Personal({ p }) {
  return (
    <>
      <div className="row">
        <Field name="lastName" label="Фамилия" value={p.lastName} />
        <Field name="firstName" label="Имя" value={p.firstName} />
      </div>
      <Field name="middleName" label="Отчество" optional value={p.middleName} />
      <Field name="birthDate" type="date" label="Дата рождения" value={p.birthDate?.slice(0, 10)} />
      <Field name="phone" label="Телефон" value={p.phone} pattern="[+]7[0-9]{10}" />
      <Field name="email" label="Электронная почта" type="email" optional value={p.email} />
    </>
  )
}
export function History({ filter }) {
  const [show, set] = useState(false),
    q = useList(show ? '/history?' + new URLSearchParams(filter) : null)
  return (
    <details onToggle={(e) => set(e.currentTarget.open)}>
      <summary>История изменений</summary>
      <State q={q} empty={!q.rows.length && 'Нет изменений'} />
      {q.rows.map((h) => (
        <details key={h.id}>
          <summary>
            {stamp(h.occurredAt)} · {h.kind}
          </summary>
          <small>Автор {h.actor}</small>
          <p>До изменения</p>
          <pre>{JSON.stringify(h.previous, null, 2)}</pre>
          <p>После изменения</p>
          <pre>{JSON.stringify(h.currentState, null, 2)}</pre>
        </details>
      ))}
    </details>
  )
}
function Operation({ op, refund }) {
  return (
    <div>
      <div className="row">
        <b>
          {refund ? 'Возврат' : 'Оплата'} · {money(op.amount)}
        </b>
        <Badge>{op.status}</Badge>
        {stamp(op.requestedAt)}
      </div>
      <small>Запрос {op.requestId}</small>
      {op.confirmedAt && (
        <p>
          Подтверждение {stamp(op.confirmedAt)} · {op.bankCode}
        </p>
      )}
      {op.reason && <p>{op.reason}</p>}
      {op.receipt && (
        <p>
          Квитанция № {op.receipt.number} · {stamp(op.receipt.issuedAt)} · {money(op.receipt.amount)}
        </p>
      )}
    </div>
  )
}
function Contract({ number, checkout, trips }) {
  const { admin, user, go } = useApp(),
    path = '/contracts/' + number
  const q = useData(number ? path : null, false, 5000),
    c = q.data,
    [mode, set] = useState('')
  const trip = trips.lookup.get(checkout || c?.tourId)
  if (number && !c) return <State q={q} />
  if (checkout && !trip)
    return (
      <>
        <Back>Назад</Back>
        <State q={trips.state} empty="Выезд недоступен" />
      </>
    )
  const p = c?.passenger || { ...user, name: fullName(user) }
  const pending = ['Ожидает подтверждения', 'На сверке'].includes(c?.payments?.at(-1)?.status)
  const editable = !admin && !c?.cancellationReason
  return (
    <>
      <Back>
        {{
          trip: 'К экскурсии',
          profile: 'В личный кабинет',
          payments: 'К платежам',
          home: 'На главную',
          reports: 'К отчётам',
          personal: 'К договорам',
          contracts: 'К договорам',
        }[history.state?.from] || (history.state?.inside ? 'Назад' : 'К договорам')}
      </Back>
      <Title action={c && <button onClick={() => window.print()}>Печать / PDF</button>}>
        {c
          ? (c.status === 'Зарезервирован' ? 'Проект договора' : 'Договор') + ' № ' + number
          : 'Оформление договора'}
      </Title>
      <div className="contractLayout">
        <div>
          <section>
            <div className="tripFacts">
              <h2>Экскурсия</h2>
              {trip ? (
                <>
                  <div className="contractTrip">
                    <Cover compact item={trip} />
                    <div>
                      <Summary t={trip} />
                    </div>
                  </div>
                  <div className="row">
                    <Format format={trip.format} />
                    <button
                      className="bare"
                      onClick={() => go(admin ? 'tours' : 'catalog', { trip: trip.id })}
                    >
                      К выезду
                    </button>
                  </div>
                </>
              ) : (
                <State q={trips.state} />
              )}
              <p>
                {c?.terms ||
                  'До начала программы можно отказаться с полным возвратом. После начала отмена недоступна.'}
              </p>
            </div>
          </section>
          <section>
            <div className="tripFacts">
              <h2>Участник</h2>
              {Object.entries({
                ФИО: p.name,
                Телефон: p.phone,
                'Дата рождения': p.birthDate.slice(0, 10).split('-').reverse().join('.'),
                'Электронная почта': p.email,
              }).map(
                ([label, v]) =>
                  v && (
                    <div className="row" key={label}>
                      <span>{label}</span>
                      <span>{v}</span>
                    </div>
                  ),
              )}
              {!c && <button onClick={() => set('profile')}>Изменить данные профиля</button>}
              {mode === 'profile' && <EditProfile close={() => set('')} />}
            </div>
          </section>
          {c && (
            <section>
              <div className="tripFacts">
                <h2>Документы</h2>
                <div className="row">
                  <span>Версия {c.version}</span>
                  <span>Создан {stamp(c.createdAt)}</span>
                </div>
                {c.signedAt && (
                  <div className="row">
                    <span>Подписана версия {c.version}</span>
                    <span>{stamp(c.signedAt)}</span>
                  </div>
                )}
                {c.invoice && (
                  <div className="row">
                    <span>
                      Счёт № {c.invoice.number} от {stamp(c.invoice.issuedAt)}
                    </span>
                    <b>{money(c.invoice.amount)}</b>
                  </div>
                )}
                {c.payments
                  ?.filter((o) => o.receipt)
                  .map((o) => (
                    <div key={o.requestId} className="row">
                      <span>Квитанция № {o.receipt.number}</span>
                      <span>{stamp(o.receipt.issuedAt)}</span>
                      <b>{money(o.amount)}</b>
                    </div>
                  ))}
              </div>
            </section>
          )}
        </div>
        <div>
          <section>
            <div className="tripFacts">
              {c ? <Badge>{c.status}</Badge> : <small>Один участник</small>}
              <h2>{money(c?.amount ?? trip.price)}</h2>
              {!c ? (
                <>
                  <p>
                    Место будет закреплено за вами на 15 минут. За это время проверьте договор, подпишите его
                    и начните оплату.
                  </p>
                  <Action
                    path="/contracts"
                    body={{ tourId: trip.id }}
                    className="primary"
                    done={(saved) => go('personal', { number: saved.number }, true)}
                  >
                    Зарезервировать место
                  </Action>
                </>
              ) : (
                <>
                  <State q={q} />
                  {c.secondsLeft > 0 && !pending && (
                    <div className="reserveClock">
                      <Timer seconds={c.secondsLeft} updated={q.dataUpdatedAt} refresh={q.refetch} />
                      <small>Начните оплату до {stamp(c.expiresAt)}</small>
                    </div>
                  )}
                  {editable && c.status === 'Зарезервирован' && (
                    <div className="row">
                      <button className="secondary" onClick={() => set(mode === 'edit' ? '' : 'edit')}>
                        Исправить данные
                      </button>
                      {!mode && (
                        <Action
                          className="primary positive"
                          path={path + '/sign'}
                          body={{ version: c.version }}
                          ask={'Подписать версию ' + c.version + ' договора на ' + money(c.amount) + '?'}
                        >
                          Подписать договор
                        </Action>
                      )}
                    </div>
                  )}
                  {mode === 'edit' && c.status === 'Зарезервирован' && (
                    <Form
                      label="Обновить проект"
                      save={(v) => api(path, 'PATCH', { ...clean(v), version: c.version })}
                      done={() => set('')}
                    >
                      <Personal p={{ ...user, ...p }} />
                      <small>Если паспорт изменился, заполните оба поля. Срок резерва не изменится.</small>
                      <div className="row">
                        <Field name="passportSeries" optional label="Серия" pattern="[0-9]{4}" />
                        <Field name="passportNumber" optional label="Номер" pattern="[0-9]{6}" />
                      </div>
                    </Form>
                  )}
                  {editable && c.status === 'Ожидает оплаты' && !pending && (
                    <>
                      <small>Учебная оплата. Реальные списания не выполняются.</small>
                      <div className="row">
                        <Action
                          className="primary"
                          path={path + '/payments'}
                          body={{ amount: c.amount }}
                          ask={'Отправить в банк запрос на ' + money(c.amount) + '?'}
                        >
                          Оплатить {money(c.amount)}
                        </Action>
                        {import.meta.env.VITE_BANK_MODE === 'mock' && (
                          <Action
                            path={path + '/payments'}
                            body={{ amount: c.amount, mockResult: 'declined' }}
                          >
                            Проверить отказ банка
                          </Action>
                        )}
                      </div>
                    </>
                  )}
                  {pending && (
                    <p role="status">
                      Запрос передан в очередь банка. Статус обновится после ответа адаптера.
                    </p>
                  )}
                  {c.ticket && (
                    <div className="ticket">
                      <h3>Билет № {c.ticket.number}</h3>
                      <Badge>{c.ticket.status}</Badge>
                      {c.ticket.name}
                      <small>Выдан {stamp(c.ticket.issuedAt)} МСК</small>
                      {c.ticket.status === 'Действует' && (
                        <>
                          <PrivateImage
                            path={path + '/ticket/qr'}
                            alt={'Билет-' + c.ticket.number + '.png'}
                          />
                          <small>Нажмите на QR-код для сохранения</small>
                        </>
                      )}
                    </div>
                  )}
                  {c.cancellationReason && <p>Причина отмены · {c.cancellationReason}</p>}
                  {editable && ['Зарезервирован', 'Ожидает оплаты', 'Оплачен'].includes(c.status) && (
                    <details>
                      <summary className="danger">
                        {c.status === 'Зарезервирован' ? 'Отказаться от подписания' : 'Отказаться от участия'}
                      </summary>
                      <Form
                        submitClass="destructive"
                        label="Подтвердить отказ"
                        save={(v) => api(path + '/cancel', 'POST', v)}
                      >
                        <Field label="Причина" name="reason" />
                      </Form>
                    </details>
                  )}
                  {admin && <History filter={{ contractNumber: number }} />}
                  <div className="row">
                    <button onClick={() => q.refetch()}>Обновить</button>
                  </div>
                </>
              )}
            </div>
          </section>
        </div>
        {c && !!c.payments?.length && (
          <div className="contractHistory">
            <h2>История операций</h2>{' '}
            {c.payments?.map((o) => (
              <section className="panel" key={o.requestId}>
                <Operation op={o} />
                {o.refunds?.map((r) => (
                  <React.Fragment key={r.requestId}>
                    <Operation op={r} refund />
                    {admin && r.absenceChecked && r.status === 'Отклонена' && o.refunds.length === 1 && (
                      <Action
                        path={path + '/refunds/retry'}
                        body={{ refundId: r.requestId }}
                        ask="Повторить возврат после сверки?"
                      >
                        Повторить возврат
                      </Action>
                    )}
                  </React.Fragment>
                ))}
              </section>
            ))}
          </div>
        )}
      </div>
    </>
  )
}
function operation(c) {
  const last = c.payments?.at(-1),
    refund = last?.refunds?.at(-1),
    op = refund || last
  return {
    time: op?.confirmedAt || op?.requestedAt || c.createdAt,
    payment:
      { 'На сверке': 'Сверка', Отклонена: 'Отказ банка', 'Ожидает подтверждения': 'В обработке' }[
        op?.status
      ] || (refund ? 'Возвращено' : 'Оплачен'),
  }
}
export function Contracts({ payments, number, checkout }) {
  const { admin, go, page } = useApp(),
    trips = useTrips({ catalog: !!checkout })
  const q = useList('/contracts', 30000),
    issues = useList(payments ? '/bank/issues' : null)
  const fields = {
    ...(payments
      ? { payment: ['Операция', ['Оплачен', 'В обработке', 'Сверка', 'Возвращено', 'Отказ банка']] }
      : { status: ['Статус', ['Зарезервирован', 'Ожидает оплаты', 'Оплачен', 'Отменён', 'Срок истёк']] }),
    route: routeField(trips.rows),
    ...dates,
    sort: dayOrder,
  }
  const list = useFilters(
    page,
    q.rows.filter((c) => !payments || c.payments?.length),
    (c) => {
      const t = trips.lookup.get(c.tourId),
        op = operation(c)
      return {
        ...tripData(t || {}),
        status: c.status,
        search: [
          c.number,
          c.passenger.name,
          c.passenger.phone,
          t?.route,
          ...(c.payments || []).map((o) => o.bankCode),
        ].join(' '),
        payment: op.payment,
        ...(payments ? { date: date(op.time), start: op.time } : {}),
      }
    },
  )
  const open = (number) => go(page, { number })
  if (number || checkout) return <Contract number={number} checkout={checkout} trips={trips} />
  return (
    <>
      <Title>{payments ? 'Платежи' : admin ? 'Договоры' : 'Мои договоры'}</Title>
      {payments && (
        <>
          <h2>Расхождения и отказы банка</h2>
          <State q={issues} empty={!issues.rows.length && 'Нет расхождений'} />
          {issues.rows.map((o) => (
            <div className="row" key={o.requestId}>
              <button onClick={() => open(o.contractNumber)}>№ {o.contractNumber}</button>
              {o.kind} · {money(o.amount)} · {o.status} {o.discrepancy}
            </div>
          ))}
        </>
      )}
      <Filters list={list} fields={fields} placeholder="Номер договора, ФИО или маршрут" />
      <State q={trips.state} />
      <State q={q} empty={list.error || (!list.rows.length && 'Договоров пока нет')} />
      <section>
        {list.rows.map((c) => {
          const t = trips.lookup.get(c.tourId)
          return (
            <div className="row" key={c.number}>
              <div className="grow">
                <b>
                  № {c.number} · {c.passenger.name}
                </b>
                {t && (
                  <p>
                    {t.route} · {dayLabel(t.startsAt)}
                  </p>
                )}
                {payments && (
                  <p>
                    {money(c.amount)} · {stamp(operation(c).time)}
                  </p>
                )}
              </div>
              <Badge>{payments ? operation(c).payment : c.status}</Badge>
              <button onClick={() => open(c.number)}>Открыть</button>
            </div>
          )
        })}
      </section>
    </>
  )
}
