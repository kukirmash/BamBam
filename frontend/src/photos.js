import credits from './credits.json'

// В демонстрационной БД адреса встроенных снимков могут ссылаться на порт другого сервера Vite.
export function localPhoto(src) {
  const match = /^https?:\/\/(?:localhost|127\.0\.0\.1|\[::1\])(?::\d+)?\/photos\/(\d+-\d+)\.webp$/i.exec(src)
  return match && Object.hasOwn(credits, match[1]) ? '/photos/' + match[1] + '.webp' : src
}

export function routePhotos(item) {
  return [...new Set([item?.cover, ...(item?.photos || [])].filter(Boolean).map(localPhoto))]
}
