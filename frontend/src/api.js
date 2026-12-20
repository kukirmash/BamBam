import { QueryClient, useQuery, useMutation } from '@tanstack/react-query'
export const cache = new QueryClient({
  defaultOptions: {
    mutations: { gcTime: 0, networkMode: 'always' },
    queries: { retry: false, staleTime: 15000, gcTime: 300000 },
  },
})
const key = 'bam.session'
let tokens = JSON.parse(sessionStorage.getItem(key)),
  refreshing,
  generation = 0
export function session(pair) {
  tokens = pair
  if (pair) sessionStorage.setItem(key, JSON.stringify(pair))
  else {
    generation++
    refreshing = null
    sessionStorage.removeItem(key)
    cache.clear()
  }
}
export const signedIn = () => !!tokens
async function renew(previous) {
  try {
    const pair = await api('/auth/refresh', 'POST', { refreshToken: previous.refreshToken })
    if (tokens === previous) session(pair)
  } catch (e) {
    if (tokens === previous && e.status === 401) {
      session(null)
      window.dispatchEvent(new Event('expired'))
    }
    throw e
  }
}
export async function api(path, method = 'GET', body, retry = true) {
  const auth = !['/auth/login', '/auth/register', '/auth/refresh'].includes(path)
  const previous = tokens,
    started = generation
  const headers = {}
  if (auth && previous) headers.Authorization = 'Bearer ' + previous.accessToken
  let payload = body
  if (body && !(body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
    payload = JSON.stringify(body)
  }
  let response
  try {
    response = await fetch('/api/v1' + path, {
      method,
      headers,
      body: payload,
      cache: 'no-store',
      signal: AbortSignal.timeout(30000),
    })
  } catch {
    throw Error('Нет ответа сервера. Проверьте соединение и обновите данные.')
  }
  if (auth && started !== generation) throw Error('Сеанс завершён')
  // Одновременные 401 используют одну ротацию пары токенов.
  if (response.status === 401 && auth && previous && retry) {
    if (previous === tokens) {
      refreshing ??= renew(previous).finally(() => {
        refreshing = null
      })
      await refreshing
    }
    if (tokens && generation === started) return api(path, method, body, false)
  }
  if (
    response.ok &&
    ['image/', 'text/csv', 'application/pdf'].some((type) =>
      response.headers.get('content-type')?.startsWith(type),
    )
  )
    return response.blob()
  const data = await response.json().catch(() => null)
  if (response.status === 409 && data?.issues) return data
  if (!response.ok) {
    const ids = [...(data?.tourIds || []), ...(data?.routeIds || [])]
    const message =
      data?.detail || data?.error || 'Ошибка сервера (' + response.status + '). Проверьте запуск API.'
    throw Object.assign(Error(message + (ids.length ? ' Связанных записей: ' + ids.length + '.' : '')), {
      status: response.status,
      relatedIds: ids,
    })
  }
  return data
}
async function pages(path) {
  const rows = []
  for (let page = 1; ; page++) {
    const result = await api(path + (path.includes('?') ? '&' : '?') + 'limit=100&page=' + page)
    const batch = Array.isArray(result) ? result : (result?.items ?? [])
    rows.push(...batch)
    if (batch.length < 100 || rows.length >= result?.total) return rows
  }
}
export function useData(path, list = false, interval = false) {
  const query = useQuery({
    queryKey: [path, list],
    queryFn: () => (list ? pages(path) : api(path)),
    enabled: !!path,
    refetchInterval: interval,
  })
  return { ...query, rows: query.data ?? [] }
}
export const useList = (path, interval) => useData(path, true, interval)
export function useSave(fn, done) {
  return useMutation({
    // Не ставим подписание и оплату в очередь до восстановления сети.
    mutationFn: (...args) => {
      if (!navigator.onLine) throw Error('Нет сети. Проверьте подключение и повторите действие.')
      return fn(...args)
    },
    onSuccess: (data) => {
      cache.invalidateQueries({ predicate: (q) => !q.queryKey[0]?.endsWith('/ticket/qr') })
      done?.(data)
    },
  })
}
