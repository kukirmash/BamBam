import { Profile } from './account'
import { Trip } from './trip'
import React, { useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import { api, cache, session, signedIn, useData, useList } from './api'
import {
  Action,
  AppContext,
  AccountFields,
  Credentials,
  Form,
  Icon,
  Modal,
  State,
  clean,
  roles,
  stamp,
  useApp,
} from './ui'
import { panorama, captions } from './art'
import credits from './credits.json'
import { Catalog, Reviews } from './catalog'
import { Contracts } from './contracts'
import { Directory, Schedule, Dashboard, Reports } from './admin'
import { Assignments, Incidents } from './work'
import './style.css'
import './web.css'
const pages = {
  home: ['home', 'Главная'],
  catalog: ['route', 'Каталог'],
  personal: ['doc', 'Мои договоры'],
  feedback: ['star', 'Мои отзывы'],
  profile: ['team', 'Личный кабинет'],
  tours: ['calendar', 'Экскурсии'],
  incidents: ['bell', 'Происшествия'],
  points: ['pin', 'Точки маршрутов'],
  routes: ['route', 'Маршруты'],
  staff: ['team', 'Сотрудники'],
  buses: ['bus', 'Автопарк'],
  contracts: ['doc', 'Договоры'],
  payments: ['money', 'Платежи'],
  reviews: ['star', 'Отзывы'],
  reports: ['chart', 'Отчёты'],
  assignments: ['calendar', 'Мои экскурсии'],
  rides: ['bus', 'Мои рейсы'],
}
const menus = {
  ADMIN: [
    'home',
    'tours',
    'incidents',
    'points',
    'routes',
    'staff',
    'buses',
    'contracts',
    'payments',
    'reviews',
    'reports',
  ],
  CLIENT: ['home', 'catalog', 'profile'],
  GUIDE: ['home', 'assignments', 'incidents', 'profile'],
  DRIVER: ['home', 'rides', 'profile'],
}
const accountPages = ['profile', 'personal', 'feedback']

function AccountMenu() {
  const { page, go } = useApp()
  return (
    <div className="accountMenu" role="navigation" aria-label="Разделы личного кабинета">
      {accountPages.map((key) => (
        <button
          key={key}
          className="bare"
          aria-current={page === key ? 'page' : undefined}
          onClick={() => go(key)}
        >
          <Icon name={pages[key][0]} />
          {key === 'profile' ? 'Профиль' : pages[key][1]}
        </button>
      ))}
    </div>
  )
}
function Brand({ go }) {
  return (
    <button className="brand bare" onClick={() => go('home')}>
      <svg viewBox="0 0 40 44" width="38">
        <path fill="#3165ed" d="M20 43S2 27 2 19a18 18 0 1 1 36 0q0 10-18 24" />
        <path fill="white" d="M9 29 16 15 31 8l-7 15z" />
        <circle cx="20" cy="19" r="3" fill="#3165ed" />
      </svg>
      <div>
        БамБам<small>Экскурсионное бюро</small>
      </div>
    </button>
  )
}
function Auth({ login }) {
  const [create, set] = useState(false)
  return (
    <div className="entry">
      <section>
        <Brand go={() => set(false)} />
        <h1>{create ? 'Регистрация клиента' : 'Вход в кабинет'}</h1>
        <Form
          key={create}
          label={create ? 'Зарегистрироваться' : 'Войти'}
          save={async (v) => {
            if (create) {
              await api('/auth/register', 'POST', clean(v))
            }
            return api('/auth/login', 'POST', { phone: v.phone, password: v.password })
          }}
          done={login}
        >
          {create && (
            <>
              <small>Для участия вам должно исполниться 18 лет.</small>
              <AccountFields />
            </>
          )}
          <Credentials create={create} />
        </Form>
        <button className="bare" onClick={() => set(!create)}>
          {create ? 'Уже есть аккаунт? Войти' : 'Зарегистрироваться'}
        </button>
      </section>
      <div className="intro">
        <span className="city">
          <Icon name="pin" /> Санкт-Петербург и Петергоф
        </span>
        <h1>
          Петербург
          <br />
          <i>в деталях</i>
        </h1>
        <img className="cover" src="/photos/0-8.webp" alt="Набережная Мойки" />
        <small>
          Фото · <Credit code="0-8" />
        </small>
      </div>
    </div>
  )
}
function Credit({ code }) {
  const [url, author, license, link] = credits[code]
  return (
    <>
      <a href={url} target="_blank" rel="noreferrer">
        {author}
      </a>{' '}
      ·{' '}
      {link ? (
        <a href={link} target="_blank" rel="noreferrer">
          {license}
        </a>
      ) : (
        license
      )}
    </>
  )
}
function Content({ page, params }) {
  const { user } = useApp()
  if (params.get('trip') && /^[a-f0-9-]{36}$/i.test(params.get('trip')))
    return <Trip id={params.get('trip')} />
  switch (page) {
    case 'home':
      return user.role === 'CLIENT' ? <Catalog home /> : <Dashboard />
    case 'profile':
      return <Profile />
    case 'catalog':
      return <Catalog initial={params} />
    case 'feedback':
    case 'reviews':
      return <Reviews />
    case 'personal':
    case 'contracts':
    case 'payments':
      return (
        <Contracts
          checkout={params.get('checkout')}
          payments={page === 'payments'}
          number={/^\d+$/.test(params.get('number')) ? params.get('number') : null}
        />
      )
    case 'incidents':
      return <Incidents initial={params.get('tourId')} />
    case 'assignments':
    case 'rides':
      return <Assignments />
    case 'tours':
      return <Schedule />
    case 'reports':
      return <Reports />
    default:
      return (
        <React.Suspense fallback={<div className="empty">Загрузка…</div>}>
          <Directory kind={page} title={pages[page][1]} />
        </React.Suspense>
      )
  }
}
function Inbox() {
  const { go, user } = useApp()
  const notes = useList('/notifications', 30000)
  const [onlyUnread, filter] = useState(false)
  const unread = notes.rows.filter((n) => !n.readAt)
  const rows = onlyUnread ? unread : notes.rows
  const destination = { ADMIN: 'tours', CLIENT: 'personal', GUIDE: 'assignments', DRIVER: 'rides' }[user.role]
  return (
    <>
      <div className="inboxTools">
        <label className="unreadToggle">
          <input type="checkbox" checked={onlyUnread} onChange={(e) => filter(e.target.checked)} />
          Только непрочитанные · {unread.length}
        </label>
        {unread.length > 0 && (
          <Action path="/notifications/read-all" method="PATCH">
            Прочитать все
          </Action>
        )}
      </div>
      <State
        q={notes}
        empty={!rows.length && (onlyUnread ? 'Все уведомления прочитаны' : 'Нет уведомлений')}
      />
      {rows.map((n) => {
        return (
          <article className="notice" key={n.eventKey}>
            <small>
              {!n.readAt && <b>Новое</b>}
              {stamp(n.availableAt)}
            </small>
            <p>{n.message}</p>
            <div className="spread">
              {n.tourId && (
                <button className="textLink bare" onClick={() => go(destination, { trip: n.tourId })}>
                  {n.route} · {stamp(n.startsAt)}
                </button>
              )}
              {!n.readAt && n.eventKey && (
                <Action path={'/notifications/' + encodeURIComponent(n.eventKey) + '/read'} method="PATCH">
                  Прочитано
                </Action>
              )}
            </div>
          </article>
        )
      })}
    </>
  )
}
function ProfileMenu() {
  const { user, go, logout } = useApp()
  const [open, toggle] = useState(false)
  const root = useRef(null),
    trigger = useRef(null)
  useEffect(() => {
    if (!open) return
    const outside = (e) => {
      if (!root.current?.contains(e.target)) toggle(false)
    }
    const escape = (e) => {
      if (e.key === 'Escape') {
        toggle(false)
        trigger.current?.focus()
      }
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('focusin', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('focusin', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])
  return (
    <div className="profileMenu" ref={root}>
      <button
        className="profile bare"
        ref={trigger}
        aria-expanded={open}
        aria-controls={open ? 'profileLinks' : undefined}
        onClick={() => toggle(!open)}
      >
        <span className="person">
          <i className="avatar a1">
            {user.firstName[0]}
            {user.lastName[0]}
          </i>
          {user.firstName} {user.lastName}
        </span>
        <small>{roles[user.role]}</small>
        <Icon name="down" />
      </button>
      {open && (
        <div id="profileLinks">
          <button
            className="bare"
            onClick={() => {
              toggle(false)
              go('profile')
            }}
          >
            <Icon name="team" />
            Личный кабинет
          </button>
          <button
            className="bare"
            onClick={() => {
              toggle(false)
              logout()
            }}
          >
            <Icon name="logout" />
            Выйти
          </button>
        </div>
      )}
    </div>
  )
}
function Workspace({ user, logout }) {
  const [route, setRoute] = useState(location.hash),
    [modal, set] = useState(''),
    [menu, toggle] = useState(false)
  const client = user.role === 'CLIENT',
    admin = user.role === 'ADMIN',
    nav = menus[user.role]
  const notes = useData('/notifications?summary=true&limit=1', false, 30000)
  const [path, search] = route.slice(1).split('?'),
    inAccount = client && accountPages.includes(path),
    page = nav.includes(path) || path === 'profile' || inAccount ? path : 'home'
  const [preferences] = useState(() => ({})),
    [title, setTitle] = useState('')
  const params = new URLSearchParams(search),
    detail = params.has('trip') || params.has('checkout') || params.has('number')
  const parent =
    page === 'home' && detail
      ? client
        ? 'catalog'
        : admin
          ? 'tours'
          : user.role === 'GUIDE'
            ? 'assignments'
            : 'rides'
      : page
  const activeSection = inAccount ? 'profile' : parent
  const label = (p) =>
    p === 'incidents' && user.role === 'GUIDE' ? 'Происшествия и завершение' : pages[p][1]
  const unread = notes.data?.unreadCount ?? 0
  useEffect(() => {
    if (!menu) return
    const close = (e) => {
      if (e.key === 'Escape' && !document.querySelector('dialog[open]')) {
        toggle(false)
        document.querySelector('.mobile')?.focus()
      }
    }
    const desktop = matchMedia('(min-width:1021px)')
    const resize = () => {
      if (desktop.matches) toggle(false)
    }
    desktop.addEventListener('change', resize)
    window.addEventListener('keydown', close)
    return () => {
      desktop.removeEventListener('change', resize)
      window.removeEventListener('keydown', close)
    }
  }, [menu])
  function back() {
    if (history.state?.inside) history.back()
    else go(page)
  }
  function go(p, params = {}, replace = false) {
    if (p === 'catalog' && !params.trip && Object.keys(params).length) delete preferences.catalog
    if (p === 'incidents' && params.tourId) delete preferences.incidents
    set('')
    toggle(false)
    history.replaceState({ ...history.state, y: window.scrollY, showInbox: modal === 'notes' }, '')
    const paramsFromPage =
      modal === 'notes' ? 'notes' : new URLSearchParams(search).has('trip') ? 'trip' : page
    const dest = '#' + p + (Object.keys(params).length ? '?' + new URLSearchParams(params) : '')
    if (replace) history.replaceState({ inside: history.state?.inside, from: history.state?.from }, '', dest)
    else if (location.hash !== dest) history.pushState({ inside: true, from: paramsFromPage }, '', dest)
    setRoute(dest)
    window.scrollTo(0, 0)
  }
  useEffect(() => {
    history.scrollRestoration = 'manual'
    return () => {
      history.scrollRestoration = 'auto'
    }
  }, [])
  useEffect(() => {
    const change = () => {
      const returningToInbox = history.state?.showInbox
      if (returningToInbox) history.replaceState({ ...history.state, showInbox: false }, '')
      setRoute(location.hash)
      toggle(false)
      set(returningToInbox ? 'notes' : '')
      requestAnimationFrame(() => window.scrollTo(0, history.state?.y || 0))
    }
    window.addEventListener('popstate', change)
    return () => window.removeEventListener('popstate', change)
  }, [])
  useEffect(() => {
    document.body.className = [
      client ? 'guest' : '',
      client && page === 'home' && !detail ? 'front' : '',
      menu ? 'opened' : '',
    ].join(' ')
    return () => {
      document.body.className = ''
    }
  }, [page, menu, client, detail])
  return (
    <AppContext.Provider value={{ user, go, logout, admin, page, back, preferences, setTitle }}>
      {menu && <button className="menuShade" aria-label="Закрыть меню" onClick={() => toggle(false)} />}
      <aside id="navigation">
        <Brand go={go} />
        <nav>
          {nav.map((p) => (
            <React.Fragment key={p}>
              {p === 'home' ? <h5>Рабочее место</h5> : p === 'contracts' ? <h5>Учёт и аналитика</h5> : null}
              <button
                aria-current={p === activeSection ? 'page' : undefined}
                className={p === activeSection ? 'current' : ''}
                onClick={() => go(p)}
              >
                <Icon name={pages[p][0]} />
                {label(p)}
              </button>
            </React.Fragment>
          ))}
        </nav>
        <div className="bottom">
          <div dangerouslySetInnerHTML={{ __html: panorama(0, true) }} />
          <button onClick={() => set('credits')}>Авторы фотографий</button>
        </div>
      </aside>
      <div
        id="workspace"
        onClick={(e) => {
          if (menu) {
            toggle(false)
            e.stopPropagation()
          }
        }}
      >
        <header>
          <button
            className="mobile bare"
            aria-label="Меню"
            aria-expanded={menu}
            aria-controls="navigation"
            onClick={() => toggle(!menu)}
          >
            <Icon name="menu" />
          </button>
          <div className="trail" role="navigation" aria-label="Хлебные крошки">
            {parent !== 'home' && (
              <>
                <button className="bare" onClick={() => go('home')}>
                  Главная
                </button>
                <Icon name="right" />
              </>
            )}
            {inAccount && page !== 'profile' && (
              <>
                <button className="bare" onClick={() => go('profile')}>
                  Личный кабинет
                </button>
                <Icon name="right" />
              </>
            )}
            {detail && (
              <>
                <button className="bare" onClick={() => go(parent)}>
                  {label(parent)}
                </button>
                <Icon name="right" />
              </>
            )}
            <b aria-current="page">
              {params.has('trip')
                ? title
                : params.has('number')
                  ? 'Договор № ' + params.get('number')
                  : params.has('checkout')
                    ? 'Оформление'
                    : label(page)}
            </b>
          </div>
          <button
            className="bell bare"
            aria-label="Уведомления"
            title={'Непрочитанных уведомлений: ' + unread}
            onClick={() => set('notes')}
          >
            <Icon name="bell" />
            {unread > 0 && <span className="unreadCount">{unread > 99 ? '99+' : unread}</span>}
          </button>
          <ProfileMenu key={route} />
        </header>
        <main key={route}>
          {inAccount && !detail && <AccountMenu />}
          <Content page={page} params={new URLSearchParams(search)} />
        </main>
        {client && (
          <footer>
            <button className="bare" onClick={() => set('credits')}>
              Авторы фотографий
            </button>
          </footer>
        )}
      </div>
      {modal && (
        <Modal close={() => set('')} title={{ notes: 'Уведомления', credits: 'Авторы фотографий' }[modal]}>
          {modal === 'notes' ? (
            <Inbox />
          ) : (
            <>
              <p>Wikimedia Commons · фотографии уменьшены и преобразованы в WebP.</p>
              {Object.keys(credits).map((c) => (
                <p key={c}>
                  {captions[c]} · <Credit code={c} />
                </p>
              ))}
            </>
          )}
        </Modal>
      )}
    </AppContext.Provider>
  )
}
function App() {
  const [active, set] = useState(signedIn),
    me = useData(active ? '/auth/me' : null)
  useEffect(() => {
    const expire = () => set(false)
    window.addEventListener('expired', expire)
    return () => window.removeEventListener('expired', expire)
  }, [])
  async function logout() {
    try {
      await api('/auth/logout', 'POST')
    } catch {
      alert('Не удалось отозвать сессию на сервере. Локальные данные входа удалены.')
    } finally {
      session(null)
      location.hash = ''
      set(false)
    }
  }
  if (!active)
    return (
      <Auth
        login={(pair) => {
          session(pair)
          set(true)
        }}
      />
    )
  if (!me.data)
    return (
      <main>
        <State q={me} />
        <button onClick={logout}>Выйти</button>
      </main>
    )
  return <Workspace user={me.data} logout={logout} />
}
createRoot(document.getElementById('root')).render(
  <QueryClientProvider client={cache}>
    <App />
  </QueryClientProvider>,
)
