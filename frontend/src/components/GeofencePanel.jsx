import { useEffect, useState } from 'react'
import { api } from '../api.js'
import { CATEGORIES, categoryColor, categoryLabel, formatDateTime } from '../constants.js'
import { Badge, Button, Empty, ErrorNote, Field, LoadingRows, Section, inputClass } from './ui.jsx'

/**
 * Turns the coordinates textarea ("latitude, longitude" per line) into points.
 * Returns the valid points and the first problem found, if any.
 */
export function parseCoordinates(text) {
  const points = []
  let error = null
  text.split('\n').forEach((line, index) => {
    if (!line.trim()) return
    const parts = line.split(/[,\s]+/).filter(Boolean).map(Number)
    const [lat, lng] = parts
    if (parts.length !== 2 || parts.some(Number.isNaN)) {
      error ??= `Line ${index + 1}: expected "latitude, longitude"`
    } else if (lat < -90 || lat > 90 || lng < -180 || lng > 180) {
      error ??= `Line ${index + 1}: latitude must be -90 to 90 and longitude -180 to 180`
    } else {
      points.push([lat, lng])
    }
  })
  return { points, error }
}

const emptyForm = { name: '', description: '', category: 'delivery_zone' }

export default function GeofencePanel({ geofences, draftText, onDraftTextChange, drawing, onToggleDrawing, onCreated, onFocus, notify }) {
  const [form, setForm] = useState(emptyForm)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  // The list below is filtered by the server (GET /geofences?category=...).
  const [filter, setFilter] = useState('')
  const [filtered, setFiltered] = useState(null)
  const [listError, setListError] = useState('')

  useEffect(() => {
    if (!filter) return
    let cancelled = false
    api
      .listGeofences(filter)
      .then((data) => !cancelled && (setFiltered(data.geofences), setListError('')))
      .catch((err) => !cancelled && setListError(err.message))
    return () => {
      cancelled = true
    }
    // Re-run when the full list changes so a new geofence shows up here too.
  }, [filter, geofences])

  const { points, error: coordError } = parseCoordinates(draftText)
  const visible = filter ? filtered : geofences

  const removeLastPoint = () => {
    const lines = draftText.split('\n').filter((line) => line.trim())
    onDraftTextChange(lines.slice(0, -1).join('\n'))
  }

  const submit = async (event) => {
    event.preventDefault()
    setError('')
    if (coordError) return setError(coordError)
    if (points.length < 3) return setError('Add at least 3 points — click the map or type coordinates.')

    // The API wants a closed ring; close it for the user.
    const [first, last] = [points[0], points[points.length - 1]]
    const closed = first[0] === last[0] && first[1] === last[1] ? points : [...points, first]

    setSaving(true)
    try {
      const created = await api.createGeofence({ ...form, name: form.name.trim(), coordinates: closed })
      notify({ type: 'success', title: 'Geofence created', message: created.name })
      setForm(emptyForm)
      onCreated()
    } catch (err) {
      setError(err.message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-4">
      <Section title="New geofence">
        <form onSubmit={submit} className="space-y-3">
          <Field label="Name">
            <input className={inputClass} required maxLength={120} value={form.name} placeholder="Downtown Delivery Zone"
              onChange={(e) => setForm({ ...form, name: e.target.value })} />
          </Field>
          <Field label="Description (optional)">
            <input className={inputClass} maxLength={500} value={form.description} placeholder="What is this area for?"
              onChange={(e) => setForm({ ...form, description: e.target.value })} />
          </Field>
          <Field label="Category">
            <select className={inputClass} value={form.category} onChange={(e) => setForm({ ...form, category: e.target.value })}>
              {Object.entries(CATEGORIES).map(([key, { label }]) => (
                <option key={key} value={key}>{label}</option>
              ))}
            </select>
          </Field>

          <div>
            <div className="mb-1 flex items-center justify-between">
              <span className="text-xs font-medium text-slate-600">Boundary · {points.length} point{points.length === 1 ? '' : 's'}</span>
              <div className="flex gap-2">
                <button type="button" className="text-xs text-slate-500 hover:text-slate-800 disabled:opacity-40" disabled={!draftText.trim()} onClick={removeLastPoint}>Undo</button>
                <button type="button" className="text-xs text-slate-500 hover:text-slate-800 disabled:opacity-40" disabled={!draftText.trim()} onClick={() => onDraftTextChange('')}>Clear</button>
              </div>
            </div>
            <Button variant={drawing ? 'primary' : 'secondary'} className="mb-2 w-full" onClick={onToggleDrawing}>
              {drawing ? 'Drawing — click the map to add points (click here to stop)' : 'Draw on map'}
            </Button>
            <textarea
              className={`${inputClass} font-mono text-xs`}
              rows={5}
              spellCheck={false}
              value={draftText}
              onChange={(e) => onDraftTextChange(e.target.value)}
              placeholder={'Or type one "latitude, longitude" per line:\n37.7749, -122.4194\n37.7849, -122.4194\n37.7849, -122.4094'}
            />
            <p className="mt-1 text-xs text-slate-500">The shape is closed automatically when you save.</p>
          </div>

          <ErrorNote>{error || coordError}</ErrorNote>
          <Button type="submit" loading={saving} className="w-full">Create geofence</Button>
        </form>
      </Section>

      <Section
        title={`Geofences (${visible?.length ?? 0})`}
        action={
          <select aria-label="Filter by category" className="rounded-md border border-slate-300 bg-white px-2 py-1 text-xs" value={filter} onChange={(e) => (setFiltered(null), setFilter(e.target.value))}>
            <option value="">All categories</option>
            {Object.entries(CATEGORIES).map(([key, { label }]) => (
              <option key={key} value={key}>{label}</option>
            ))}
          </select>
        }
      >
        <ErrorNote>{listError}</ErrorNote>
        {!visible && !listError && <LoadingRows />}
        {visible?.length === 0 && <Empty>{filter ? 'No geofences in this category.' : 'No geofences yet. Create the first one above.'}</Empty>}
        <ul className="divide-y divide-slate-100">
          {visible?.map((geofence) => (
            <li key={geofence.id}>
              <button type="button" onClick={() => onFocus(geofence)} title="Show on map" className="w-full rounded px-1 py-2.5 text-left hover:bg-slate-50">
                <div className="flex items-center justify-between gap-2">
                  <span className="truncate text-sm font-medium">{geofence.name}</span>
                  <Badge color={categoryColor(geofence.category)}>{categoryLabel(geofence.category)}</Badge>
                </div>
                {geofence.description && <p className="mt-0.5 truncate text-xs text-slate-500">{geofence.description}</p>}
                <p className="mt-0.5 text-xs text-slate-400">
                  {geofence.id} · {geofence.coordinates.length - 1} points · {formatDateTime(geofence.created_at)}
                </p>
              </button>
            </li>
          ))}
        </ul>
      </Section>
    </div>
  )
}
