import { test, expect } from '@playwright/test'
test('Автобусная экскурсия от планирования до отзыва', async ({ browser, request }) => {
  test.skip(process.env.BAMBAM_TEST_DATABASE !== 'isolated', 'Требуется изолированная база с имитацией банка')
  const seed = String(Date.now()).slice(-8)
  const password = 'test-' + seed
  const admin = { phone: process.env.TEST_PHONE, password: process.env.TEST_PASSWORD }
  const errors = []
  async function post(url, data, token) {
    const r = await request.post('/api/v1' + url, {
      data,
      headers: token ? { Authorization: 'Bearer ' + token } : {},
    })
    expect(r.ok(), url + ' ' + r.status() + (r.ok() ? '' : await r.text())).toBeTruthy()
    return r.json()
  }
  const token = (await post('/auth/login', admin)).accessToken
  const person = { firstName: 'Анна', lastName: 'Тестова', birthDate: '1992-03-04', password }
  async function staff(n, role) {
    const input = { ...person, phone: '+79' + n + seed, role, hourlyRate: '500', available: true }
    const { id } = await post('/staff', input, token)
    return { ...input, id }
  }
  const guide = await staff(1, 'GUIDE'),
    driver = await staff(2, 'DRIVER')
  const client = { ...person, phone: '+793' + seed, passportSeries: '1234', passportNumber: '123456' }
  await post('/auth/register', client)
  const { id: busId } = await post('/buses', { plate: 'А' + seed, capacity: 20, available: true }, token)
  const { id: pointId } = await post(
    '/points',
    { name: 'Сенная ' + seed, latitude: 59.92, longitude: 30.3 },
    token,
  )
  const name = 'Петербург ' + seed
  const { id: routeId } = await post(
    '/routes',
    {
      name,
      format: 'BUS',
      photos: ['http://localhost:5173/photos/0-17.webp', 'http://localhost:5173/photos/0-2.webp'],
      points: [{ pointId, position: 1 }],
    },
    token,
  )
  const at = (m) => new Date(Date.now() + m * 60000).toISOString()
  await post(
    '/tours',
    {
      routeId,
      meetingPointId: pointId,
      startsAt: at(30),
      endsAt: at(90),
      pickupAt: at(15),
      pickupPlace: 'Площадь',
      seatLimit: 3,
      price: '1200.50',
      guideId: guide.id,
      driverId: driver.id,
      busId,
    },
    token,
  )
  async function login(u) {
    const p = await browser.newPage()
    p.setDefaultTimeout(5000)
    p.on('pageerror', (e) => {
      errors.push(e.message)
      console.error(e.message)
    })
    p.on('response', async (r) => {
      if (r.status() >= 400 && r.url().includes('/api/'))
        console.error(r.url(), r.status(), await r.text().catch(() => ''))
    })
    p.on('dialog', (d) => d.accept())
    await p.goto('/')
    await p.getByLabel('Телефон').fill(u.phone)
    await p.getByLabel('Пароль').fill(u.password)
    await p.getByText('Войти', { exact: true }).click()
    await p.locator('header').waitFor()
    return p
  }
  const button = (p, name) => p.getByRole('button', { name, exact: true }).first().click()
  const g = await login(guide),
    d = await login(driver)
  await expect(g.locator('main img.scene').first()).toHaveAttribute('src', '/photos/0-17.webp')
  for (const p of [g, d]) {
    await button(p, 'Согласование')
    await expect(p.locator('.gallery img')).toHaveAttribute('src', '/photos/0-17.webp')
    await button(p, 'Следующая фотография')
    await expect(p.locator('.gallery img')).toHaveAttribute('src', '/photos/0-2.webp')
    await expect.poll(() => p.locator('.gallery img').evaluate((img) => img.naturalWidth)).toBeGreaterThan(0)
    const saved = p.waitForResponse((r) => r.url().endsWith('/approval'))
    await button(p, 'Принять')
    expect((await saved).ok()).toBeTruthy()
  }
  await d.locator('.profile').click()
  await d.locator('#profileLinks').getByText('Личный кабинет').click()
  await expect(d.locator('.account')).toContainText('Не указан')
  await button(d, 'Изменить данные')
  await d.locator('dialog input[name=passport]').fill('0123456789')
  await d.locator('dialog input[name=email]').fill('driver@example.org')
  await button(d, 'Сохранить')
  await expect(d.locator('main')).toContainText('driver@example.org')
  await d.reload()
  await expect(d.locator('.account')).toContainText('•••• ••••••')
  await expect(d.locator('.account')).not.toContainText('456789')
  const c = await login(client)
  await c.locator('.tourCard').first().waitFor()
  await button(c, 'Каталог')
  await c.locator('.findField input').fill(name)
  await expect(c.locator('.tourCard')).toHaveCount(1)
  await c.locator('.tourCard').filter({ hasText: name }).click()
  const calendar = await c.getByRole('link', { name: 'Добавить в календарь' }).getAttribute('href')
  expect(decodeURIComponent(calendar)).toContain('SUMMARY:' + name)
  await expect(c.locator('.itinerary')).toContainText('Сенная')
  await c.goBack()
  await expect(c.locator('.findField input')).toHaveValue(name)
  await c.locator('.tourCard').filter({ hasText: name }).click()
  await button(c, 'Оформить договор')
  await button(c, 'Зарезервировать место')
  await button(c, 'Исправить данные')
  await c.getByLabel('Имя', { exact: true }).fill('Нина')
  await c.locator('[name=passportSeries]').fill('1234')
  expect(await c.locator('[name=passportNumber]').evaluate((e) => e.checkValidity())).toBe(false)
  await c.locator('[name=passportSeries]').clear()
  await button(c, 'Обновить проект')
  await expect(c.locator('main')).toContainText('Версия 2')
  await expect(c.getByText('Подписать договор')).toHaveCount(0)
  await expect(c.locator('main')).toContainText('вы соглашаетесь с условиями договора')
  await c.getByRole('button', { name: /^Оплатить/ }).click()
  await c.locator('.ticket img').waitFor()
  await expect(c.locator('.contractPaper')).toContainText('Клиент подтвердил версию 2')
  await expect(c.locator('.contractPaper')).toContainText('Нина')
  const download = c.waitForEvent('download')
  await button(c, 'Скачать PDF')
  const pdf = await download
  expect(pdf.suggestedFilename()).toMatch(/^Договор-\d+-v2\.pdf$/)
  expect(await pdf.failure()).toBeNull()
  // Перехватываем системные диалоги, чтобы не отправлять данные за пределы теста.
  await c.evaluate(() => {
    window.print = () => {
      window.printRequested = true
    }
    Object.defineProperties(navigator, {
      canShare: { value: ({ files }) => files[0].type === 'application/pdf', configurable: true },
      share: {
        value: async ({ files }) => {
          window.sharedHeader = await files[0].slice(0, 5).text()
        },
        configurable: true,
      },
    })
  })
  await button(c, 'Отправить PDF')
  await expect.poll(() => c.evaluate(() => window.sharedHeader)).toBe('%PDF-')
  await button(c, 'Печать')
  expect(await c.evaluate(() => window.printRequested)).toBe(true)
  await c.emulateMedia({ media: 'print' })
  await expect(c.locator('.contractPaper')).toBeVisible()
  await expect(c.locator('.ticket')).toBeHidden()
  await expect(c.locator('.contractHistory')).toBeHidden()
  await c.emulateMedia({ media: 'screen' })
  const second = { ...client, phone: '+796' + seed, passportNumber: seed.slice(-6) }
  await post('/auth/register', second)
  const other = await login(second)
  await button(other, 'Каталог')
  await other.locator('.tourCard').filter({ hasText: name }).click()
  await button(other, 'Оформить договор')
  await button(other, 'Зарезервировать место')
  await other.getByRole('button', { name: /^Оплатить/ }).click()
  await other.locator('.ticket img').waitFor()
  await other.getByText('Отказаться от участия', { exact: true }).click()
  await other.getByLabel('Причина').fill('Изменились планы')
  await button(other, 'Подтвердить отказ')
  await expect(other.locator('main')).toContainText('Аннулирован')
  await expect(other.locator('main')).toContainText('Возврат')
  await other.close()
  await g.reload()
  await expect(g.locator('.tripLayout')).toBeVisible()
  // Передаём QR из оплаченного билета через видеопоток вместо физической камеры.
  const qr = await c.locator('.ticket img').evaluate(async (img) => {
    await img.decode()
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 256
    canvas.getContext('2d').drawImage(img, 0, 0, 256, 256)
    return canvas.toDataURL()
  })
  await g.evaluate(async (url) => {
    const img = new Image()
    img.src = url
    await img.decode()
    const canvas = document.createElement('canvas')
    canvas.width = canvas.height = 256
    navigator.mediaDevices.getUserMedia = async () => {
      const stream = canvas.captureStream(10)
      canvas.getContext('2d').drawImage(img, 0, 0)
      return stream
    }
  }, qr)
  await button(g, 'Проверить QR или номер')
  await expect(g.getByRole('searchbox')).toHaveValue(/^[0-9a-f-]{36}$/)
  await button(g, 'Отметить')
  const confirmed = g.getByRole('checkbox', { name: 'Личность и билет проверены' })
  await expect(confirmed).not.toBeChecked()
  await g.getByText('Личность и билет проверены').click()
  await expect(confirmed).toBeChecked()
  await button(g, 'Зарегистрировать')
  await expect(g.locator('#roster')).toContainText('Присутствовал')
  const a = await login(admin)
  await button(a, 'Открыть')
  await expect(a.locator('#roster')).toContainText('Присутствовал')
  await expect(a.getByRole('button', { name: 'Отметить', exact: true })).toHaveCount(0)
  const member = a.locator('#roster .member:not(.captions)').first()
  const badge = await member.locator('.badge').boundingBox()
  const contract = await member.getByRole('button').boundingBox()
  expect(contract.x >= badge.x + badge.width + 7 || contract.y >= badge.y + badge.height + 7).toBe(true)
  await a.getByText('История изменений', { exact: true }).click()
  const entry = a.locator('.historyEntry').first()
  await entry.locator('summary').click()
  await expect(entry.locator('dl')).toBeVisible()
  await expect(entry).not.toContainText('currentState')
  await expect(entry.locator('pre')).toHaveCount(0)
  await a.getByText('История изменений', { exact: true }).click()
  await button(a, 'Отправить напоминание')
  await expect(a.locator('main')).toContainText('Отправлено напоминаний — 3')
  await button(a, 'Отправить напоминание')
  await expect(a.locator('main')).toContainText('Все получатели уже получили напоминание')
  await button(g, 'Закрыть регистрацию и начать')
  await expect(g.locator('dialog')).toHaveCount(0)
  await button(g, 'Сообщить о происшествии')
  await button(g, 'Новое происшествие')
  await g.getByLabel('Описание').fill('Дождь ' + seed)
  await button(g, 'Сохранить')
  await expect(g.locator('main')).toContainText('Дождь ' + seed)
  await button(a, 'Происшествия')
  await a
    .locator('section')
    .filter({ hasText: 'Дождь ' + seed })
    .getByText('Продолжить', { exact: true })
    .click()
  await expect(
    a
      .locator('section')
      .filter({ hasText: 'Дождь ' + seed })
      .locator('.badge'),
  ).toHaveText('Продолжить')
  await button(g, 'Мои экскурсии')
  await expect(g.locator('.cards img.cover').first()).toHaveAttribute('src', '/photos/0-17.webp')
  await button(g, 'Список группы')
  await button(g, 'Завершить и сдать отчёт')
  await button(g, 'Отправить итоговый отчёт')
  await expect(g.locator('.cards')).toContainText('Проведена')
  await expect(g.locator('dialog')).toHaveCount(0)
  await c.locator('#navigation').getByText('Личный кабинет').click()
  await button(c, 'Мои отзывы')
  await expect(c.locator('main')).toContainText(name)
  await expect(c.locator('main')).not.toContainText(/[0-9a-f]{8}-[0-9a-f]{4}-/)
  await button(c, 'Оставить отзыв')
  await c.getByLabel('Комментарий').fill('Отлично ' + seed)
  const photo = c.locator('dialog input[type=file]')
  await photo.setInputFiles('public/photos/0-8.webp')
  await expect(c.getByAltText('Предпросмотр фото')).toBeVisible()
  await button(c, 'Отменить выбор')
  await expect(photo).toHaveValue('')
  await photo.setInputFiles('public/photos/0-8.webp')
  await button(c, 'Опубликовать')
  await expect(c.locator('main')).toContainText('Отлично ' + seed)
  await button(c, 'Увеличить · Фото отзыва')
  await expect(c.locator('dialog .fullPhoto')).toBeVisible()
  await c.keyboard.press('Escape')
  await button(a, 'Уведомления')
  await a.getByLabel(/Только непрочитанные/).check()
  await expect(a.locator('.notice .textLink').filter({ hasText: name }).first()).toBeVisible()
  await a.locator('.notice .textLink').filter({ hasText: name }).first().click()
  await expect(a.locator('h1')).toHaveText(name)
  await button(a, 'К уведомлениям')
  await button(a, 'Прочитано')
  if (await a.getByRole('button', { name: 'Прочитать все' }).isVisible()) {
    await button(a, 'Прочитать все')
    await expect(a.locator('.unreadToggle')).toContainText('· 0')
  }
  await button(a, 'Закрыть')
  await button(a, 'Главная')
  await button(a, 'Отчёты')
  await button(a, 'Рассчитать')
  await a.locator('table').first().waitFor()
  const file = a.waitForEvent('download')
  await button(a, 'Сохранить PDF')
  expect((await file).suggestedFilename()).toMatch(/pdf$/)
  expect(errors).toEqual([])
  for (const p of [c, g, d, a]) await p.close()
})
test('Планирование пешеходной экскурсии в редакторах', async ({ page }) => {
  test.skip(process.env.BAMBAM_TEST_DATABASE !== 'isolated', 'Требуется изолированная база')
  const seed = String(Date.now()).slice(-8)
  const click = (name) => page.getByRole('button', { name, exact: true }).first().click()
  const field = (name) => page.locator('[name="' + name + '"]')
  const fill = async (v) => {
    for (const [k, x] of Object.entries(v)) await field(k).fill(x)
  }
  const save = async (label = 'Сохранить') => {
    await click(label)
    await expect(page.locator('dialog')).toHaveCount(0)
  }
  page.on('pageerror', (e) => console.error(e.message))
  await page.route('https://server.arcgisonline.com/**', (r) => r.abort())
  await page.goto('/')
  await fill({ phone: process.env.TEST_PHONE, password: process.env.TEST_PASSWORD })
  await click('Войти')
  await click('Сотрудники')
  await click('Добавить сотрудника')
  await fill({
    lastName: 'Иванов',
    firstName: 'Пётр',
    birthDate: '1992-03-04',
    phone: '+794' + seed,
    password: 'test-' + seed,
    hourlyRate: '450',
  })
  await save()
  await click('Точки маршрутов')
  await click('Новая точка')
  await fill({ name: 'Дворцовая ' + seed, latitude: '59.938', longitude: '30.3' })
  await save()
  await click('Маршруты')
  await click('Новый маршрут')
  await fill({ name: 'Пешком ' + seed })
  await page.getByText('Фотографии и обложка').click()
  await page.locator('input[type=file]').setInputFiles('public/photos/0-8.webp')
  await expect(field('photos')).toHaveCount(0)
  await expect(page.getByRole('checkbox', { name: 'Загруженное фото 1' })).toBeChecked()
  await field('cover').selectOption({ index: 1 })
  await page.getByLabel('Точка 1').selectOption({ label: 'Дворцовая ' + seed })
  await save()
  await click('Экскурсии')
  await click('Новая экскурсия')
  await expect(page.locator('.planPrice')).toHaveCSS('border-top-width', '0px')
  await field('routeId').selectOption({ label: 'Пешком ' + seed })
  await field('meetingPointId').selectOption({ label: 'Дворцовая ' + seed })
  const tomorrow = new Date(Date.now() + 86400000).toISOString().slice(0, 10)
  await fill({ startsAt: tomorrow + 'T13:00', endsAt: tomorrow + 'T14:00', price: '900', seatLimit: '15' })
  await click('Предпросмотр подбора')
  await expect(field('guideId')).not.toHaveValue('')
  await save('Сохранить экскурсию')
  await expect(page.locator('.triprow').filter({ hasText: seed })).toBeVisible()
  await click('Календарь')
  await expect(page.locator('.month')).toBeVisible()
})
test('Регистрация клиента и выход на телефоне', async ({ page }) => {
  test.skip(process.env.BAMBAM_TEST_DATABASE !== 'isolated', 'Требуется изолированная база')
  await page.setViewportSize({ width: 390, height: 844 })
  const seed = String(Date.now()).slice(-8)
  const click = (name) => page.getByRole('button', { name, exact: true }).first().click()
  await page.goto('/')
  await click('Зарегистрироваться')
  for (const [name, value] of Object.entries({
    lastName: 'Петрова',
    firstName: 'Мария',
    birthDate: '1991-04-04',
    phone: '8 (95' + seed[0] + ') ' + seed.slice(1, 4) + '-' + seed.slice(4),
    password: 'test-' + seed,
    passportSeries: '1234',
    passportNumber: '123456',
  }))
    await page.locator('[name="' + name + '"]').fill(value)
  await click('Показать')
  await expect(page.locator('[name=password]')).toHaveAttribute('type', 'text')
  await click('Скрыть')
  await click('Зарегистрироваться')
  await expect(page.locator('.discovery')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  await click('Меню')
  await page.keyboard.press('Escape')
  await expect(page.locator('aside')).toBeHidden()
  await click('Меню')
  await click('Каталог')
  await expect(page.locator('h1')).toHaveText('Каталог экскурсий')
  await click('Фильтры')
  await page.locator('[name=maxPrice]').fill('1200')
  await page.reload()
  await click('Фильтры · 1')
  await expect(page.locator('[name=maxPrice]')).toHaveValue('1200')
  await click('Сбросить')
  await expect(page.locator('[name=maxPrice]')).toHaveValue('')
  await page.locator('.profile').click()
  const menu = page.locator('#profileLinks')
  await expect(menu).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(menu).toBeHidden()
  await page.locator('.profile').click()
  await page.locator('h1').click()
  await expect(menu).toBeHidden()
  await page.locator('.profile').click()
  await menu.getByText('Личный кабинет').click()
  await expect(menu).toBeHidden()
  await expect(page.locator('#navigation button').filter({ hasText: /Мои договоры|Мои отзывы/ })).toHaveCount(
    0,
  )
  const sections = page.getByRole('navigation', { name: 'Разделы личного кабинета' })
  for (const name of ['Мои договоры', 'Мои отзывы', 'Профиль']) {
    await sections.getByText(name).click()
    await expect(sections.locator('[aria-current=page]')).toHaveText(name)
  }
  await click('Изменить данные')
  const passport = page.locator('dialog [name=passport]')
  await passport.fill('01 23-45 67 89 99')
  await expect(passport).toHaveValue('0123 456789')
  await page.locator('dialog [name="name"]').fill('Петрова Марина')
  await click('Сохранить')
  await expect(page.locator('main .person').filter({ hasText: 'Петрова Марина' })).toBeVisible()
  await page.reload()
  await expect(page.locator('main .person').filter({ hasText: 'Петрова Марина' })).toBeVisible()
  await click('Выйти')
  await expect(page.getByText('Вход в кабинет')).toBeVisible()
})

test('Маски телефона и паспорта при вводе и вставке', async ({ page }) => {
  await page.goto('/')
  const phone = page.locator('[name=phone]')
  await phone.pressSequentially('8')
  await expect(phone).toHaveValue('+7')
  await phone.pressSequentially('9a00123456789')
  await expect(phone).toHaveValue('+7 (900) 123-45-67')
  await phone.press('Backspace')
  await expect(phone).toHaveValue('+7 (900) 123-45-6')
  expect(await phone.evaluate((e) => e.checkValidity())).toBe(false)
  await phone.fill('9001234567')
  await expect(phone).toHaveValue('+7 (900) 123-45-67')
  await phone.evaluate((e) => e.setSelectionRange(9, 9))
  await phone.press('Backspace')
  await expect(phone).toHaveValue('+7 (901) 234-56-7')
  await phone.fill('')
  await phone.pressSequentially('+79001234567')
  await expect(phone).toHaveValue('+7 (900) 123-45-67')
  expect(await phone.evaluate((e) => e.checkValidity())).toBe(true)
  await page.getByRole('button', { name: 'Зарегистрироваться', exact: true }).first().click()
  const series = page.locator('[name=passportSeries]')
  const number = page.locator('[name=passportNumber]')
  await series.pressSequentially('0x1-234')
  await expect(series).toHaveValue('0123')
  await number.fill('00 12а345')
  await expect(number).toHaveValue('001234')
  expect(await number.evaluate((e) => e.checkValidity())).toBe(true)
})
