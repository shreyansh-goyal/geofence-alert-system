import { categoryColor, categoryLabel, formatCoord, formatDateTime } from '../constants.js'
import { Badge, Empty, Section } from './ui.jsx'

const statusText = {
  open: 'Connected — new alerts appear here instantly.',
  connecting: 'Connecting to the live alert stream…',
  closed: 'Disconnected. Trying to reconnect…',
}

export function EventBadge({ type }) {
  return <Badge color={type === 'entry' ? '#dc2626' : '#0369a1'}>{type === 'entry' ? 'Entered' : 'Exited'}</Badge>
}

export default function AlertFeed({ alerts, socketStatus, onFocus }) {
  return (
    <Section title={`Live alerts (${alerts.length})`}>
      <p className="mb-2 text-xs text-slate-500">{statusText[socketStatus]}</p>
      {alerts.length === 0 && <Empty>No alerts yet. Move a vehicle into a restricted zone, or into a geofence that has an alert rule.</Empty>}
      <ul className="divide-y divide-slate-100">
        {alerts.map((alert) => (
          <li key={alert.event_id}>
            <button type="button" title="Show on map" onClick={() => onFocus(alert)} className="w-full rounded px-1 py-2.5 text-left hover:bg-slate-50">
              <div className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-medium">{alert.vehicle.vehicle_number}</span>
                <EventBadge type={alert.event_type} />
              </div>
              <p className="mt-0.5 truncate text-sm text-slate-700">
                {alert.geofence.geofence_name}{' '}
                <Badge color={categoryColor(alert.geofence.category)}>{categoryLabel(alert.geofence.category)}</Badge>
              </p>
              <p className="mt-0.5 text-xs text-slate-500">
                Driver {alert.vehicle.driver_name} · {formatDateTime(alert.timestamp)} · {formatCoord(alert.location.latitude, alert.location.longitude)}
              </p>
            </button>
          </li>
        ))}
      </ul>
    </Section>
  )
}
