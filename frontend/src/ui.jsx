import React, { useEffect, useRef, useState, createContext, useContext } from 'react'
import { paths } from './art'
import { api, useData, useSave } from './api'
export const AppContext = createContext()
export const useApp = () => useContext(AppContext)
export const money = (v) =>
  Number(v).toLocaleString('ru-RU', { style: 'currency', currency: 'RUB', minimumFractionDigits: 0 })
export const local = (v) => (v ? new Date(+new Date(v) + 10800000).toISOString().slice(0, 16) : '')
export const date = (v) => local(v).slice(0, 10)
export const time = (v) => local(v).slice(11)
export const stamp = (v) => (v ? date(v).split('-').reverse().join('.') + ' · ' + time(v) : '—')
export const iso = (v) => v + ':00+03:00'
export const fullName = (u) => [u.lastName, u.firstName, u.middleName].filter(Boolean).join(' ')
export const roles = { ADMIN: 'Администратор', CLIENT: 'Клиент', DRIVER: 'Водитель', GUIDE: 'Гид' }
export const approval = (s) => ({ accepted: 'Подтверждено', declined: 'Отклонено' })[s] || 'Ожидает решения'
export function Icon({ name }) {
  return (
    <svg
      className="icon"
      aria-hidden="true"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[name]} />
    </svg>
  )
}
export function Title({ children, action }) {
  return (
    <div className="spread heading">
      <h1>{children}</h1>
      {action}
    </div>
  )
}
export function Badge({ children }) {
  return (
    <span
      className={
        'badge ' +
        ([
          'Проведена',
          'Оплачен',
          'Подтверждена',
          'Действует',
          'Опубликована',
          'Продолжить',
          'Присутствовал',
        ].includes(children)
          ? 'green'
          : [
                'Отменена',
                'Прервана',
                'Отменён',
                'Срок истёк',
                'Отклонена',
                'Прекратить',
                'Не явился',
              ].includes(children)
            ? 'red'
            : '')
      }
    >
      {children}
    </span>
  )
}
export function State({ q, empty }) {
  if (q.error)
    return (
      <div role="alert" className="error">
        {q.error.message}{' '}
        <button type="button" onClick={() => q.refetch()}>
          Повторить
        </button>
      </div>
    )
  if (q.isPaused && !q.data)
    return (
      <div role="status" className="empty">
        Нет сети. Загрузка продолжится при подключении.
      </div>
    )
  if (q.isLoading)
    return (
      <div className="empty" role="status">
        Загрузка…
      </div>
    )
  return empty && <div className="empty">{empty}</div>
}
export function Modal({ title, close, children, wide = false }) {
  const ref = useRef()
  useEffect(() => {
    const d = ref.current
    d.showModal()
    return () => d.close()
  }, [])
  return (
    <dialog ref={ref} aria-label={title} className={wide ? 'wide' : ''} onCancel={close}>
      <div className="spread">
        <h2>{title}</h2>
        <button className="bare" aria-label="Закрыть" onClick={close}>
          <Icon name="close" />
        </button>
      </div>
      {children}
    </dialog>
  )
}
export function Field({ label, name, type = 'text', value, optional, children, ...rest }) {
  const props = { name, required: !optional, defaultValue: value ?? '', ...rest }
  return (
    <label>
      {label}
      {children ? (
        <select {...props}>{children}</select>
      ) : type === 'textarea' ? (
        <textarea {...props} />
      ) : (
        <input type={type} {...props} />
      )}
    </label>
  )
}
export function Form({ save, done, label = 'Сохранить', submitClass = 'primary', children, onChange }) {
  const m = useSave(save, done)
  return (
    <form
      onChange={onChange}
      onSubmit={(e) => {
        e.preventDefault()
        if (m.isPending) return
        const data = Object.fromEntries(new FormData(e.currentTarget))
        if (data.phone) data.phone = normalizePhone(data.phone)
        m.mutate(data)
      }}
    >
      {children}
      <div className="error" role="alert">
        {m.error?.message}
      </div>
      <button disabled={m.isPending} className={submitClass}>
        {m.isPending ? 'Подождите…' : label}
      </button>
    </form>
  )
}
export function Action({ path, body, method = 'POST', ask, done, children, ...props }) {
  const m = useSave(() => api(path, method, body), done)
  return (
    <>
      <button
        type="button"
        className={method === 'DELETE' ? 'danger' : undefined}
        {...props}
        disabled={props.disabled || m.isPending}
        onClick={() => {
          if (!ask || confirm(ask)) m.mutate()
        }}
      >
        {children}
      </button>
      {m.error && (
        <span role="alert" className="error">
          {m.error.message}
        </span>
      )}
    </>
  )
}
export function PrivateImage({ path, alt, className, preview = false }) {
  const [zoom, show] = useState(false)
  const q = useData(path),
    [src, set] = useState()
  useEffect(() => {
    if (!q.data) return
    const url = URL.createObjectURL(q.data)
    set(url)
    return () => URL.revokeObjectURL(url)
  }, [q.data])
  if (className && q.error && !src) return <img className={className} alt={alt} src="/photos/0-8.webp" />
  if (className && src) return <img src={src} className={className} alt={alt} />
  if (preview && src)
    return (
      <>
        <button
          className="thumbnail"
          type="button"
          aria-label={'Увеличить · ' + alt}
          onClick={() => show(true)}
        >
          <img src={src} alt={alt} />
        </button>
        {zoom && (
          <Modal title={alt} close={() => show(false)}>
            <img className="fullPhoto" src={src} alt={alt} />
            <a className="calendarLink" download={alt} href={src}>
              Скачать фотографию
            </a>
          </Modal>
        )}
      </>
    )
  return src ? (
    <a href={src} download={alt}>
      <img className="private" src={src} alt={alt} />
    </a>
  ) : (
    <State q={q} />
  )
}
export function Search({ value, set }) {
  return (
    <input
      type="search"
      placeholder="Поиск"
      aria-label="Поиск"
      value={value}
      onChange={(e) => set(e.target.value)}
    />
  )
}
export const matches = (query, ...values) =>
  values.join(' ').toLowerCase().includes(query.trim().toLowerCase())
export function AccountFields({ staff = false }) {
  return (
    <>
      <div className="row">
        <Field name="lastName" label="Фамилия" />
        <Field name="firstName" label="Имя" />
      </div>
      <Field name="middleName" label="Отчество" optional />
      <div className="row">
        <Field label="Дата рождения" name="birthDate" type="date" />
        <Field label="Электронная почта" type="email" name="email" optional />
      </div>
      {staff ? (
        <>
          <div className="row">
            <Field label="Должность" name="role">
              <option value="GUIDE">Гид</option>
              <option value="DRIVER">Водитель</option>
            </Field>
            <Field label="Ставка, ₽/ч" name="hourlyRate" type="number" step=".01" min="0" />
          </div>
          <label>
            <input type="checkbox" name="available" defaultChecked />
            Доступен
          </label>
        </>
      ) : (
        <div className="row">
          <Field
            name="passportSeries"
            label="Серия паспорта"
            inputMode="numeric"
            pattern="[0-9]{4}"
            placeholder="0000"
          />
          <Field
            label="Номер паспорта"
            name="passportNumber"
            inputMode="numeric"
            pattern="[0-9]{6}"
            placeholder="000000"
          />
        </div>
      )}
    </>
  )
}
function normalizePhone(value) {
  const digits = value.replace(/[\s()–-]/g, '')
  if (/^\d{10}$/.test(digits)) return '+7' + digits
  return digits.replace(/^[78](?=\d{10}$)/, '+7')
}
export function Credentials({ create }) {
  const [visible, show] = useState(false)
  return (
    <>
      <Field
        label="Телефон"
        name="phone"
        type="tel"
        autoComplete="username"
        placeholder="+79001234567"
        onInput={(e) => {
          const field = e.currentTarget
          field.setCustomValidity(
            /^[+]7[0-9]{10}$/.test(normalizePhone(field.value))
              ? ''
              : 'Введите 10 цифр номера с кодом +7 или 8.',
          )
        }}
      />
      <div className="passwordField">
        <Field
          label="Пароль"
          type={visible ? 'text' : 'password'}
          name="password"
          minLength={8}
          autoComplete={create ? 'new-password' : 'current-password'}
        />
        <button type="button" className="bare" aria-pressed={visible} onClick={() => show(!visible)}>
          {visible ? 'Скрыть' : 'Показать'}
        </button>
      </div>
    </>
  )
}
export const clean = (v) => Object.fromEntries(Object.entries(v).filter(([, x]) => x !== ''))

export function photoError(file) {
  if (!file) return ''
  if (file.size > 12 * 1024 * 1024) return 'Размер фото не должен превышать 12 МБ.'
  if (file.type && !['image/jpeg', 'image/webp', 'image/png'].includes(file.type))
    return 'Выберите фото в формате JPEG, PNG или WebP.'
  return ''
}
export function Upload({ purpose, onUploaded }) {
  const [busy, wait] = useState(false),
    [error, fail] = useState('')
  async function upload(e) {
    const input = e.currentTarget
    const files = Array.from(input.files)
    input.value = ''
    const message = files.map(photoError).find(Boolean)
    if (message) return fail(message)
    wait(true)
    fail('')
    input.setCustomValidity('Дождитесь загрузки фотографий')
    try {
      for (const file of files) {
        const body = new FormData()
        body.append('photo', file)
        body.append('purpose', purpose)
        const { url } = await api('/uploads', 'POST', body)
        onUploaded(url)
      }
    } catch (err) {
      fail(err.message)
    } finally {
      input.setCustomValidity('')
      wait(false)
    }
  }
  return (
    <>
      <label>
        {busy ? 'Загрузка…' : 'Добавить фотографии с устройства'}
        <input
          type="file"
          multiple
          accept="image/jpeg,image/png,image/webp"
          onChange={upload}
          onClick={(e) => {
            if (busy) e.preventDefault()
          }}
        />
      </label>
      {error && (
        <span role="alert" className="error">
          {error}
        </span>
      )}
    </>
  )
}

export function Program({ trip }) {
  return (
    <>
      <p>{trip.description}</p>
      <p>Место встречи · {trip.meetingPoint}</p>
      <ol className="itinerary">
        {trip.stops?.map((s) => (
          <li key={s.position}>
            {s.name} {s.description && <small>{s.description}</small>}
          </li>
        ))}
      </ol>
    </>
  )
}
export const dayLabel = (v) =>
  v ? new Date(v).toLocaleDateString('ru', { day: 'numeric', month: 'long', timeZone: 'Europe/Moscow' }) : ''
export function minutesLabel(n) {
  return (
    [n >= 60 && Math.floor(n / 60) + ' ч', n % 60 && (n % 60) + ' мин'].filter(Boolean).join(' ') || '0 мин'
  )
}
export function Person({ name }) {
  return (
    <span className="person">
      <i className="avatar a1">
        {name
          .split(' ')
          .map((x) => x[0])
          .slice(0, 2)
          .join('')}
      </i>
      {name}
    </span>
  )
}
export function Summary({ t }) {
  return (
    <>
      <h3>{t.route}</h3>
      <p>
        {dayLabel(t.startsAt)} · {time(t.startsAt)} – {time(t.endsAt)}{' '}
        {t.meetingPoint && ' · ' + t.meetingPoint}
      </p>
    </>
  )
}
export function Back({ children }) {
  const { back } = useApp()
  return (
    <button className="backLink bare" onClick={back}>
      <Icon name="left" />
      {children}
    </button>
  )
}
export function Metrics({ items }) {
  return (
    <div className="metrics">
      {items.map(([label, value]) => (
        <section key={label}>
          <small>{label}</small>
          <strong>{value}</strong>
        </section>
      ))}
    </div>
  )
}
