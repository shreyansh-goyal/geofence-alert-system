import { useCallback, useEffect, useState } from 'react'
import { api } from '../api.js'
import { formatCoord, formatDateTime } from '../constants.js'
import { EventBadge } from './AlertFeed.jsx'
import { Button, Empty, ErrorNote, Field, LoadingRows, Section, inputClass } from './ui.jsx'

const PAGE_SIZES = [10, 25, 50, 100]
const emptyFilters = { vehicle_id: '', geofence_id: '', start: '', end: '' }

/** datetime-local value (local time) -> ISO 8601 UTC for the API. */
const toIso = (local) => (local ? new Date(local).toISOString() : undefined)

export default function HistoryPanel({ geofences, vehicles, refreshSignal }) {
  const [draft, setDraft] = useState(emptyFilters) // what the form shows
  const [filters, setFilters] = useState(emptyFilters) // what was last applied
  const [pageSize, setPageSize] = useState(25)
  const [page, setPage] = useState(0)

  const [data, setData] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const result = await api.listViolations({
        vehicle_id: filters.vehicle_id,
        geofence_id: filters.geofence_id,
        start_date: toIso(filters.start),
        end_date: toIso(filters.end),
        limit: pageSize,
        offset: page * pageSize,
      })
      setData(result)
      setError('')
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }, [filters, page, pageSize])

  // refreshSignal changes when a live alert arrives, so the table stays current.
  useEffect(() => {
    load()
  }, [load, refreshSignal])

  const apply = (event) => {
    event.preventDefault()
    if (draft.start && draft.end && new Date(draft.end) < new Date(draft.start)) {
      return setError('The end date must not be before the start date.')
    }
    setPage(0)
    setFilters(draft)
  }

  const reset = () => {
    setDraft(emptyFilters)
    setFilters(emptyFilters)
    setPage(0)
  }

  const total = data?.total_count ?? 0
  const pageCount = Math.max(1, Math.ceil(total / pageSize))
  const first = total === 0 ? 0 : page * pageSize + 1
  const last = Math.min(total, (page + 1) * pageSize)

  return (
    <div className="space-y-4">
      <Section title="Filter history">
        <form onSubmit={apply} className="space-y-3">
          <div className="grid grid-cols-2 gap-3">
            <Field label="Vehicle">
              <select className={inputClass} value={draft.vehicle_id} onChange={(e) => setDraft({ ...draft, vehicle_id: e.target.value })}>
                <option value="">All vehicles</option>
                {vehicles.map((v) => (
                  <option key={v.id} value={v.id}>{v.vehicle_number}</option>
                ))}
              </select>
            </Field>
            <Field label="Geofence">
              <select className={inputClass} value={draft.geofence_id} onChange={(e) => setDraft({ ...draft, geofence_id: e.target.value })}>
                <option value="">All geofences</option>
                {geofences.map((g) => (
                  <option key={g.id} value={g.id}>{g.name}</option>
                ))}
              </select>
            </Field>
            <Field label="From">
              <input className={inputClass} type="datetime-local" value={draft.start} onChange={(e) => setDraft({ ...draft, start: e.target.value })} />
            </Field>
            <Field label="To">
              <input className={inputClass} type="datetime-local" value={draft.end} onChange={(e) => setDraft({ ...draft, end: e.target.value })} />
            </Field>
          </div>
          <div className="flex gap-2">
            <Button type="submit" className="flex-1">Apply filters</Button>
            <Button variant="secondary" onClick={reset}>Reset</Button>
          </div>
        </form>
      </Section>

      <Section
        title={`Entry and exit events (${total})`}
        action={<Button variant="secondary" className="px-2 py-1 text-xs" loading={loading && !!data} onClick={load}>Refresh</Button>}
      >
        <ErrorNote>{error}</ErrorNote>
        {!data && loading && <LoadingRows />}
        {data && total === 0 && <Empty>No events match these filters.</Empty>}

        <ul className={`divide-y divide-slate-100 ${loading ? 'opacity-60' : ''}`}>
          {data?.violations.map((v) => (
            <li key={v.id} className="py-2.5">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-medium">{v.vehicle_number}</span>
                <EventBadge type={v.event_type} />
              </div>
              <p className="truncate text-sm text-slate-700">{v.geofence_name}</p>
              <p className="text-xs text-slate-500">
                {formatDateTime(v.timestamp)} · {formatCoord(v.latitude, v.longitude)}
              </p>
            </li>
          ))}
        </ul>

        {total > 0 && (
          <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3 text-xs text-slate-600">
            <span>
              {first}–{last} of {total}
            </span>
            <div className="flex items-center gap-2">
              <select aria-label="Rows per page" className="rounded-md border border-slate-300 bg-white px-2 py-1" value={pageSize} onChange={(e) => (setPage(0), setPageSize(Number(e.target.value)))}>
                {PAGE_SIZES.map((size) => (
                  <option key={size} value={size}>{size} per page</option>
                ))}
              </select>
              <Button variant="secondary" className="px-2 py-1 text-xs" disabled={page === 0 || loading} onClick={() => setPage(page - 1)}>Previous</Button>
              <span>
                {page + 1} / {pageCount}
              </span>
              <Button variant="secondary" className="px-2 py-1 text-xs" disabled={page + 1 >= pageCount || loading} onClick={() => setPage(page + 1)}>Next</Button>
            </div>
          </div>
        )}
      </Section>
    </div>
  )
}
