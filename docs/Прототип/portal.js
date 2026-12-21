const images = {} // EMBED_GALLERY
const albums = [
  ['0-4', '0-6', '0-3'],
  ['1-4', '6-1', '1-2'],
  ['2-0', '0-17', '0-1'],
  ['9-2', '10-0', '0-2'],
  ['3-0', '3-1', '3-3'],
  ['4-2', '5-3', '4-1'],
]
const captions = {
  '0-4': 'Исаакиевский собор',
  '0-6': 'Медный всадник',
  '0-3': 'Петропавловская крепость с высоты',
  '1-4': 'Двор Толстовского дома',
  '6-1': 'Владимирский собор',
  '1-2': 'Арки Толстовского дома',
  '2-0': 'Дворцовая площадь с высоты',
  '0-17': 'Александровская колонна',
  '0-1': 'Зимний дворец',
  '9-2': 'Ночной Дворцовый мост',
  '10-0': 'Казанский собор',
  '0-2': 'Разведённые пролёты Дворцового моста',
  '3-0': 'Большой каскад',
  '3-1': 'Петергоф с высоты',
  '3-3': 'Фонтаны Нижнего парка',
  '4-2': 'Набережная канала Грибоедова',
  '5-3': 'Сенная площадь',
  '4-1': 'Демидов мост',
  '0-8': 'Набережная Мойки',
}
const stories = [
  'Начнём у Исаакиевского собора. С площади рассмотрим гранитные колонны, найдём скульптуры на фронтонах и выясним, как поднимали тяжёлые детали купола. На Сенатской площади подойдём к Медному всаднику и посмотрим, как меняется силуэт памятника со стороны Невы. Затем переедем на Васильевский остров. У Ростральных колонн гид поможет узнать здания на противоположном берегу. Здесь будет время для панорамных фотографий.',
  'От Владимирской площади свернём с шумных улиц в переулки старого города. Сравним парадный фасад доходного дома с его дворовой стороной, научимся отличать хозяйственные пристройки от жилых флигелей. У Дома-кольца разберёмся, зачем архитектору понадобился круглый двор. Завершим прогулку у Толстовского дома. Посмотрим через высокие арки на анфиладу дворов. В закрытые для посетителей подъезды и дворы группа не заходит.',
  'Встретимся у Александровской колонны и обойдём Дворцовую площадь по периметру. Гид покажет, как дуга Главного штаба объединяет разные здания в один ансамбль. Под аркой посмотрим на перспективу Большой Морской улицы, затем подойдём к Зимнему дворцу. На фасаде найдём повторяющиеся детали, гербы и скульптуры. Это прогулка по площади и набережной, без посещения музейных залов.',
  'От Гостиного двора проедем по Невскому проспекту, наблюдая за отражениями витрин и фонарей в каналах. У Казанского собора остановимся, чтобы рассмотреть колоннаду и найти точку для симметричного кадра. Затем выйдем к Неве у Дворцового моста. Гид расскажет, как устроен разводной пролёт, и покажет огни Стрелки Васильевского острова. Разводка моста в программу не входит. Освещение зависит от сезона.',
  'С площади Искусств отправимся в Петергоф. По дороге гид расскажет о загородных резиденциях на южном берегу Финского залива. У Большого дворца посмотрим на Морской канал, спустимся вдоль Большого каскада и у грота разберёмся, как вода поступает к фонтанам. По аллеям Нижнего парка дойдём до Монплезира и сделаем остановку на берегу залива. Фонтаны работают по сезону. Осмотр дворцов предусмотрен снаружи.',
  'На Сенной площади представим, как выглядел этот торговый район во времена Достоевского. Отсюда пройдём к Кокушкину мосту, сверим повороты и расстояния с описаниями в романе «Преступление и наказание». По пути обсудим, почему мосты и узкие лестницы так часто появляются в сценах романа. У дома, который связывают с Раскольниковым, отделим городские легенды от деталей, оставленных автором.',
]
for (const r of db.routes) if (r.description == null && stories[r.id]) r.description = stories[r.id]
const demoFeedback = [
  'У собора гид показала детали, которые я всегда пропускала.',
  'Больше всего понравилась остановка у Невы.',
  'На Стрелке хотелось задержаться подольше.',
  'Удобная точка сбора. Хорошо слышно гида.',
  'Удалось посмотреть город с разных берегов.',
  'Запомнился рассказ о Медном всаднике.',
]
db.bookings
  .filter((b) => b.score && !b.mine && tour(b.t).r === 0)
  .forEach((b, i) => {
    if (!b.text && demoFeedback[i]) {
      b.text = demoFeedback[i]
      b.samplePhoto = albums[0][i % 3]
    }
  })
function reviewImage(b) {
  return b.photo || images[b.samplePhoto]?.[4]
}
function credit(code) {
  const [url, author, license, link] = images[code]
  return (
    '<a target="_blank" rel="noopener" href="' +
    esc(url) +
    '">' +
    esc(author) +
    '</a> · ' +
    (link ? '<a target="_blank" rel="noopener" href="' + esc(link) + '">' + esc(license) + '</a>' : license)
  )
}
function credits() {
  modal(
    'Фотографии',
    '<p>Wikimedia Commons. Изображения уменьшены и преобразованы в WebP. Для каждого снимка указаны автор и лицензия оригинала.</p>' +
      Object.keys(images)
        .map((code) => '<div><b>' + captions[code] + '</b><p>' + credit(code) + '</p></div>')
        .join(''),
  )
}
function routeAlbum(r) {
  return r.photos ?? albums[r.id] ?? []
}
function choosePhotos(r) {
  const selected = routeAlbum(r)
  const codes = [...new Set([...selected, ...Object.keys(images)])]
  return (
    '<details><summary>Фотографии маршрута</summary><p>Выберите снимки для галереи.</p>' +
    select(
      'Обложка',
      'coverCode',
      opt('auto', 'Первое выбранное фото') + codes.map((c) => opt(c, captions[c])).join(''),
    ) +
    '<div class="photoChoices">' +
    codes
      .map(
        (code) =>
          '<label><input type="checkbox" value="' +
          code +
          '" ' +
          (selected.includes(code) ? 'checked' : '') +
          '><img alt="" src="' +
          images[code][4] +
          '">' +
          captions[code] +
          '</label>',
      )
      .join('') +
    '</div></details>'
  )
}
function cover(r, compact = false) {
  const code = routeAlbum(r)[0]
  if (!code) return panorama(r.id, !compact)
  return `<img class="${compact ? 'scene' : 'cover'}" alt="${compact ? '' : esc(captions[code])}" src="${images[code][4]}">`
}
function gallery(t) {
  if (!routeAlbum(route(t.r)).length) return panorama(t.r, true)
  return '<div class="gallery" tabindex="0" aria-label="Фотографии маршрута">' + slide(t, 0) + '</div>'
}
function slide(t, n) {
  const album = routeAlbum(route(t.r)),
    i = (n + album.length) % album.length,
    code = album[i]
  return (
    '<div class="frame" data-count="' +
    album.length +
    '" data-index="' +
    i +
    '"><img src="' +
    images[code][4] +
    '" alt="' +
    captions[code] +
    '">' +
    btn('slide:-1', icon('left'), '', 'Предыдущая фотография') +
    btn('slide:1', icon('right'), '', 'Следующая фотография') +
    '<span>' +
    (i + 1) +
    ' / ' +
    album.length +
    '</span></div><div class="caption" aria-live="polite">' +
    captions[code] +
    '<small>' +
    credit(code) +
    '</small></div>'
  )
}
function moveSlide(delta) {
  const el = $('.gallery')
  if (!el) return
  el.innerHTML = slide(tour(currentTrip), +el.firstChild.dataset.index + delta)
  el.focus({ preventScroll: true })
}
document.addEventListener('keydown', (e) => {
  if (e.target.closest('.gallery') && ['ArrowLeft', 'ArrowRight'].includes(e.key))
    moveSlide(e.key === 'ArrowRight' ? 1 : -1)
})
let swipe
document.addEventListener(
  'touchstart',
  (e) => {
    swipe = e.target.closest('.frame') ? e.touches[0] : null
  },
  { passive: true },
)
document.addEventListener('touchend', (e) => {
  if (!swipe) return
  const dx = e.changedTouches[0].clientX - swipe.clientX,
    dy = e.changedTouches[0].clientY - swipe.clientY
  if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy)) moveSlide(dx < 0 ? 1 : -1)
  swipe = null
})
const homes = [10, 4, 3, 2]
function crumbs() {
  const home = homes[role]
  const path = [[home, 'Главная']]
  if (contractView) {
    const parent = role ? 1 : 4
    path.push(
      [parent, nav[role][parent][1]],
      [null, contractView.id ? 'Договор № ' + contractView.id : 'Оформление'],
    )
  } else if (currentTrip) {
    const parent = role === 1 ? 0 : page === home ? 0 : page
    path.push([parent, nav[role][parent][1]], [null, title(tour(currentTrip))])
  } else if (page !== home) path.push([page, nav[role][page][1]])
  return (
    '<div class="trail" role="navigation" aria-label="Хлебные крошки">' +
    path
      .map(([id, text], i) =>
        i === path.length - 1
          ? '<b aria-current="page">' + esc(text) + '</b>'
          : btn('page:' + id, esc(text), 'bare'),
      )
      .join(icon('right')) +
    '</div>'
  )
}
function navigate(id, format, filters) {
  history.replaceState(
    { ...history.state, role, who, page, trip: currentTrip, y: scrollY, filters: filterState() },
    '',
  )
  const applied =
    filters ??
    (format
      ? format === 'all'
        ? {}
        : { format }
      : filterCache.get([role, role >= 2 ? who : '', id].join('/')) || {})
  history.pushState({ role, who, page: id, filters: applied }, '', '#page-' + role + '-' + id)
  restoreTrip(history.state)
}
function landing() {
  if (role === 1) return clientHome()
  const mine = sorted().filter((t) => !role || team(t).includes(who))
  const current = mine.filter((t) => t.status === live)
  const next = mine.filter((t) => t.status === planned && t.date >= today)
  return (
    heading('Главная', primary('page:0', nav[role][0][1])) +
    metrics([
      ['Сегодня', mine.filter((t) => t.date === today && t.status !== off).length],
      ['В пути', current.length],
      ['Запланировано', next.length],
      ['Завершено', mine.filter((t) => t.status === done).length],
    ]) +
    (!role
      ? btn('page:9', 'Происшествия без решения · ' + current.filter((t) => t.incident && !t.decision).length)
      : role === 2
        ? btn('page:1', 'Управление экскурсиями')
        : btn('page:1', 'Мои начисления')) +
    '<h2>Текущие и ближайшие экскурсии</h2>' +
    block(
      ...[...current, ...next]
        .slice(0, 6)
        .map((t) =>
          row(
            '<div class="grow">' + summary(t) + '</div>',
            badge(t.status),
            role === 3 ? btn('page:0', 'Мои рейсы') : btn('tour:' + t.id, 'Открыть'),
          ),
        ),
      current.length + next.length ? '' : empty('Нет ближайших экскурсий'),
    )
  )
}
