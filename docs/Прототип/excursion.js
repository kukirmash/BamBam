let currentTrip = null,
  rosterQuery = '',
  rosterStatus = ''
function openTrip(t) {
  const state = { role, who, page, filters: filterState() }
  history.replaceState({ ...state, y: scrollY }, '')
  history.pushState({ ...state, trip: t.id }, '', '#excursion-' + t.id)
  restoreTrip(history.state)
}
function leaveTrip() {
  if (currentTrip) history.replaceState(null, '', location.href.split('#')[0])
  currentTrip = null
}
function restoreTrip(state) {
  dialog.close()
  if (state?.role != null) {
    role = state.role
    who = state.who
    page = state.page
    if (role >= 2 && !resource(who)) role = page = 0
  }
  if (state?.filters) filterCache.set(filterKey(), state.filters)
  currentTrip = tour(state?.trip)?.id ?? null
  rosterQuery = rosterStatus = ''
  render()
  window.scrollTo(0, state?.y || 0)
}
window.addEventListener('popstate', (e) => restoreTrip(e.state))

function tripPage(t) {
  const r = route(t.r),
    mins = duration(t)
  const stops = r.points.map((name) => db.points.find((p) => p.name === name) || { name })
  const program =
    '<h2>Программа</h2><ol class="itinerary">' +
    stops
      .map(
        (p) =>
          '<li><b>' +
          esc(p.name) +
          '</b>' +
          (p.address ? '<p>' + esc(p.address) + '</p>' : '') +
          '<p>' +
          esc(p.description) +
          '</p></li>',
      )
      .join('') +
    '</ol>'
  const back =
    page === homes[role]
      ? 'На главную'
      : page !== 0
        ? nav[role][page][1]
        : ['К расписанию', 'В каталог', 'К моим экскурсиям'][role]
  const metadata = row(
    transport(r),
    '<span>' +
      [Math.floor(mins / 60) ? Math.floor(mins / 60) + ' ч' : '', mins % 60 ? (mins % 60) + ' мин' : ''].join(
        ' ',
      ) +
      '</span>',
    badge(t.status),
  )
  const facts = block(
    '<div class="tripFacts">' +
      (role !== 1 ? '<small>Выезд № ' + t.id + '</small>' : '') +
      metadata +
      '<h2>' +
      dateLabel(t.date) +
      ' · ' +
      t.start +
      ' – ' +
      t.end +
      '</h2><p>Место сбора</p><b>' +
      esc(t.point) +
      '</b>' +
      (t.status === planned ? row('Свободно мест', free(t) + ' из ' + t.cap) : '') +
      row('Цена за участника', '<b>' + money(t.price) + '</b>') +
      tripActions(t) +
      '</div>',
  )
  const staff = block(
    '<div class="tripFacts"><h3>' +
      (role === 1 ? 'Ваш гид' : 'Назначения') +
      '</h3>' +
      (role === 1 ? [t.g] : team(t))
        .map((id) => {
          const x = resource(id)
          return row(x.kind === 4 ? 'Автобус' : roles[x.kind], x.kind === 4 ? esc(x.name) : person(x))
        })
        .join('') +
      (role !== 1 && t.d != null ? '<small>Подача автобуса в ' + timeBefore(t, 15) + '</small>' : '') +
      (!role && t.status !== off ? btn('switch:2:' + t.g, 'Перейти в кабинет гида') : '') +
      '</div>',
  )
  const hero = block(
    gallery(t),
    '<div class="tripFacts">' +
      (r.description ? '<p>' + esc(r.description) + '</p>' : '') +
      program +
      '</div>',
  )
  return (
    btn('return', icon('left') + back, 'backLink bare') +
    heading(
      esc(title(t)),
      role !== 1 && tickets(t).length
        ? btn('toRoster', icon('team') + 'Участники · ' + tickets(t).length)
        : '<small>Выезд № ' + t.id + '</small>',
    ) +
    '<div class="tripLayout"><div>' +
    hero +
    (role !== 1 ? staff : '') +
    '</div><div>' +
    facts +
    (role === 1 ? staff : '') +
    '</div></div>' +
    (role === 1 ? routeReviews(t) : roster(t))
  )
}
function tripActions(t) {
  if (role === 1) {
    const b = group(t).find((x) => x.mine && active(x))
    return (
      '<p>18+ · Полный возврат до начала экскурсии.</p>' +
      (b
        ? primary('book:' + b.id, 'Мой договор')
        : t.status !== planned
          ? badge('Продажи закрыты')
          : free(t)
            ? primary('reserve:' + t.id, 'Оформить договор')
            : badge('Мест нет'))
    )
  }
  let content = t.report ? '<p>' + esc(t.report) + '</p>' : ''
  for (const entry of t.pastIncidents || [])
    content += '<p>' + esc(entry.text) + ' · ' + esc(entry.decision) + '</p>'
  if (t.incident)
    content +=
      '<p>Инцидент · ' +
      esc(t.incident) +
      '</p>' +
      (t.decision
        ? '<b>Решение · ' + esc(t.decision) + '</b>'
        : role === 2
          ? '<p>Ожидается решение администратора</p>'
          : row(primary('continue:' + t.id, 'Продолжить'), btn('stop:' + t.id, 'Прекратить')))
  if (!role && t.status === planned)
    content +=
      '<div class="tripControls">' +
      btn('assign:' + t.id, 'Замена ресурсов') +
      btn('remind:' + t.id, 'Напомнить') +
      btn('cancelTour:' + t.id, 'Отменить выезд', 'danger') +
      '</div>'
  if (role === 2 && t.status === planned) content += primary('start:' + t.id, 'Закрыть регистрацию и начать')
  if (role === 2 && t.status === live && (!t.incident || t.decision))
    content +=
      (t.decision === 'Прекратить' ? '' : btn('incident:' + t.id, 'Сообщить о происшествии')) +
      primary('end:' + t.id, 'Завершить и сдать отчёт')
  return content
}
function roster(t) {
  const list = tickets(t)
  if (!list.length) return empty('Нет действующих билетов')
  return (
    '<div class="spread rosterTitle"><h2>Участники · ' +
    list.length +
    '</h2><b>Явка · ' +
    list.filter((b) => b.present).length +
    ' из ' +
    list.length +
    '</b>' +
    btn('toTrip', 'К выезду ↑', 'bare') +
    '</div>' +
    '<div class="rosterFilters">' +
    input('Поиск участника', 'lookup', rosterQuery, 'search', 'placeholder="ФИО, билет или телефон"') +
    select(
      'Явка',
      'attendance',
      opt('', 'Все участники') +
        opt('yes', 'Присутствовали', rosterStatus) +
        opt('no', t.status === planned ? 'Без отметки' : 'Не явились', rosterStatus),
    ) +
    '</div>' +
    '<section class="participants"><div class="member captions"><span>Билет</span><span>Участник</span><span>Телефон</span><span>Регистрация</span></div>' +
    list
      .map(
        (b) =>
          '<div class="member" data-present="' +
          (b.present ? 'yes' : 'no') +
          '"><span>№ ' +
          b.id +
          '</span> <b>' +
          esc(b.name) +
          '</b> <span>' +
          esc(b.phone) +
          '</span> <div>' +
          (b.present
            ? badge('Присутствовал')
            : t.status !== planned
              ? badge('Не явился')
              : role === 2
                ? btn('present:' + b.id, 'Отметить')
                : 'Без отметки') +
          '</div></div>',
      )
      .join('') +
    '<div class="empty" hidden>Никого не нашли. Проверьте поиск и фильтр.</div></section>'
  )
}
function filterRoster() {
  const box = $('.participants')
  if (!box) return
  let count = 0
  for (const el of box.querySelectorAll('[data-present]')) {
    const normalize = (s) => s.toLowerCase().replace(/[\s()+-]/g, '')
    el.hidden =
      !!(rosterStatus && el.dataset.present !== rosterStatus) ||
      !normalize(el.textContent).includes(normalize(rosterQuery))
    if (!el.hidden) count++
  }
  box.querySelector('.empty').hidden = count > 0
}
function photoThumb(b) {
  return reviewImage(b)
    ? btn(
        'photo:' + b.id,
        '<img alt="Фотография к отзыву" src="' + esc(reviewImage(b)) + '">',
        'thumbnail',
        'Увеличить фото',
      ) + (b.samplePhoto ? '<small>Демо · фото маршрута</small>' : '')
    : ''
}
function routeReviews(t) {
  const list = db.bookings
    .filter((b) => b.score && tour(b.t).r === t.r)
    .sort((a, b) => (b.reviewedAt || 0) - (a.reviewedAt || 0))
  if (!list.length) return '<h2>Отзывы</h2>' + empty('У этого маршрута пока нет оценок.')
  return (
    '<h2>Отзывы · ' +
    list.length +
    ' <span class="rating">★ ' +
    (list.reduce((s, b) => s + b.score, 0) / list.length).toFixed(1) +
    '</span></h2>' +
    block(
      ...list.map((b) =>
        row(
          '<div class="grow"><b>' + esc(b.name) + '</b><p>' + esc(b.text) + '</p>' + photoThumb(b) + '</div>',
          '<strong class="stars">' + '★'.repeat(b.score) + '</strong>',
        ),
      ),
    )
  )
}
function reviewForm(b) {
  let photo = '',
    loading = false,
    version = 0
  modal(
    'Отзыв об экскурсии',
    summary(tour(b.t)) +
      '<fieldset class="ratingPicker"><legend>Оценка</legend>' +
      [1, 2, 3, 4, 5]
        .map(
          (n) =>
            '<label><input type="radio" name="score" value="' +
            n +
            '" aria-label="' +
            n +
            ' из 5" ' +
            (n === 5 ? 'checked' : '') +
            '>★</label>',
        )
        .join('') +
      '</fieldset>' +
      field(
        'Комментарий',
        '<textarea name="text" rows="3" maxlength="2000" placeholder="Что запомнилось больше всего?"></textarea>',
      ) +
      field(
        'Фотография · необязательно',
        '<span class="filePick">Выбрать фото<input type="file" accept="image/jpeg,image/png,image/webp" id="attachment"></span>',
      ) +
      '<small>JPEG, PNG или WebP до 12 МБ</small><div class="preview" hidden><img alt="Предпросмотр">' +
      btn('discard', 'Убрать фото') +
      '</div>',
    'Опубликовать',
    (v) => {
      if (loading) return 'Дождитесь обработки фото.'
      if (
        !b.mine ||
        !b.present ||
        b.score ||
        tour(b.t).status !== done ||
        ![1, 2, 3, 4, 5].includes(+v.score)
      )
        return 'Отзыв недоступен.'
      const before = { ...b }
      Object.assign(b, { score: +v.score, text: v.text.trim(), photo, reviewedAt: stamp() })
      try {
        save()
      } catch {
        db.bookings[db.bookings.indexOf(b)] = before
        return 'Недостаточно места в браузере. Уберите фото или выберите другое.'
      }
      finish('Отзыв опубликован')
    },
  )
  const file = $('#attachment'),
    preview = $('.preview'),
    error = dialog.querySelector('.error'),
    publish = dialog.querySelector('button[type=submit],form>button:not([type])')
  function clear() {
    version++
    loading = publish.disabled = false
    preview.hidden = true
    photo = ''
    file.value = ''
    error.textContent = ''
  }
  preview.querySelector('button').onclick = clear
  file.onchange = async () => {
    const image = file.files[0]
    if (!image) return clear()
    const token = ++version
    preview.hidden = true
    photo = ''
    error.textContent = ''
    if (image.size > 12 * 1024 * 1024 || !['image/jpeg', 'image/webp', 'image/png'].includes(image.type)) {
      clear()
      error.textContent = 'Выберите JPEG, PNG или WebP до 12 МБ.'
      return
    }
    loading = publish.disabled = true
    let bitmap
    try {
      bitmap = await createImageBitmap(image)
      if (token !== version) return
      const ratio = Math.min(1, 1100 / Math.max(bitmap.width, bitmap.height))
      const canvas = document.createElement('canvas')
      canvas.width = Math.max(1, Math.round(bitmap.width * ratio))
      canvas.height = Math.max(1, Math.round(bitmap.height * ratio))
      const context = canvas.getContext('2d')
      context.fillStyle = 'white'
      context.fillRect(0, 0, canvas.width, canvas.height)
      context.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
      photo = canvas.toDataURL('image/jpeg', 0.8)
      preview.querySelector('img').src = photo
      preview.hidden = false
    } catch {
      if (token === version) {
        clear()
        error.textContent = 'Не удалось прочитать изображение. Выберите другой файл.'
      }
    } finally {
      bitmap?.close()
      if (token === version) loading = publish.disabled = false
    }
  }
}
