const masks = {
  phone: '+7 (000) 000-00-00',
  passportSeries: '0000',
  passportNumber: '000000',
  passport: '0000 000000',
}

function format(mask, digits) {
  let result = ''
  let i = 0
  for (const char of mask) {
    if (i === digits.length) break
    result += char === '0' ? digits[i++] : char
  }
  return result
}

function applyMask(field, { inputType, data }) {
  const { name, value, selectionStart } = field
  const phone = name === 'phone'
  const mask = masks[name]
  let digits = value.replace(/\D/g, '')
  let cursor = value.slice(0, selectionStart).replace(/\D/g, '').length
  // Вставленный целиком номер заменяет уже набранный префикс.
  const inserted = data?.replace(/\D/g, '') || ''
  if (phone && /^[78]\d{10}$/.test(inserted)) {
    digits = inserted
    cursor = digits.length
  }
  const national = phone && digits.length === 10 && !value.startsWith('+') && inserted.length === 10
  if (phone && !national && /^[78]/.test(digits)) {
    digits = digits.slice(1)
    cursor--
  }
  // При удалении разделителя убираем соседнюю цифру, чтобы курсор не застревал.
  if (inputType?.startsWith('delete') && digits && value.length < format(mask, digits).length) {
    if (inputType === 'deleteContentBackward' && cursor > 0) cursor--
    if (cursor >= 0) digits = digits.slice(0, cursor) + digits.slice(cursor + 1)
  }
  const prefix = phone && /\d/.test(value) ? '+7' : ''
  const next = format(mask, digits) || prefix
  if (value === next) return
  field.value = next
  const pos = cursor > 0 ? format(mask, digits.slice(0, cursor)).length : prefix.length
  field.setSelectionRange(pos, pos)
}

export function maskProps(name, value) {
  if (!Object.hasOwn(masks, name)) return {}
  const phone = name === 'phone'
  const mask = masks[name]
  return {
    type: phone ? 'tel' : 'text',
    inputMode: phone ? 'tel' : 'numeric',
    placeholder: mask,
    defaultValue: format(mask, (value || '').replace(/\D/g, '').slice(phone ? 1 : 0)),
    pattern: phone ? String.raw`\+7 \([0-9]{3}\) [0-9]{3}-[0-9]{2}-[0-9]{2}` : mask.replaceAll('0', '[0-9]'),
    onBeforeInput(e) {
      const field = e.currentTarget
      if (e.data?.length !== 1) return
      if (
        !/^[0-9]$/.test(e.data) ||
        (field.selectionStart === field.selectionEnd && field.value.length === mask.length)
      ) {
        e.preventDefault()
      }
    },
    onInput(e) {
      const field = e.currentTarget
      applyMask(field, e.nativeEvent)
      if (name === 'passportSeries' || name === 'passportNumber') {
        const { passportSeries, passportNumber } = field.form.elements
        const incomplete = Boolean(passportSeries.value) !== Boolean(passportNumber.value)
        for (const part of [passportSeries, passportNumber]) {
          part.setCustomValidity(incomplete && !part.value ? 'Введите серию и номер паспорта.' : '')
        }
      }
    },
  }
}
