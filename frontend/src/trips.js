import { useData, useList } from './api'
import { useApp, fullName } from './ui'
const byId = (rows) => new Map(rows.map((x) => [x.id, x]))
export const assignment = (t) => ({ ...t, id: t.tourId })
export function useTrips({ catalog = false, id, skip = false } = {}) {
  const { admin, user } = useApp(),
    client = user.role === 'CLIENT'
  const path = admin ? '/tours' : client ? '/departures' : '/assignments'
  const q = useData(skip ? null : id ? path + '/' + encodeURIComponent(id) : path, !id, 30000)
  const source = id ? (q.data ? [q.data] : []) : q.rows
  const offers = useList(client && catalog ? '/catalog' : null, 30000)
  const routes = useList(admin ? '/routes' : null),
    staff = useList(admin ? '/staff' : null),
    points = useList(admin ? '/points' : null),
    buses = useList(admin ? '/buses' : null)
  const directory = byId(routes.rows),
    people = byId(staff.rows),
    stops = byId(points.rows),
    fleet = byId(buses.rows)
  const name = (id) => (people.has(id) ? fullName(people.get(id)) : '')
  const rows = admin
    ? source.map((t) => {
        const r = directory.get(t.routeId)
        return {
          ...t,
          route: r?.name || 'Архивный маршрут',
          format: r?.format,
          description: r?.description,
          cover: r?.cover,
          photos: r?.photos,
          guide: name(t.guideId),
          driver: name(t.driverId),
          plate: fleet.get(t.busId)?.plate,
          meetingPoint: stops.get(t.meetingPointId)?.name,
          stops: r?.points?.map((p) => stops.get(p.pointId)).filter(Boolean),
        }
      })
    : client
      ? [...source, ...offers.rows]
      : source.map(assignment)
  const queries = [q, offers, routes, staff, points, buses]
  return {
    rows,
    lookup: byId(rows),
    routes: routes.rows,
    staff: staff.rows,
    buses: buses.rows,
    state: queries.find((x) => x.error || x.isLoading) || q,
  }
}
