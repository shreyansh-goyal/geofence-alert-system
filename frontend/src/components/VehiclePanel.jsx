import { useState } from 'react'
import { api } from '../api.js'
import { VEHICLE_TYPES, categoryColor, formatCoord, formatDateTime } from '../constants.js'
import { Badge, Button, Empty, ErrorNote, Field, LoadingRows, Section, inputClass } from './ui.jsx'

const emptyVehicle = { vehicle_number: '', driver_name: '', vehicle_type: 'truck', phone: '' }

function RegisterForm({ onCreated, notify }) {
  const [form, setForm] = useState(emptyVehicle)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })

  const submit = async (event) => {
    event.preventDefault()
    setError('')
    setSaving(true)
    try {
      const created = await api.createVehicle(form)
      notify({ type: 'success', title: 'Vehicle registered', message: created.vehicle_number })
      setForm(emptyVehicle)
      onCreated()
    } catch (err) {
      setError(err.message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <form onSubmit={submit} className="space-y-3">
      <div className="grid grid-cols-2 gap-3">
        <Field label="Vehicle number">
          <input className={inputClass} required value={form.vehicle_number} onChange={set('vehicle_number')} placeholder="KA-01-AB-1234" />
        </Field>
        <Field label="Type">
          <select className={inputClass} value={form.vehicle_type} onChange={set('vehicle_type')}>
            {VEHICLE_TYPES.map((type) => (
              <option key={type} value={type}>{type[0].toUpperCase() + type.slice(1)}</option>
            ))}
          </select>
        </Field>
        <Field label="Driver name">
          <input className={inputClass} required value={form.driver_name} onChange={set('driver_name')} placeholder="John Doe" />
        </Field>
        <Field label="Phone">
          <input className={inputClass} required type="tel" value={form.phone} onChange={set('phone')} placeholder="+1234567890" />
        </Field>
      </div>
      <ErrorNote>{error}</ErrorNote>
      <Button type="submit" loading={saving} className="w-full">Register vehicle</Button>
    </form>
  )
}

/** datetime-local wants "YYYY-MM-DDTHH:mm:ss" in local time. */
const toLocalInput = (date) => new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 19)

function LocationForm({ vehicles, vehicleId, onVehicleChange, picked, onPickedChange, picking, onTogglePicking, onUpdated }) {
  const [useNow, setUseNow] = useState(true)
  const [timestamp, setTimestamp] = useState(() => toLocalInput(new Date()))
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [result, setResult] = useState(null)

  const lat = picked?.lat ?? ''
  const lng = picked?.lng ?? ''
  const setCoord = (key) => (e) => {
    const value = e.target.value === '' ? '' : Number(e.target.value)
    onPickedChange({ lat, lng, [key]: value })
  }

  const submit = async (event) => {
    event.preventDefault()
    setError('')
    setResult(null)
    if (!vehicleId) return setError('Choose a vehicle.')
    if (lat === '' || lng === '') return setError('Set a position — click the map or type coordinates.')
    const when = useNow ? new Date() : new Date(timestamp)
    if (Number.isNaN(when.getTime())) return setError('Enter a valid date and time.')

    setSaving(true)
    try {
      const response = await api.updateLocation({ vehicle_id: vehicleId, latitude: lat, longitude: lng, timestamp: when.toISOString() })
      setResult(response)
      onUpdated(vehicleId)
    } catch (err) {
      setError(err.message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <form onSubmit={submit} className="space-y-3">
      <Field label="Vehicle">
        <select className={inputClass} value={vehicleId} onChange={(e) => (setResult(null), onVehicleChange(e.target.value))}>
          <option value="">Choose a vehicle…</option>
          {vehicles.map((v) => (
            <option key={v.id} value={v.id}>{v.vehicle_number} — {v.driver_name}</option>
          ))}
        </select>
      </Field>

      <Button variant={picking ? 'primary' : 'secondary'} className="w-full" onClick={onTogglePicking}>
        {picking ? 'Click the map to set the position (click here to stop)' : 'Pick position on map'}
      </Button>
      <div className="grid grid-cols-2 gap-3">
        <Field label="Latitude">
          <input className={inputClass} type="number" step="any" min={-90} max={90} value={lat} onChange={setCoord('lat')} placeholder="37.7799" />
        </Field>
        <Field label="Longitude">
          <input className={inputClass} type="number" step="any" min={-180} max={180} value={lng} onChange={setCoord('lng')} placeholder="-122.4144" />
        </Field>
      </div>

      <div>
        <label className="flex items-center gap-2 text-sm text-slate-700">
          <input type="checkbox" checked={useNow} onChange={(e) => setUseNow(e.target.checked)} />
          Use the current time
        </label>
        {!useNow && (
          <input className={`${inputClass} mt-2`} type="datetime-local" step="1" aria-label="Timestamp" value={timestamp} onChange={(e) => setTimestamp(e.target.value)} />
        )}
      </div>

      <ErrorNote>{error}</ErrorNote>
      <Button type="submit" loading={saving} className="w-full">Send location update</Button>

      {result && (
        <div className="rounded-md border border-emerald-200 bg-emerald-50 px-3 py-2 text-sm text-emerald-900">
          <p className="font-medium">Location updated.</p>
          {result.current_geofences.length === 0 ? (
            <p>The vehicle is not inside any geofence.</p>
          ) : (
            <p>Now inside: {result.current_geofences.map((g) => g.geofence_name).join(', ')}</p>
          )}
        </div>
      )}
    </form>
  )
}

export default function VehiclePanel({ vehicles, statuses, loading, picked, onPickedChange, picking, onTogglePicking, onVehicleCreated, onLocationUpdated, onFocus, notify }) {
  const [vehicleId, setVehicleId] = useState('')

  return (
    <div className="space-y-4">
      <Section title="Register vehicle">
        <RegisterForm onCreated={onVehicleCreated} notify={notify} />
      </Section>

      <Section title="Update location">
        <LocationForm
          vehicles={vehicles}
          vehicleId={vehicleId}
          onVehicleChange={setVehicleId}
          picked={picked}
          onPickedChange={onPickedChange}
          picking={picking}
          onTogglePicking={onTogglePicking}
          onUpdated={onLocationUpdated}
        />
      </Section>

      <Section title={`Vehicles (${vehicles.length})`}>
        {loading && <LoadingRows />}
        {!loading && vehicles.length === 0 && <Empty>No vehicles yet. Register the first one above.</Empty>}
        <ul className="divide-y divide-slate-100">
          {vehicles.map((vehicle) => {
            const status = statuses[vehicle.id]
            const location = status?.current_location
            return (
              <li key={vehicle.id} className="py-2.5">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium">{vehicle.vehicle_number}</p>
                    <p className="truncate text-xs text-slate-500">
                      {vehicle.driver_name} · {vehicle.vehicle_type} · {vehicle.phone}
                    </p>
                  </div>
                  <div className="flex flex-none gap-1">
                    <button type="button" className="rounded border border-slate-200 px-2 py-1 text-xs hover:bg-slate-50" onClick={() => setVehicleId(vehicle.id)}>
                      Move
                    </button>
                    <button type="button" className="rounded border border-slate-200 px-2 py-1 text-xs hover:bg-slate-50 disabled:opacity-40" disabled={!location} onClick={() => onFocus(vehicle)}>
                      Locate
                    </button>
                  </div>
                </div>
                <p className="mt-1 text-xs text-slate-500">
                  {!status ? 'Loading position…' : location ? `${formatCoord(location.latitude, location.longitude)} · ${formatDateTime(location.timestamp)}` : 'No position reported yet'}
                </p>
                {status?.current_geofences.length > 0 && (
                  <div className="mt-1.5 flex flex-wrap gap-1">
                    {status.current_geofences.map((g) => (
                      <Badge key={g.geofence_id} color={categoryColor(g.category)}>Inside {g.geofence_name}</Badge>
                    ))}
                  </div>
                )}
              </li>
            )
          })}
        </ul>
      </Section>
    </div>
  )
}
