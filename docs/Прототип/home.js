let featureIndex = 0
function featuredTrips() {
  const seen = new Set()
  return sorted().filter((t) => {
    if (t.status !== planned || t.date < today || free(t) <= 0 || seen.has(t.r)) return false
    seen.add(t.r)
    return true
  })
}
function featuredPhoto() {
  const list = featuredTrips()
  if (!list.length) return '<img class="cover" src="' + images['0-8'][4] + '" alt="Набережная Мойки">'
  featureIndex = (featureIndex + list.length) % list.length
  const t = list[featureIndex]
  const r = route(t.r),
    photo = routeAlbum(r).at(-1)
  const art = photo
    ? '<img class="cover" src="' + images[photo][4] + '" alt="' + esc(captions[photo]) + '">'
    : cover(r)
  return (
    `<button class="postcard" data-action="offer:${t.id}">${art}
 <span><small>Маршруты · ${featureIndex + 1} / ${list.length}</small><strong>${esc(title(t))} ${icon('right')}</strong></span></button>` +
    (list.length > 1
      ? '<div class="turn">' +
        btn('feature:-1', icon('left'), '', 'Предыдущий маршрут') +
        btn('feature:1', icon('right'), '', 'Следующий маршрут') +
        '</div>'
      : '')
  )
}
function changeFeature(direction) {
  featureIndex += direction
  $('.featureImage').innerHTML = featuredPhoto()
  $('.featureImage [data-action="feature:' + direction + '"]')?.focus({ preventScroll: true })
}
function searchTrips() {
  const form = $('.tripFinder')
  if (!form.reportValidity()) return
  const values = Object.fromEntries(new FormData(form))
  const filters = { availability: 'yes' }
  if (values.date) filters.after = filters.before = values.date
  if (values.format) filters.format = values.format
  if (values.maxPrice) filters.maxPrice = values.maxPrice
  navigate(0, null, filters)
}
function clientHome() {
  const items = sorted().filter((t) => t.status === planned && t.date >= today)
  const upcoming = items.find((t) => group(t).some((b) => b.mine && active(b)))
  const own = upcoming && group(upcoming).find((b) => b.mine && active(b))
  const suggestions = featuredTrips().slice(0, 3)
  return (
    `<div class="discovery">
 <div class="intro">
 <span class="city">${icon('pin')} Санкт-Петербург и Петергоф</span>
 <h1>Петербург<br><i>в деталях</i></h1>
 <p>Пройдите сквозь арки старых дворов, посмотрите на город с набережных или отправьтесь к фонтанам Петергофа вместе с местным гидом.</p>
 </div>
 <div class="featureImage" aria-live="polite">${featuredPhoto()}</div>
 <form class="tripFinder">
 ${input('Когда поедем?', 'date', '', 'date', 'data-blank min="' + today + '"')}
 ${field('Формат', '<select name="format">' + opt('', 'Любой формат') + opt('walk', 'Пешком') + opt('bus', 'На автобусе') + '</select>')}
 ${field('Цена за человека', '<select name="maxPrice">' + opt('', 'Любая цена') + [1000, 1500, 2000, 2500].map((v) => opt(v, 'До ' + money(v))).join('') + '</select>')}
 <button type="submit" class="primary" data-action="searchTrips">${icon('search')}Найти экскурсии</button>
 </form></div>` +
    (own
      ? '<section class="nextBooking">' +
        row(
          icon('calendar'),
          '<div class="grow"><small>Ваша ближайшая экскурсия</small>' + summary(upcoming) + '</div>',
          badge(own.state),
          btn('book:' + own.id, own.state === paid ? 'Открыть билет' : 'К договору'),
        ) +
        '</section>'
      : '') +
    '<div class="spread homeHeading"><h2>Ближайшие экскурсии</h2>' +
    btn('format:all', 'Весь каталог ' + icon('right'), 'bare') +
    '</div>' +
    catalogCards(suggestions) +
    `<div class="storyBand"><img src="${images['0-8'][4]}" alt="Дома вдоль набережной Мойки">
 <div><small>О бюро «БамБам»</small><h2>От Сенной до Петергофа</h2>
 <p>Наши гиды показывают, как устроен город. На прогулке по дворам вы узнаете, зачем архитектору понадобился круглый двор. На Сенной сравните современный Петербург с описаниями в романе Достоевского.</p>
 <p>Пешком удобно исследовать один квартал. Чтобы посмотреть оба берега Невы или съездить за город, выбирайте поездку на автобусе с остановками. У бюро свой автопарк. Все программы рассчитаны на взрослых от 18 лет.</p>
 <div>${btn('format:walk', icon('walk') + 'Пешком')}${btn('format:bus', icon('bus') + 'На автобусе')}</div></div></div>
 <div class="travelNotes"><div><h2>Перед поездкой</h2><p>Проверьте время встречи и сохраните билет на телефоне.</p></div>
 <section>${[
   [
     'Как забронировать место?',
     'Проверьте данные в личном кабинете. Выберите экскурсию, проверьте договор и начните оплату в течение 15 минут с момента резерва. Подтверждённая оплата означает согласие с условиями договора.',
   ],
   [
     'Где найти билет и место встречи?',
     'Откройте оплаченную экскурсию в разделе «Мои договоры». Там указаны место и время сбора. Придите немного заранее, покажите гиду именной билет с QR-кодом и документ, удостоверяющий личность.',
   ],
   [
     'Что взять на экскурсию?',
     'Возьмите документ и билет. Выбирайте удобную обувь и одежду по погоде. Даже на автобусных экскурсиях часть программы проходит на улице.',
   ],
   [
     'Как отменить участие?',
     'До начала программы откройте договор и нажмите «Отказаться от участия». После подтверждения банка вам вернётся полная сумма.',
   ],
 ]
   .map(([q, a]) => '<details><summary>' + q + '</summary><p>' + a + '</p></details>')
   .join('')}</section></div>`
  )
}

document.addEventListener('submit', (e) => {
  if (e.target.matches('.tripFinder')) {
    e.preventDefault()
    searchTrips()
  }
})
document.addEventListener('input', (e) => {
  if (e.target.matches('.tripFinder input[type=date]'))
    e.target.toggleAttribute('data-blank', !e.target.value)
})
