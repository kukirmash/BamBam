// Перенос старых текстовых маршрутов в общий справочник без сброса договоров.
if (!db.points) {
  const sample = demo().routes
  const examples = [
    [59.9329, 30.3086, 'Осмотр ансамбля площади и фасадов Исаакиевского собора.'],
    [59.9364, 30.3022, 'Памятник Петру I и панорама Невы.'],
    [59.9443, 30.3065, 'Вид на Петропавловскую крепость и Ростральные колонны.'],
    [59.9275, 30.3476, 'История Владимирской церкви и старой торговой площади.'],
    [59.9272, 30.3164, 'Необычная форма двора и архитектура доходных домов.'],
    [59.9297, 30.3409, 'Проходные дворы и высокие арки.'],
    [59.939, 30.3158, 'История создания монумента.'],
    [59.9381, 30.3171, 'Триумфальная арка и ансамбль площади.'],
    [59.9405, 30.3137, 'Фасады императорской резиденции.'],
    [59.9344, 30.3356, 'Торговые галереи Невского проспекта.'],
    [59.9343, 30.3246, 'Колоннада собора в вечернем свете.'],
    [59.9411, 30.3086, 'Панорама набережных и огни города.'],
    [59.9373, 30.3323, 'Знакомство с гидом и отправление в Петергоф.'],
    [59.8845, 29.9084, 'Панорама Большого каскада.'],
    [59.885, 29.9083, 'Устройство фонтанов и водоводов.'],
    [59.8881, 29.9191, 'Дворец на берегу Финского залива.'],
    [59.927, 30.3205, 'Петербург в романах Достоевского.'],
    [59.9269, 30.3132, 'Прогулка вдоль канала Грибоедова.'],
    [59.9292, 30.3114, 'Литературные адреса «Преступления и наказания».'],
  ]
  const names = sample.flatMap((r) => r.points)
  db.points = [...new Set(db.routes.flatMap((r) => r.points))].map((name, id) => {
    const [lat, lon, description] = examples[names.indexOf(name)] || []
    return { id, name, lat, lon, description, address: '' }
  })
}
function pointDirectory() {
  return (
    heading('Точки маршрутов', primary('point', icon('plus') + 'Новая точка')) +
    listing(
      db.points,
      {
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
      recordData,
      (list) =>
        block(
          ...list.map((p) =>
            row(
              icon('pin'),
              '<div class="grow"><h3>' +
                esc(p.name) +
                '</h3><p>' +
                esc(p.address) +
                ' ' +
                (p.lat == null ? 'Координаты не указаны' : p.lat + ', ' + p.lon) +
                '</p><p>' +
                esc(p.description) +
                '</p></div>',
              btn('point:' + p.id, 'Изменить'),
            ),
          ),
        ),
      'Название, адрес или описание',
    )
  )
}
function removePoint(id) {
  const p = db.points.find((p) => p.id === id)
  const routes = db.routes.filter((r) => r.points.includes(p.name))
  if (routes.length) {
    dialog.querySelector('.error').textContent =
      'Точка используется в маршрутах: ' + routes.map((r) => r.name).join(', ')
    return
  }
  confirmAction('Удалить точку?', esc(p.name), () => {
    archiveVersion('Точка', p)
    db.points = db.points.filter((x) => x !== p)
    finish('Точка удалена')
  })
}
function editPoint(p) {
  modal(
    p ? 'Изменить точку' : 'Новая точка',
    '<div class="pointFields">' +
      input('Название', 'name', p?.name) +
      input('Адрес или ориентир', 'address', p?.address, 'text', 'placeholder="Например, у главного входа"') +
      field(
        'Описание для участников',
        '<textarea rows="2" name="description">' + esc(p?.description) + '</textarea>',
      ) +
      '<small>Нажмите на карту или введите координаты вручную.</small></div><div class="pointLocation"><div class="map"><div class="tiles"></div><span class="marker" hidden></span><div class="zoom">' +
      btn('zoomIn', '+', 'square', 'Приблизить') +
      btn('zoomOut', '−', 'square', 'Отдалить') +
      '</div><div class="credits"><a target="_blank" rel="noopener" href="https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer">Esri, HERE, Garmin, OpenStreetMap contributors</a></div></div><small class="mapMessage" role="status"></small>' +
      row(
        input('Широта', 'lat', p?.lat, 'number', 'required min="-85.051128" max="85.051128" step="any"'),
        input('Долгота', 'lon', p?.lon, 'number', 'required min="-180" max="180" step="any"'),
      ) +
      '</div>' +
      (p ? btn('removePoint:' + p.id, 'Удалить точку', 'danger') : ''),
    'Сохранить точку',
    (v) => {
      v.name = v.name.trim()
      v.lat = +v.lat
      v.lon = +v.lon
      if (!v.name || db.points.some((x) => x !== p && x.name.toLowerCase() === v.name.toLowerCase()))
        return 'Укажите уникальное название точки.'
      if (p) {
        archiveVersion('Точка', p)
        for (const r of db.routes) r.points = r.points.map((name) => (name === p.name ? v.name : name))
        for (const t of db.tours) if (t.point === p.name && t.status === planned) t.point = v.name
        Object.assign(p, v)
      } else
        db.points.push({
          ...v,
          id:
            Math.max(
              -1,
              ...db.points.map((x) => x.id),
              ...(db.versions || []).filter((v) => v.kind === 'Точка').map((v) => v.item.id),
            ) + 1,
        })
      finish('Точка сохранена')
    },
  )
  setupMap()
}
function routePicker(r) {
  return (
    '<b>Точки в порядке посещения</b><div class="stops">' +
    (r.points || ['']).map(stopField).join('') +
    '</div>' +
    btn('addStop', icon('plus') + 'Добавить точку маршрута') +
    '<small>Новые места создаются в разделе «Точки маршрутов».</small>'
  )
}
function stopField(name) {
  return (
    '<div class="stop"><select aria-label="Точка маршрута" required>' +
    opt('', 'Выберите точку', name) +
    db.points.map((p) => opt(p.name, p.name, name)).join('') +
    '</select>' +
    btn('up', '↑', 'square', 'Выше') +
    btn('down', '↓', 'square', 'Ниже') +
    btn('drop', icon('close'), 'square', 'Убрать') +
    '</div>'
  )
}
function setupPicker() {
  const box = $('.stops')
  dialog.querySelector('[data-action=addStop]').onclick = () =>
    box.insertAdjacentHTML('beforeend', stopField(''))
  box.onclick = (e) => {
    const el = e.target.closest('.stop')
    if (!el) return
    switch (e.target.closest('button')?.dataset.action) {
      case 'drop':
        el.remove()
        break
      case 'up':
        el.previousElementSibling?.before(el)
        break
      case 'down':
        el.nextElementSibling?.after(el)
        break
    }
  }
}
// Проекция Web Mercator. Подложка загружается только в редакторе точки.
function setupMap() {
  const box = $('.map'),
    tiles = $('.tiles'),
    marker = $('.marker'),
    lat = $('[name=lat]'),
    lon = $('[name=lon]'),
    message = $('.mapMessage')
  const valid = () => lat.checkValidity() && lon.checkValidity()
  let zoom = valid() ? 16 : 12
  const size = () => 256 * 2 ** zoom
  function project(a, b) {
    return [
      (b / 360 + 0.5) * size(),
      (0.5 - Math.asinh(Math.tan((a * Math.PI) / 180)) / (2 * Math.PI)) * size(),
    ]
  }
  const point = () => project(+lat.value, +lon.value)
  let center = valid() ? point() : project(59.936, 30.32)
  const origin = () => [center[0] - box.clientWidth / 2, center[1] - box.clientHeight / 2]
  function mark() {
    marker.hidden = !valid()
    if (marker.hidden) return
    const [x, y] = point(),
      [l, t] = origin()
    marker.style.left = x - l + 'px'
    marker.style.top = y - t + 'px'
  }
  function draw() {
    const [l, t] = origin()
    tiles.replaceChildren()
    message.textContent = 'Карта загружается…'
    for (let i = Math.floor(l / 256); i * 256 < l + box.clientWidth; i++) {
      for (let j = Math.floor(t / 256); j * 256 < t + box.clientHeight; j++) {
        if (i < 0 || j < 0 || i >= 2 ** zoom || j >= 2 ** zoom) continue
        const img = new Image()
        img.alt = ''
        img.style.cssText = 'left:' + (i * 256 - l) + 'px;top:' + (j * 256 - t) + 'px'
        img.onload = () => {
          if (img.isConnected && [...tiles.children].every((tile) => tile.naturalWidth))
            message.textContent = ''
        }
        img.onerror = () => {
          if (img.isConnected) {
            img.hidden = true
            message.textContent = 'Карта загружена не полностью. Можно ввести координаты вручную.'
          }
        }
        img.src =
          'https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/' +
          zoom +
          '/' +
          j +
          '/' +
          i
        tiles.append(img)
      }
    }
    mark()
  }
  function scale(delta) {
    if (zoom + delta < 2 || zoom + delta > 18) return
    const selected =
      valid() &&
      Math.abs(point()[0] - center[0]) < box.clientWidth / 2 &&
      Math.abs(point()[1] - center[1]) < box.clientHeight / 2
    center = (selected ? point() : center).map((x) => x * 2 ** delta)
    zoom += delta
    draw()
  }
  box.querySelector('[data-action=zoomIn]').onclick = () => scale(1)
  box.querySelector('[data-action=zoomOut]').onclick = () => scale(-1)
  for (const field of [lat, lon])
    field.onchange = () => {
      if (valid()) center = point()
      draw()
    }
  let drag
  box.onpointerdown = (e) => {
    if (e.target.closest('button,a') || e.button !== 0) return
    box.setPointerCapture(e.pointerId)
    drag = [e.clientX, e.clientY]
  }
  box.onpointermove = (e) => {
    if (!drag) return
    const shift = 'translate(' + (e.clientX - drag[0]) + 'px,' + (e.clientY - drag[1]) + 'px)'
    tiles.style.transform = shift
    marker.style.translate = e.clientX - drag[0] + 'px ' + (e.clientY - drag[1]) + 'px'
  }
  box.onpointerup = (e) => {
    if (!drag) return
    const dx = e.clientX - drag[0],
      dy = e.clientY - drag[1]
    box.onpointercancel()
    if (Math.hypot(dx, dy) > 4) {
      center = center.map((n, i) => Math.min(size(), Math.max(0, n - (i ? dy : dx))))
      draw()
    } else {
      const rect = box.getBoundingClientRect(),
        [l, t] = origin()
      const x = (l + e.clientX - rect.left) / size(),
        y = (t + e.clientY - rect.top) / size()
      if (x < 0 || x > 1 || y < 0 || y > 1) return
      lat.value = ((Math.atan(Math.sinh(Math.PI * (1 - 2 * y))) * 180) / Math.PI).toFixed(6)
      lon.value = (360 * x - 180).toFixed(6)
      mark()
    }
  }
  box.onpointercancel = () => {
    drag = null
    tiles.style.transform = ''
    marker.style.translate = ''
  }
  const resize = new ResizeObserver(() => {
    if (box.isConnected && dialog.open) draw()
    else resize.disconnect()
  })
  resize.observe(box)
  dialog.addEventListener('close', () => resize.disconnect(), { once: true })
}
