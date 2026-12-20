import React, { useState } from 'react'
import { api } from './api'
import { Icon } from './ui'
import './contract-paper.css'

export function ContractPaper({ paper }) {
  return (
    <article className="contractPaper" aria-label={paper.title}>
      <div className="paperBrand">
        <strong>БамБам</strong>Экскурсионное бюро
      </div>
      <h2>{paper.title}</h2>
      <p className="paperSubtitle">на оказание экскурсионных услуг</p>
      <p className="paperMeta">{paper.meta}</p>
      {paper.parts.map((part) => (
        <div className="paperPart" key={part.title}>
          <h3>{part.title}</h3>
          {part.lines.map((line, i) => (
            <p key={i}>{line}</p>
          ))}
        </div>
      ))}
      <p className="paperNote">Время указано по Москве (UTC+3).</p>
    </article>
  )
}

function download(file) {
  const url = URL.createObjectURL(file)
  const link = document.createElement('a')
  link.href = url
  link.download = file.name
  document.body.append(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 60000)
}

export function DocumentActions({ contract }) {
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  async function send(share) {
    setBusy(true)
    setMessage('')
    try {
      const pdf = await api('/contracts/' + contract.number + '/pdf')
      if (!(pdf instanceof Blob) || !pdf.type.startsWith('application/pdf'))
        throw Error('Сервер не вернул PDF. Обновите страницу и повторите попытку.')
      const file = new File([pdf], 'Договор-' + contract.number + '-v' + contract.version + '.pdf', {
        type: 'application/pdf',
      })
      if (share && navigator.share && navigator.canShare?.({ files: [file] })) {
        await navigator.share({ files: [file], title: contract.paper.title })
      } else {
        download(file)
        if (share)
          setMessage('Браузер не поддерживает отправку файлов. Прикрепите скачанный PDF к сообщению.')
      }
    } catch (e) {
      if (e.name !== 'AbortError')
        setMessage(
          e instanceof DOMException
            ? 'Отправка недоступна. Скачайте PDF и прикрепите его к сообщению.'
            : e.message,
        )
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="documentActions">
      <button onClick={() => window.print()}>
        <Icon name="print" />
        Печать
      </button>
      <button className="secondary" disabled={busy} onClick={() => send(false)}>
        <Icon name="download" />
        Скачать PDF
      </button>
      <button className="primary" disabled={busy} onClick={() => send(true)}>
        <Icon name="share" />
        Отправить PDF
      </button>
      {(busy || message) && <span role="status">{message || 'Подготовка PDF…'}</span>}
    </div>
  )
}
