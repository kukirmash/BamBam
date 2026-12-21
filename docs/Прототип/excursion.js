let roleSelected = false,
  contractView = null,
  currentTrip = null,
  rosterQuery = '',
  rosterStatus = ''
function openTrip(t) {
  if (!t || role === 3 || (role === 2 && (t.g !== who || t.status === off)))
    return toast('Нет доступа к экскурсии')
  const state = { role, who, page, filters: filterState() }
  history.replaceState({ ...state, y: scrollY }, '')
  history.pushState({ ...state, trip: t.id }, '', '#excursion-' + t.id)
  restoreTrip(history.state)
}
function leaveTrip() {
  contractView = null
  if (currentTrip) history.replaceState(null, '', location.href.split('#')[0])
  currentTrip = null
}
function restoreTrip(state) {
  dialog.close()
  if (state?.role != null && (state.role !== role || (role >= 2 && state.who !== who)) && roleSelected) {
    state = { role, who, page: homes[role] }
    history.replaceState(state, '', '#page-' + role + '-' + state.page)
  }
  roleSelected = true
  if (state?.role != null) {
    role = state.role
    who = state.who
    page = state.page
    if (role >= 2 && (resource(who)?.kind !== role || resource(who).hidden)) role = page = 0
  }
  if (state?.filters) filterCache.set(filterKey(), state.filters)
  contractView = null
  if (state?.contract) {
    const { id, trip } = state.contract
    const b = booking(id)
    if (id ? b && (role === 0 || (role === 1 && b.mine)) : role === 1 && tour(trip))
      contractView = state.contract
    else toast('Нет доступа к договору')
  }
  currentTrip = tour(state?.trip)?.id ?? null
  if (role === 3 || (role === 2 && (tour(currentTrip)?.g !== who || tour(currentTrip)?.status === off)))
    currentTrip = null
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
      (role !== 1 ? '<small>Экскурсия № ' + t.id + '</small>' : '') +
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
      (role === 1 ? 'Ваш гид' : t.status === off ? 'Назначения сняты' : 'Назначения') +
      '</h3>' +
      (role === 1 ? [t.g] : team(t))
        .map((id) => {
          const x = resource(id)
          return row(x.kind === 4 ? 'Автобус' : roles[x.kind], x.kind === 4 ? esc(x.name) : person(x))
        })
        .join('') +
      (role !== 1 && t.d != null ? '<small>Подача автобуса в ' + esc(pickup(t)) + '</small>' : '') +
      (!role && t.assignments?.length
        ? '<details><summary>Предыдущие назначения</summary>' +
          t.assignments
            .map(
              (x) =>
                '<p>До ' +
                momentLabel(x.at) +
                ' · ' +
                x.ids.map((id) => esc(resource(id).name)).join(' · ') +
                '</p>',
            )
            .join('') +
          '</details>'
        : '') +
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
        : '<small>Экскурсия № ' + t.id + '</small>',
    ) +
    '<div class="tripLayout"><div>' +
    hero +
    (role !== 1 ? staff : '') +
    '</div><div>' +
    facts +
    (role === 1 ? staff : '') +
    '</div></div>' +
    (role === 1 ? routeReviews(t) : outcomePanel(t) + (t.status === off ? '' : roster(t)))
  )
}
function tripActions(t) {
  if (role === 1) {
    const b = group(t).find((x) => x.mine && active(x))
    return (
      '<p>18+ · Полный возврат до начала экскурсии.</p>' +
      (b
        ? primary('book:' + b.id, 'Мой договор № ' + b.id)
        : t.status !== planned
          ? badge('Продажи закрыты')
          : free(t)
            ? primary('reserve:' + t.id, 'Оформить договор')
            : badge('Мест нет') + btn('page:0', 'Выбрать другую дату'))
    )
  }
  let content = t.report ? '<p>' + esc(t.report) + '</p>' : ''
  for (const entry of t.pastIncidents || [])
    content += '<p>' + momentLabel(entry.at) + ' · ' + esc(entry.text) + ' · ' + esc(entry.decision) + '</p>'
  if (t.incident)
    content +=
      '<p>Инцидент · ' +
      momentLabel(t.incidentAt) +
      ' · ' +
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
      btn('cancelTour:' + t.id, 'Отменить экскурсию', 'danger') +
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
  const scan = role === 2 && t.status === planned ? btn('scan:' + t.id, 'Проверить QR или номер') : ''
  if (!list.length) return scan + empty('Нет действующих билетов')
  return (
    '<div class="spread rosterTitle"><h2>Участники · ' +
    list.length +
    '</h2><b>Явка · ' +
    list.filter((b) => b.present).length +
    ' из ' +
    list.length +
    '</b>' +
    scan +
    btn('toTrip', 'К экскурсии ↑', 'bare') +
    '</div>' +
    '<div class="rosterFilters">' +
    input('Поиск участника', 'lookup', rosterQuery, 'search', 'placeholder="ФИО, билет или телефон"') +
    select(
      'Явка',
      'attendance',
      opt('', 'Все участники') +
        opt('yes', 'Присутствовали', rosterStatus) +
        opt('no', t.status === planned ? 'Не проверен' : 'Не явились', rosterStatus),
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
                ? '<small>Не проверен</small>' + btn('present:' + b.id, 'Отметить')
                : 'Не проверен') +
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
      if (!Number.isInteger(+v.score) || +v.score < 1 || +v.score > 5)
        return 'Выберите целую оценку от 1 до 5.'
      if (b.score) return 'Отзыв уже опубликован.'
      if (!b.present) return 'Нет отметки о присутствии.'
      if (tour(b.t).status !== done) return 'Оставить отзыв можно только после проведения экскурсии.'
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

function verifyTicket(t, value) {
  const id = String(value).trim().replace(/^№\s*/, '')
  if (!/^\d+$/.test(id)) return 'Введите номер билета.'
  const b = booking(id)
  if (!b?.issued) return 'Билет не найден.'
  if (b.t !== t.id) return 'Билет другой экскурсии.'
  if (b.state !== paid) return 'Билет аннулирован.'
  if (b.present) return 'Этот участник уже отмечен.'
  if (t.status !== planned) return 'Регистрация закрыта.'
  if (role !== 2 || who !== t.g) return 'Нет доступа к регистрации.'
}
function checkTicket(t, value) {
  const error = verifyTicket(t, value)
  if (error) {
    if (dialog.open) dialog.querySelector('.error').textContent = error
    else toast(error)
    return
  }
  const b = booking(String(value).replace('№', '').trim())
  confirmAction('Подтвердить личность', esc(b.name) + ' · Билет № ' + b.id + ' · ' + esc(b.phone), () => {
    const problem = verifyTicket(t, b.id)
    if (problem) return problem
    Object.assign(b, { present: true, checkedAt: stamp(), checkedBy: who })
    rosterQuery = rosterStatus = ''
    finish('Явка отмечена')
  })
}
async function scanTicket(t) {
  modal(
    'Проверка билета',
    '<video muted playsinline hidden></video><small role="status">Разрешите доступ к камере или введите номер вручную.</small>' +
      input(
        'Номер билета',
        'number',
        /^\d+$/.test(rosterQuery) ? rosterQuery : '',
        'text',
        'required inputmode="numeric"',
      ),
    'Проверить',
    (v) => checkTicket(t, v.number),
  )
  const video = dialog.querySelector('video')
  const stop = () => video.srcObject?.getTracks().forEach((track) => track.stop())
  const active = () => dialog.open && video.isConnected
  dialog.addEventListener('close', stop, { once: true })
  try {
    video.srcObject = await navigator.mediaDevices.getUserMedia({
      video: { facingMode: { ideal: 'environment' }, width: { ideal: 720 } },
      audio: false,
    })
    if (!active()) return stop()
    video.hidden = false
    await video.play()
    const canvas = document.createElement('canvas'),
      ctx = canvas.getContext('2d', { willReadFrequently: true })
    canvas.width = video.videoWidth
    canvas.height = video.videoHeight
    while (active()) {
      ctx.drawImage(video, 0, 0)
      const code = jsQR(ctx.getImageData(0, 0, canvas.width, canvas.height).data, canvas.width, canvas.height)
      if (code) {
        checkTicket(t, code.data)
        break
      }
      await new Promise((resolve) => setTimeout(resolve, 150))
    }
  } catch {
    if (active())
      dialog.querySelector('[role=status]').textContent = 'Камера недоступна. Введите номер билета.'
  } finally {
    stop()
    video.hidden = true
  }
}
function outcomePanel(t) {
  if (t.status === off && !role)
    return (
      '<h2>Обработка договоров</h2>' +
      block(
        ...group(t).map((b) =>
          row(
            '№ ' + b.id,
            esc(b.name),
            badge(b.state),
            b.payment ? badge(paymentLabel(b)) : '',
            btn('book:' + b.id, 'Детали'),
          ),
        ),
      )
    )
  if (![done, cut].includes(t.status)) return ''
  const list = tickets(t),
    n = list.filter((b) => b.present).length
  const entries = [
    ...(t.pastIncidents || []),
    ...(t.incident ? [{ at: t.incidentAt, text: t.incident, decision: t.decision }] : []),
  ]
  return (
    '<h2>Отчёт гида · № ' +
    t.id +
    '</h2>' +
    block(
      row(person(resource(t.g)), badge(t.status), hours(workMinutes(t))),
      row(
        'Начало',
        momentLabel(t.started || +new Date(t.date + 'T' + t.start)),
        'Окончание',
        momentLabel(t.ended || +new Date(t.date + 'T' + t.end)),
      ),
      row('Присутствовали · ' + n, 'Не явились · ' + (list.length - n)),
      row(t.status === cut ? 'Причина прерывания' : 'Выполнение и отклонения', esc(t.report)),
      ...entries.map((x) => row(momentLabel(x.at), esc(x.text), badge(x.decision))),
      ...(!role
        ? list
            .filter((b) => b.score)
            .map((b) => row(esc(b.name), badge('★ ' + b.score), esc(b.text), photoThumb(b)))
        : []),
    )
  )
}
