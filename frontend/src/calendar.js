// iCalendar, RFC 5545. Переносы считаются в байтах UTF-8.
function fold(line) {
  const encoder = new TextEncoder()
  let result = '',
    size = 0
  for (const char of line) {
    const bytes = encoder.encode(char).length
    if (size + bytes > 75) {
      result += '\r\n '
      size = 1
    }
    result += char
    size += bytes
  }
  return result
}
const escapeText = (s) =>
  String(s ?? '')
    .replace(/[\\,;]/g, '\\$&')
    .replace(/\r\n?|\n/g, '\\n')
const utc = (value) => new Date(value).toISOString().replace(/[-:]|\.\d{3}/g, '')
export function calendarEvent(t) {
  return [
    'BEGIN:VCALENDAR',
    'VERSION:2.0',
    'PRODID:-//BamBam//Tours//RU',
    'BEGIN:VEVENT',
    'UID:' + t.id + '@bambam',
    'DTSTAMP:' + utc(Date.now()),
    'DTSTART:' + utc(t.startsAt),
    'DTEND:' + utc(t.endsAt),
    'SUMMARY:' + escapeText(t.route),
    'LOCATION:' + escapeText(t.meetingPoint),
    'END:VEVENT',
    'END:VCALENDAR',
    '',
  ]
    .map(fold)
    .join('\r\n')
}
