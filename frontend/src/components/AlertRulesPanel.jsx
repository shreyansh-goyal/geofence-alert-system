import { useCallback, useEffect, useState } from 'react'
import { api } from '../api.js'
import { EVENT_TYPES, formatDateTime } from '../constants.js'
import { Badge, Button, Empty, ErrorNote, Field, LoadingRows, Section, inputClass } from './ui.jsx'

export default function AlertRulesPanel({ geofences, vehicles, notify }) {
  const [form, setForm] = useState({ geofence_id: '', vehicle_id: '', event_type: 'entry' })
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  const [rules, setRules] = useState(null)
  const [listError, setListError] = useState('')
  const [deletingId, setDeletingId] = useState(null)

  const loadRules = useCallback(async () => {
    try {
      const data = await api.listAlertRules()
      setRules(data.alerts)
      setListError('')
    } catch (err) {
      setListError(err.message)
    }
  }, [])

  useEffect(() => {
    loadRules()
  }, [loadRules])

  const submit = async (event) => {
    event.preventDefault()
    setError('')
    if (!form.geofence_id) return setError('Choose a geofence.')

    setSaving(true)
    try {
      // Leaving vehicle_id out makes the rule apply to all vehicles.
      const body = { geofence_id: form.geofence_id, event_type: form.event_type }
      if (form.vehicle_id) body.vehicle_id = form.vehicle_id
      await api.configureAlert(body)
      notify({ type: 'success', title: 'Alert rule saved' })
      await loadRules()
    } catch (err) {
      setError(err.message)
    } finally {
      setSaving(false)
    }
  }

  const remove = async (rule) => {
    setDeletingId(rule.alert_id)
    try {
      await api.deleteAlertRule(rule.alert_id)
      setRules((current) => current.filter((r) => r.alert_id !== rule.alert_id))
      notify({ type: 'success', title: 'Alert rule removed' })
    } catch (err) {
      notify({ type: 'error', title: 'Could not remove the rule', message: err.message })
    } finally {
      setDeletingId(null)
    }
  }

  return (
    <div className="space-y-4">
      <Section title="New alert rule">
        <form onSubmit={submit} className="space-y-3">
          <Field label="Geofence">
            <select className={inputClass} value={form.geofence_id} onChange={(e) => setForm({ ...form, geofence_id: e.target.value })}>
              <option value="">Choose a geofence…</option>
              {geofences.map((g) => (
                <option key={g.id} value={g.id}>{g.name}</option>
              ))}
            </select>
          </Field>
          <Field label="Vehicle">
            <select className={inputClass} value={form.vehicle_id} onChange={(e) => setForm({ ...form, vehicle_id: e.target.value })}>
              <option value="">All vehicles</option>
              {vehicles.map((v) => (
                <option key={v.id} value={v.id}>{v.vehicle_number} — {v.driver_name}</option>
              ))}
            </select>
          </Field>
          <Field label="Alert on">
            <select className={inputClass} value={form.event_type} onChange={(e) => setForm({ ...form, event_type: e.target.value })}>
              {Object.entries(EVENT_TYPES).map(([key, label]) => (
                <option key={key} value={key}>{label}</option>
              ))}
            </select>
          </Field>
          <ErrorNote>{error}</ErrorNote>
          <Button type="submit" loading={saving} className="w-full">Save alert rule</Button>
        </form>
        <p className="mt-3 text-xs text-slate-500">
          Entering a restricted zone always raises an alert, even without a rule.
        </p>
      </Section>

      <Section title={`Alert rules (${rules?.length ?? 0})`}>
        <ErrorNote>{listError}</ErrorNote>
        {!rules && !listError && <LoadingRows />}
        {rules?.length === 0 && <Empty>No alert rules yet.</Empty>}
        <ul className="divide-y divide-slate-100">
          {rules?.map((rule) => (
            <li key={rule.alert_id} className="flex items-center justify-between gap-2 py-2.5">
              <div className="min-w-0">
                <p className="truncate text-sm font-medium">{rule.geofence_name}</p>
                <p className="truncate text-xs text-slate-500">
                  {rule.vehicle_number ?? 'All vehicles'} · {formatDateTime(rule.created_at)}
                </p>
              </div>
              <div className="flex flex-none items-center gap-2">
                <Badge color="#4f46e5">{EVENT_TYPES[rule.event_type] ?? rule.event_type}</Badge>
                <Button variant="danger" className="px-2 py-1 text-xs" loading={deletingId === rule.alert_id} onClick={() => remove(rule)}>
                  Remove
                </Button>
              </div>
            </li>
          ))}
        </ul>
      </Section>
    </div>
  )
}
