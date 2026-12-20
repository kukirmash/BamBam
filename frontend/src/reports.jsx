import React, { useState } from 'react'
import { api, useList, useData } from './api'
import { Table } from './account'
import { Field, State, Title, Icon, Metrics, clean, date, money, stamp, useApp } from './ui'
const codes = {
  'RPT-06': 'Сводный отчёт',
  'RPT-02': 'Движение денежных средств',
  'RPT-03': 'Продажи и посещаемость',
  'RPT-04': 'Загрузка ресурсов',
  'RPT-05': 'Оценки и отзывы',
}
export function Reports() {
  const from = date(Date.now() - 7 * 86400000),
    to = date(Date.now()),
    defaultPath = '/reports/RPT-06?' + new URLSearchParams({ from, to })
  const { go } = useApp(),
    [path, set] = useState(defaultPath),
    [code, select] = useState('RPT-06'),
    routes = useList('/routes'),
    q = useData(path),
    doc = q.data
  function submit(e) {
    e.preventDefault()
    const form = new FormData(e.target),
      params = clean(Object.fromEntries(form))
    if (params.sections) params.sections = form.getAll('sections').join(',')
    if (code === 'RPT-06' && !params.sections) {
      alert('Выберите хотя бы один раздел отчёта.')
      return
    }
    const target = '/reports/' + code + '?' + new URLSearchParams(params)
    if (target === path) q.refetch()
    else set(target)
  }
  async function download(format) {
    try {
      const blob = await api(path + '&format=' + format)
      if (!(blob instanceof Blob)) {
        q.refetch()
        return
      }
      const a = document.createElement('a')
      a.href = URL.createObjectURL(blob)
      a.download = doc.code + '.' + format
      a.click()
      setTimeout(() => URL.revokeObjectURL(a.href), 30000)
    } catch (e) {
      alert(e.message)
    }
  }
  return (
    <>
      <Title
        action={doc && !doc.issues?.length && <button onClick={() => window.print()}>Печать / PDF</button>}
      >
        {doc?.issues?.length ? 'Сверка операций' : 'Отчёты'}
      </Title>
      <form
        onSubmit={submit}
        onReset={() => {
          set(defaultPath)
          select('RPT-06')
        }}
      >
        <div className="period">
          <Field label="Начало периода" type="date" name="from" value={from} />
          <Field label="Конец периода" type="date" name="to" value={to} />
          <Field label="Маршрут" optional name="routeId">
            <option value="">Все маршруты</option>
            {routes.rows.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </Field>
          <button type="reset" data-action="periodReset" aria-label="Сбросить период и маршрут">
            <Icon name="reset" />
          </button>
          <button className="primary">Рассчитать</button>
        </div>
        {code === 'RPT-06' && (
          <fieldset className="indicators">
            <legend>Показатели</legend>
            {Object.keys(codes)
              .slice(1)
              .map((c, i) => (
                <label key={c}>
                  <input type="checkbox" name="sections" value={c} defaultChecked />
                  {['Движение средств', 'Посещаемость', 'Загрузка', 'Отзывы'][i]}
                </label>
              ))}
          </fieldset>
        )}
        <details>
          <summary>Вид отчёта · {codes[code]}</summary>
          <select aria-label="Вид отчёта" value={code} onChange={(e) => select(e.target.value)}>
            {Object.entries(codes).map(([v, n]) => (
              <option key={v} value={v}>
                {v} · {n}
              </option>
            ))}
          </select>
        </details>
      </form>
      <State q={q} />
      {doc && (
        <>
          <h2>
            {doc.code === 'RPT-06' ? 'БамБам · Сводный отчёт о работе экскурсионного бюро' : codes[doc.code]}
          </h2>
          <p>
            {doc.from} — {doc.to} · {doc.route || 'Все маршруты'} · Сформирован {stamp(doc.generatedAt)}
          </p>
          {doc.issues?.length ? (
            <>
              <h3>Требуется сверка</h3>
              {doc.issues.map((i) => (
                <div className="row" key={i.requestId}>
                  <button onClick={() => go('contracts', { number: i.contractNumber })}>
                    № {i.contractNumber}
                  </button>
                  {i.reason} · {i.requestId}
                </div>
              ))}
            </>
          ) : (
            <div className="row">
              <button onClick={() => download('pdf')}>Сохранить PDF</button>
              <button onClick={() => download('csv')}>Скачать CSV</button>
            </div>
          )}
          <Results tables={doc.tables || []} />
        </>
      )}
    </>
  )
}
function Results({ tables }) {
  const cash = tables.find((t) => t.title === 'Итоги расчётов')?.rows?.[0]
  const visits = tables.find((t) => t.title === 'Итоги прошедшей регистрации')
  const sum = (col) => visits.rows?.reduce((s, row) => s + Number(row[col]), 0) || 0
  const pct = (n, d) =>
    d ? ((n / d) * 100).toLocaleString('ru', { maximumFractionDigits: 1 }) + ' %' : 'Нет данных'
  const summary = []
  if (cash) summary.push(['Чистые поступления', money(cash[2])])
  if (visits)
    summary.push(
      ['Продано на старте', sum(2)],
      ['Заполняемость', pct(sum(2), sum(1))],
      ['Явка', pct(sum(3), sum(2))],
    )
  return (
    <>
      {!!summary.length && <Metrics items={summary} />}
      {tables.map((t, i) => (
        <Table key={i} name={t.title} labels={t.columns} rows={t.rows || []} />
      ))}
    </>
  )
}
