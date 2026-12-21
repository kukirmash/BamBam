import React, { useState } from 'react'
import { useList } from './api'
import { approval, fullName, money, stamp, State, useApp } from './ui'

const events = {
  tour: 'Экскурсия',
  assignment: 'Назначения',
  contract: 'Договор',
  ticket: 'Билет',
  payment: 'Оплата',
  refund: 'Возврат',
  staff: 'Сотрудник',
}
const actors = {
  system: 'Система',
  'system:expiry': 'Система · окончание резерва',
  'system:migration': 'Перенос данных',
  'mock-bank': 'Учебный банк',
  bank: 'Банк',
}
const labels = {
  status: 'Статус',
  published: 'Опубликовано',
  route_id: 'Маршрут',
  meeting_point_id: 'Место встречи',
  starts_at: 'Начало',
  ends_at: 'Окончание',
  price: 'Цена',
  seat_limit: 'Лимит мест',
  guide_id: 'Гид',
  guide_approval: 'Ответ гида',
  driver_id: 'Водитель',
  driver_approval: 'Ответ водителя',
  bus_id: 'Автобус',
  pickup_place: 'Место подачи',
  pickup_at: 'Время подачи',
  actual_start: 'Фактическое начало',
  actual_end: 'Фактическое окончание',
  registration_closed_at: 'Регистрация закрыта',
  deleted_at: 'В архиве с',
  reason: 'Причина',
  deviations: 'Отклонения',
  version: 'Версия',
  amount: 'Сумма',
  createdAt: 'Создан',
  expiresAt: 'Резерв до',
  signedAt: 'Подписан',
  cancellationReason: 'Причина отмены',
  terms: 'Условия',
  name: 'Участник',
  phone: 'Телефон',
  email: 'Почта',
  birthDate: 'Дата рождения',
  invoice: 'Счёт',
  issuedAt: 'Выдан',
  voidedAt: 'Аннулирован',
  requested_at: 'Запрос отправлен',
  confirmed_at: 'Подтверждено',
  bank_code: 'Код банка',
  original_code: 'Исходная операция',
  discrepancy: 'Расхождение',
}

function describe(state, names) {
  if (!state) return {}
  const fields = { ...state, ...state.passenger }
  const result = {}
  for (const key of Object.keys(labels)) {
    const value = fields[key]
    if (value === '' && key.endsWith('_approval') && state[key.replace('_approval', '_id')]) {
      result[key] = approval(value)
      continue
    }
    if (value == null || value === '') continue
    if (key === 'bank_code' && value.startsWith('demo-')) continue
    if (key.endsWith('_id')) result[key] = names.get(value) || 'Запись из архива'
    else if (key.endsWith('_approval')) result[key] = approval(value)
    else if (key === 'invoice') result[key] = value.number + ' · ' + money(value.amount)
    else if (key === 'amount' || key === 'price') result[key] = money(value)
    else if (key === 'birthDate') result[key] = value.split('-').reverse().join('.')
    else if (typeof value === 'boolean') result[key] = value ? 'Да' : 'Нет'
    else if (/^\d{4}-\d\d-\d\dT/.test(value)) result[key] = stamp(value)
    else result[key] = String(value)
  }
  return result
}

function Entry({ item, names, resource }) {
  const { previous, currentState, kind, actor, contractNumber } = item
  const before = describe(previous, names)
  const after = describe(currentState, names)
  const changes = Object.keys(labels).filter((key) => before[key] !== after[key])
  const author = actor.startsWith('seed:')
    ? 'Загрузка демоданных'
    : actors[actor] || names.get(actor) || 'Пользователь'
  const heading = [kind === 'contract' ? 'Договор № ' + contractNumber : events[kind] || 'Изменение']
  if (kind === 'ticket') heading.push(item.objectId)
  if (contractNumber && kind !== 'contract') heading.push('договор № ' + contractNumber)
  const outcome = changes.includes('status') ? after.status : changes.length === 1 ? labels[changes[0]] : ''
  if (outcome) heading.push(outcome)
  const title = heading.join(' · ')
  const context = resource ? [after.route_id, after.starts_at].filter(Boolean).join(' · ') : ''
  return (
    <details className="historyEntry">
      <summary>
        {title}
        <small>
          {stamp(item.occurredAt)} · {author}
        </small>
        {context && <small>{context}</small>}
      </summary>
      {changes.length ? (
        <dl>
          {changes.map((key) => (
            <div key={key}>
              <dt>{labels[key]}</dt>
              <dd>
                {before[key] && (
                  <>
                    <span>{before[key]}</span> →{' '}
                  </>
                )}
                <strong>{after[key] || 'Не указано'}</strong>
              </dd>
            </div>
          ))}
        </dl>
      ) : (
        <small>Обновлены служебные данные</small>
      )}
    </details>
  )
}

function Entries({ filter }) {
  const { user } = useApp()
  const q = useList('/history?' + new URLSearchParams(filter))
  const staff = useList('/staff')
  const routes = useList(filter.contractNumber ? null : '/routes')
  const points = useList(filter.contractNumber ? null : '/points')
  const buses = useList(filter.contractNumber ? null : '/buses')
  const [limit, setLimit] = useState(8)
  const names = new Map([[user.id, fullName(user)]])
  for (const person of staff.rows) names.set(person.id, fullName(person))
  for (const row of [...routes.rows, ...points.rows, ...buses.rows]) names.set(row.id, row.name || row.plate)
  for (const item of q.rows) {
    const client = item.currentState?.clientId
    if (client && !names.has(client)) names.set(client, item.currentState.passenger?.name)
  }
  return (
    <>
      <State q={q} empty={!q.rows.length && 'Нет изменений'} />
      {q.rows.slice(0, limit).map((item) => (
        <Entry key={item.id} item={item} names={names} resource={filter.resourceId} />
      ))}
      {q.rows.length > limit && (
        <button type="button" onClick={() => setLimit(limit + 8)}>
          Показать ещё
        </button>
      )}
    </>
  )
}

export function History({ filter }) {
  const [open, setOpen] = useState(false)
  return (
    <details className="changeHistory" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>История изменений</summary>
      {open && <Entries filter={filter} />}
    </details>
  )
}
