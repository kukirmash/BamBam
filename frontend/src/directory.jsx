import { Filters, useFilters, types } from './filters'
import React, { useEffect, useRef, useState } from 'react'
import L from 'leaflet'
import 'leaflet/dist/leaflet.css'
import { api, useList } from './api'
import {
  Action,
  Upload,
  PrivateImage,
  AccountFields,
  Credentials,
  Field,
  Form,
  Icon,
  Modal,
  State,
  Title,
  clean,
  fullName,
  money,
  roles,
} from './ui'
import { Cover, Format } from './catalog'
import { Personal } from './contracts'
import { History } from './history'
import { localPhoto } from './photos'
import { captions } from './art'
function Location({ item }) {
  const ref = useRef(),
    map = useRef(),
    [lat, a] = useState(item.latitude ?? ''),
    [lng, b] = useState(item.longitude ?? ''),
    [failed, fail] = useState(false)
  useEffect(() => {
    const m = L.map(ref.current).setView([lat || 59.935, lng || 30.32], lat ? 16 : 12)
    map.current = m
    L.tileLayer(
      'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/{z}/{y}/{x}',
      { attribution: 'Esri, HERE, Garmin, OpenStreetMap contributors', maxZoom: 19 },
    )
      .on('tileerror', () => fail(true))
      .addTo(m)
    m.on('click', ({ latlng }) => {
      a(latlng.lat.toFixed(6))
      b(latlng.lng.toFixed(6))
    })
    const observer = new ResizeObserver(() => m.invalidateSize())
    observer.observe(ref.current)
    return () => {
      observer.disconnect()
      m.remove()
    }
  }, [])
  useEffect(() => {
    if (lat === '' || lng === '' || Math.abs(lat) > 90 || Math.abs(lng) > 180) return
    const marker = L.circleMarker([+lat, +lng], { radius: 8, fillOpacity: 1 }).addTo(map.current)
    map.current.panTo([+lat, +lng])
    return () => marker.remove()
  }, [lat, lng])
  return (
    <div className="pointLocation">
      <div ref={ref} className="map" />
      <small>
        {failed
          ? 'Карта недоступна, укажите координаты вручную.'
          : 'Выберите место на карте или укажите координаты.'}
      </small>
      <div className="row">
        <label>
          Широта
          <input
            name="latitude"
            type="number"
            step="any"
            min="-90"
            max="90"
            value={lat}
            required
            onChange={(e) => a(e.target.value)}
          />
        </label>
        <label>
          Долгота
          <input
            name="longitude"
            type="number"
            step="any"
            min="-180"
            max="180"
            value={lng}
            required
            onChange={(e) => b(e.target.value)}
          />
        </label>
      </div>
    </div>
  )
}
function Photos({ item, photos, setPhotos }) {
  const [cover, choose] = useState(item.cover || '')
  const [library, setLibrary] = useState(() => {
    // Сохраняем исходные адреса уже прикреплённых фото даже при смене порта.
    const options = new Map((item.photos || []).map((url, i) => [url, 'Фото ' + (i + 1)]))
    for (const [id, title] of Object.entries(captions)) {
      const src = '/photos/' + id + '.webp'
      const original = item.photos?.find((url) => localPhoto(url) === src)
      options.set(original || location.origin + src, title)
    }
    return options
  })
  function add(url) {
    setLibrary((old) => {
      if (old.has(url)) return old
      const number = [...old.keys()].filter((u) => u.startsWith('/api/v1/uploads/')).length + 1
      return new Map(old).set(url, 'Загруженное фото ' + number)
    })
    setPhotos((old) => (old.includes(url) ? old : [...old, url]))
  }
  function toggle(url, checked) {
    if (!checked && url === cover) choose('')
    setPhotos((old) => (checked ? [...old, url] : old.filter((u) => u !== url)))
  }
  return (
    <details className="catalogPhotos">
      <summary>Фотографии и обложка</summary>
      <Upload purpose="catalog" onUploaded={add} />
      <label>
        Обложка
        <select name="cover" value={cover} onChange={(e) => choose(e.target.value)}>
          <option value="">Автоматически</option>
          {photos.map((url) => (
            <option key={url} value={url}>
              {library.get(url)}
            </option>
          ))}
        </select>
      </label>
      <div className="photoChoices">
        {[...library].map(([url, title]) => (
          <label key={url}>
            <input
              type="checkbox"
              checked={photos.includes(url)}
              onChange={(e) => toggle(url, e.target.checked)}
            />
            {url.startsWith('/api/v1/uploads/') ? (
              <PrivateImage path={url.slice(7)} className="photoPreview" alt="" />
            ) : (
              <img src={localPhoto(url)} alt="" />
            )}
            {title}
          </label>
        ))}
      </div>
    </details>
  )
}
function Stops({ ids, set }) {
  const q = useList('/points')
  function move(i, d) {
    const next = [...ids]
    next.splice(i + d, 0, ...next.splice(i, 1))
    set(next)
  }
  return (
    <div className="stops">
      <h3>Порядок посещения</h3>
      <State q={q} empty={!q.rows.length && 'Сначала создайте точки маршрута'} />
      {ids.map((id, i) => (
        <div className="stop" key={i}>
          <select
            required
            aria-label={'Точка ' + (i + 1)}
            value={id}
            onChange={(e) => set(ids.map((x, j) => (i === j ? e.target.value : x)))}
          >
            <option value="">Выберите точку</option>
            {q.rows.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
          <button
            type="button"
            aria-label={'Переместить точку ' + (i + 1) + ' вверх'}
            disabled={!i}
            onClick={() => move(i, -1)}
          >
            ↑
          </button>
          <button
            type="button"
            aria-label={'Переместить точку ' + (i + 1) + ' вниз'}
            disabled={i === ids.length - 1}
            onClick={() => move(i, 1)}
          >
            ↓
          </button>
          <button
            type="button"
            className="danger"
            aria-label={'Убрать точку ' + (i + 1)}
            disabled={ids.length === 1}
            onClick={() => set(ids.filter((_, j) => i !== j))}
          >
            ×
          </button>
        </div>
      ))}
      <button type="button" onClick={() => set([...ids, ''])}>
        Добавить точку
      </button>
    </div>
  )
}
function Editor({ kind, item, close, title }) {
  const [photos, setPhotos] = useState(item.photos || [])
  const [ids, set] = useState(item.points?.map((p) => p.pointId) || ['']),
    staff = kind === 'staff',
    bus = kind === 'buses'
  const path = '/' + kind + (item.id ? '/' + item.id : '')
  function save(v) {
    let body
    if (bus || staff) {
      body = { ...clean(v), available: !!v.available }
      if (bus) body.capacity = +v.capacity
    } else {
      body = {
        ...v,
        photos,
        cover: v.cover || null,
      }
      if (kind === 'routes') body.points = ids.map((pointId, i) => ({ pointId, position: i + 1 }))
      else {
        body.latitude = +v.latitude
        body.longitude = +v.longitude
      }
    }
    return api(path, item.id ? 'PUT' : 'POST', body)
  }
  return (
    <Modal title={title} close={close} wide={!bus}>
      <Form save={save} done={close}>
        {staff && !item.id ? (
          <>
            <AccountFields staff />
            <Credentials create />
          </>
        ) : staff || bus ? (
          <>
            {staff ? (
              <>
                <Personal p={item} />
                <Field
                  name="hourlyRate"
                  type="number"
                  label="Ставка, ₽/ч"
                  step=".01"
                  min="0"
                  value={item.hourlyRate}
                />
              </>
            ) : (
              <>
                <Field label="Госномер" name="plate" value={item.plate} />
                <Field
                  label="Пассажирских мест"
                  type="number"
                  min="1"
                  name="capacity"
                  value={item.capacity}
                />
              </>
            )}
            <label>
              <input type="checkbox" name="available" defaultChecked={item.available ?? true} />
              Доступен
            </label>
          </>
        ) : (
          <>
            <Field label="Название" name="name" value={item.name} />
            <Field label="Описание" name="description" type="textarea" optional value={item.description} />
            {kind === 'points' ? (
              <Location item={item} />
            ) : (
              <>
                <Field label="Формат" name="format" value={item.format}>
                  <option value="WALKING">Пешеходная</option>
                  <option value="BUS">Автобусная</option>
                </Field>
                <Stops ids={ids} set={set} />
              </>
            )}
            <Photos item={item} photos={photos} setPhotos={setPhotos} />
          </>
        )}
        {item.id && (
          <>
            {(staff || bus) && <History filter={{ resourceId: item.id }} />}
            <Action
              className="danger"
              method="DELETE"
              path={path}
              ask="Удалить запись из справочника?"
              done={close}
            >
              Удалить
            </Action>
          </>
        )}
      </Form>
    </Modal>
  )
}
export function Directory({ kind, title }) {
  const q = useList('/' + kind),
    [edit, set] = useState(null)
  const label = {
    staff: 'Добавить сотрудника',
    routes: 'Новый маршрут',
    points: 'Новая точка',
    buses: 'Добавить автобус',
  }[kind]
  const points = useList(kind === 'routes' ? '/points' : null),
    routes = useList(kind === 'points' ? '/routes' : null)
  const available = [
    'Доступность',
    [
      ['yes', 'Доступен'],
      ['no', 'Недоступен'],
    ],
  ]
  const fields = {
    staff: {
      job: [
        'Должность',
        [
          ['GUIDE', 'Гид'],
          ['DRIVER', 'Водитель'],
        ],
      ],
      available,
    },
    buses: { available, minSeats: ['Мест от', 'number'] },
    routes: { format: types },
    points: {
      coords: [
        'Координаты',
        [
          ['yes', 'Заданы'],
          ['no', 'Не заданы'],
        ],
      ],
      used: [
        'Использование',
        [
          ['yes', 'В маршруте'],
          ['no', 'Не используется'],
        ],
      ],
    },
  }[kind]
  const list = useFilters(kind, q.rows, (r) => ({
    search: [
      r.name,
      r.plate,
      fullName(r),
      r.phone,
      r.description,
      r.latitude,
      r.longitude,
      roles[r.role],
      ...(r.points || []).map((p) => points.rows.find((x) => x.id === p.pointId)?.name),
    ].join(' '),
    job: r.role,
    available: r.available ? 'yes' : 'no',
    format: r.format,
    seats: r.capacity,
    coords: r.latitude == null ? 'no' : 'yes',
    used: routes.rows.some((t) => t.points?.some((p) => p.pointId === r.id)) ? 'yes' : 'no',
  }))
  const rows = list.rows
  return (
    <>
      <Title
        action={
          <button className="primary" onClick={() => set({})}>
            <Icon name="plus" />
            {label}
          </button>
        }
      >
        {title}
      </Title>
      <Filters
        list={list}
        fields={fields}
        placeholder={
          {
            points: 'Название или адрес',
            buses: 'Модель или госномер',
            staff: 'ФИО или телефон',
            routes: 'Маршрут или точка',
          }[kind]
        }
      />
      <State q={q} empty={list.error || (!rows.length && 'Нет записей')} />
      <section>
        {rows.map((r) => (
          <div className="row" key={r.id}>
            {kind === 'points' ? <Icon name="pin" /> : r.name && <Cover compact item={r} />}
            <div className="grow">
              <h3>{r.name || r.plate || fullName(r)}</h3>
              {r.role && (
                <small>
                  {roles[r.role]} · {r.phone} · {money(r.hourlyRate)}/ч
                </small>
              )}
              {r.format && (
                <>
                  <Format format={r.format} />
                  <p>
                    {r.points
                      ?.map((p) => points.rows.find((x) => x.id === p.pointId)?.name)
                      .filter(Boolean)
                      .join(' → ')}
                  </p>
                </>
              )}
              {kind === 'points' && (
                <small>
                  {r.latitude}, {r.longitude} {r.description}
                </small>
              )}
              {r.capacity && <small>Мест · {r.capacity}</small>}
            </div>

            {r.available != null && <span>{r.available ? 'Доступен' : 'Недоступен'}</span>}
            <button className="secondary" onClick={() => set(r)}>
              Изменить
            </button>
          </div>
        ))}
      </section>
      {edit && <Editor title={edit.id ? title : label} kind={kind} item={edit} close={() => set(null)} />}
    </>
  )
}
