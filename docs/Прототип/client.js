function account() {
  const p = db.profile
  const own = db.bookings.filter((b) => b.mine && active(b))
  const next = own
    .filter((b) => [planned, live].includes(tour(b.t).status))
    .sort((a, b) => {
      const x = tour(a.t),
        y = tour(b.t)
      return (x.date + x.start).localeCompare(y.date + y.start)
    })
  const past = own.filter((b) => b.present && tour(b.t).status === done)
  return (
    heading('Личный кабинет', btn('profile', 'Изменить данные')) +
    '<div class="account">' +
    block(
      row(person({ ...p, id: 1 }), badge('Клиент')),
      row('Дата рождения', esc(p.birthday.split('-').reverse().join('.'))),
      row('Паспорт', '•••• ••••' + esc(p.passport.slice(-2))),
      row('Телефон', esc(p.phone)),
      row('Электронная почта', esc(p.email || 'Не указана')),
    ) +
    block(
      row('<h3>Мои экскурсии</h3>', btn('page:0', 'Каталог')),
      row('Предстоящие', next.length),
      row('Посещённые', past.length),
      row(btn('page:1', 'Все договоры'), btn('page:2', 'Отзывы · ' + past.filter((b) => b.score).length)),
    ) +
    '</div>' +
    '<h2>Ближайшие экскурсии</h2>' +
    block(
      ...(next.length
        ? next.map((b) =>
            row(
              '<div class="grow">' + summary(tour(b.t)) + '</div>',
              badge(b.state),
              btn('book:' + b.id, b.state === paid ? 'Билет' : 'Договор'),
            ),
          )
        : [empty('Вы пока не выбрали экскурсию.')]),
    )
  )
}
function profileError(v) {
  if (
    !v.name ||
    v.name.trim().split(/\s+/).length < 2 ||
    !v.phone ||
    v.phone.replace(/\D/g, '').length < 10 ||
    !/^\d{4} ?\d{6}$/.test(v.passport) ||
    !v.birthday
  )
    return 'Проверьте ФИО, дату рождения, паспорт и телефон в личном кабинете.'
  if (v.birthday > String(+today.slice(0, 4) - 18) + today.slice(4))
    return 'Участнику должно быть не менее 18 лет.'
}
function editProfile(b) {
  const p = db.profile
  modal(
    'Личные данные',
    '<p>Используйте вымышленные данные. Они сохраняются в этом браузере и подставляются в новые договоры.</p>' +
      input('Фамилия и имя', 'name', p.name) +
      input('Дата рождения', 'birthday', p.birthday, 'date') +
      input(
        'Паспорт · серия и номер',
        'passport',
        p.passport,
        'text',
        'required pattern="[0-9]{4} ?[0-9]{6}"',
      ) +
      input('Телефон', 'phone', p.phone, 'tel', 'required pattern="[+0-9 ()\\-]{10,20}"') +
      input('Электронная почта', 'email', p.email, 'email', 'placeholder="Необязательно"'),
    b ? 'Сохранить и обновить проект' : 'Сохранить',
    (v) => {
      v.name = v.name.trim().replace(/\s+/g, ' ')
      const error = profileError(v)
      if (error) return error
      db.profile = v
      expire()
      for (const draft of db.bookings.filter((x) => x.mine && x.state === reserved)) Object.assign(draft, v)
      if (b) {
        save()
        render()
        documents(b)
      } else finish('Данные сохранены')
    },
  )
}
function catalog() {
  const items = sorted().filter((t) => t.status === planned && t.date >= today)
  return (
    heading('Каталог экскурсий') +
    listing(
      items,
      {
        format: types,
        ...dates,
        availability,
        timing,
        maxPrice: ['Цена до, ₽', 'number'],
        maxHours: [
          'Длительность',
          [
            [2, 'До 2 часов'],
            [3, 'До 3 часов'],
            [5, 'До 5 часов'],
          ],
        ],
        sort: order,
      },
      tripData,
      catalogCards,
      'Маршрут, место или гид',
    )
  )
}
function catalogCards(items) {
  if (!items.length) return empty('Пока нет доступных экскурсий')
  return (
    '<div class="catalogGrid">' +
    items
      .map((t) => {
        const mins = duration(t),
          slots = free(t)
        const time = [
          Math.floor(mins / 60) ? Math.floor(mins / 60) + ' ч' : '',
          mins % 60 ? (mins % 60) + ' мин' : '',
        ].join(' ')
        return `<button type="button" class="tourCard offer" data-action="offer:${t.id}">
 <span class="tourArt">${cover(route(t.r))}${transport(route(t.r))}</span>
 <span class="tourBody"><small>${dateLabel(t.date)} · ${t.start} <span>·</span> ${time}</small>
 <strong>${esc(title(t))}</strong><span class="meeting">${icon('pin')}${esc(t.point)}</span>
 <span class="fare"><b>${money(t.price)}</b><span>${slots ? 'Свободно ' + slots + ' из ' + t.cap : 'Мест нет'}</span>${icon('right')}</span></span></button>`
      })
      .join('') +
    '</div>'
  )
}
function reserve(t) {
  const error = profileError(db.profile)
  if (error) return modal('Личные данные', '<p>' + error + '</p>' + btn('profile', 'Изменить данные'))
  modal(
    'Оформление договора',
    summary(t) +
      '<div class="info"><small>Участник из личного кабинета</small><h3>' +
      esc(db.profile.name) +
      '</h3><p>' +
      esc(db.profile.phone) +
      '</p></div><b>К оплате · ' +
      money(t.price) +
      '</b><p>Резерв действует 15 минут. Перед подписанием вы сможете проверить проект договора.</p>',
    'Зарезервировать место',
    () => {
      expire()
      if (t.status !== planned || !free(t) || group(t).some((x) => x.mine && active(x)))
        return 'Резерв недоступен. Проверьте договоры или выберите другую дату.'
      const b = {
        ...db.profile,
        id: 1001 + db.bookings.length,
        t: t.id,
        mine: true,
        state: reserved,
        until: stamp() + 900000,
      }
      db.bookings.push(b)
      save()
      navigate(1)
      documents(b)
    },
  )
}
