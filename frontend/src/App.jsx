import { useCallback, useEffect, useMemo, useState } from 'react'
import { api } from './api.js'
import { CATEGORIES, categoryLabel } from './constants.js'
import { useAlertSocket } from './hooks/useAlertSocket.js'
import AlertFeed from './components/AlertFeed.jsx'
import AlertRulesPanel from './components/AlertRulesPanel.jsx'
import GeofencePanel, { parseCoordinates } from './components/GeofencePanel.jsx'
import HistoryPanel from './components/HistoryPanel.jsx'
import MapView from './components/MapView.jsx'
import VehiclePanel from './components/VehiclePanel.jsx'
import { Toasts, useToasts } from './components/Toasts.jsx'
import { Button, ErrorNote, Spinner } from './components/ui.jsx'

const TABS = [
  { id: 'geofences', label: 'Geofences' },
  { id: 'vehicles', label: 'Vehicles' },
  { id: 'rules', label: 'Alert rules' },
  { id: 'alerts', label: 'Live alerts' },
  { id: 'history', label: 'History' },
]

const MAX_FEED_ALERTS = 200

const socketPill = {
  open: { text: 'Live', dot: 'bg-emerald-500', box: 'bg-emerald-50 text-emerald-700' },
  connecting: { text: 'Connecting', dot: 'bg-amber-500 animate-pulse', box: 'bg-amber-50 text-amber-700' },
  closed: { text: 'Offline', dot: 'bg-red-500', box: 'bg-red-50 text-red-700' },
}

export default function App() {
  const [tab, setTab] = useState('geofences')
  const { toasts, pushToast, dismissToast } = useToasts()

  // Server data shared by the map and the panels.
  const [geofences, setGeofences] = useState([])
  const [vehicles, setVehicles] = useState([])
  const [statuses, setStatuses] = useState({}) // vehicle id -> location + geofences
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')

  // Map interaction: 'draw' adds geofence points, 'pick' sets a vehicle position.
  const [mapMode, setMapMode] = useState(null)
  const [draftText, setDraftText] = useState('')
  const [picked, setPicked] = useState(null)
  const [focus, setFocus] = useState(null)

  const [alerts, setAlerts] = useState([])
  const [unread, setUnread] = useState(0)
  const [historySignal, setHistorySignal] = useState(0)

  const refreshStatus = useCallback(async (vehicleId) => {
    try {
      const status = await api.getVehicleStatus(vehicleId)
      setStatuses((current) => ({ ...current, [vehicleId]: status }))
    } catch {
      // A missing status only hides the marker; the next refresh retries.
    }
  }, [])

  const refreshGeofences = useCallback(async () => {
    const data = await api.listGeofences()
    setGeofences(data.geofences)
  }, [])

  const refreshVehicles = useCallback(async () => {
    const data = await api.listVehicles()
    setVehicles(data.vehicles)
    await Promise.all(data.vehicles.map((vehicle) => refreshStatus(vehicle.id)))
  }, [refreshStatus])

  const loadEverything = useCallback(async () => {
    setLoading(true)
    setLoadError('')
    try {
      const [, , history] = await Promise.all([refreshGeofences(), refreshVehicles(), api.listAlertHistory(50)])
      // Keep any alerts that arrived over the socket while this was loading.
      setAlerts((live) => {
        const seen = new Set(live.map((a) => a.event_id))
        return [...live, ...history.alerts.filter((a) => !seen.has(a.event_id))]
      })
    } catch (err) {
      setLoadError(err.message)
    } finally {
      setLoading(false)
    }
  }, [refreshGeofences, refreshVehicles])

  useEffect(() => {
    loadEverything()
  }, [loadEverything])

  const handleAlert = useCallback(
    (alert) => {
      setAlerts((current) => (current.some((a) => a.event_id === alert.event_id) ? current : [alert, ...current].slice(0, MAX_FEED_ALERTS)))
      setUnread((count) => count + 1)
      setHistorySignal((n) => n + 1)
      refreshStatus(alert.vehicle.vehicle_id)
      pushToast({
        type: 'alert',
        title: `${alert.vehicle.vehicle_number} ${alert.event_type === 'entry' ? 'entered' : 'left'} ${alert.geofence.geofence_name}`,
        message: `${categoryLabel(alert.geofence.category)} · driver ${alert.vehicle.driver_name} · ${new Date(alert.timestamp).toLocaleTimeString()}`,
      })
    },
    [pushToast, refreshStatus],
  )
  const socketStatus = useAlertSocket(handleAlert)

  const draftPoints = useMemo(() => parseCoordinates(draftText).points, [draftText])

  const handleMapClick = useCallback(
    ({ lat, lng }) => {
      const point = { lat: Number(lat.toFixed(6)), lng: Number(lng.toFixed(6)) }
      if (mapMode === 'draw') {
        setDraftText((text) => (text.trim() ? `${text.trimEnd()}\n` : '') + `${point.lat}, ${point.lng}`)
      } else if (mapMode === 'pick') {
        setPicked(point)
      }
    },
    [mapMode],
  )

  const selectTab = (id) => {
    setTab(id)
    setMapMode(null)
    if (id === 'alerts') setUnread(0)
  }

  const toggleMode = (mode) => setMapMode((current) => (current === mode ? null : mode))

  const pill = socketPill[socketStatus]
  const hasPickedPoint = tab === 'vehicles' && picked && picked.lat !== '' && picked.lng !== ''

  return (
    <div className="flex h-full flex-col">
      <header className="flex flex-none items-center justify-between gap-3 border-b border-slate-200 bg-white px-4 py-2.5">
        <div className="min-w-0">
          <h1 className="truncate text-base font-semibold">Geofence Tracker</h1>
          <p className="hidden truncate text-xs text-slate-500 sm:block">Draw zones, track vehicles and get alerted the moment one crosses a boundary.</p>
        </div>
        <div className="flex flex-none items-center gap-3">
          {loading && <Spinner className="h-4 w-4 text-slate-400" />}
          <span className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium ${pill.box}`} title="Real-time alert connection">
            <span className={`h-2 w-2 rounded-full ${pill.dot}`} />
            {pill.text}
          </span>
        </div>
      </header>

      {loadError && (
        <div className="flex flex-none items-center gap-3 border-b border-red-200 bg-red-50 px-4 py-2">
          <div className="flex-1"><ErrorNote>{loadError}</ErrorNote></div>
          <Button variant="secondary" onClick={loadEverything} loading={loading}>Retry</Button>
        </div>
      )}

      <main className="flex min-h-0 flex-1 flex-col lg:flex-row">
        <div className="relative h-[42vh] flex-none lg:h-auto lg:flex-1">
          <MapView
            geofences={geofences}
            vehicles={vehicles}
            statuses={statuses}
            mode={mapMode}
            draftPoints={tab === 'geofences' ? draftPoints : []}
            pickedPoint={hasPickedPoint ? picked : null}
            focus={focus}
            onMapClick={handleMapClick}
          />

          {mapMode && (
            <div className="pointer-events-none absolute left-1/2 top-3 z-10 -translate-x-1/2 rounded-full bg-slate-900/90 px-4 py-1.5 text-xs font-medium text-white shadow">
              {mapMode === 'draw' ? 'Click the map to add boundary points' : 'Click the map to set the vehicle position'}
            </div>
          )}

          <div className="absolute bottom-6 left-3 z-10 rounded-md bg-white/95 px-3 py-2 text-xs shadow">
            {Object.entries(CATEGORIES).map(([key, { label, color }]) => (
              <div key={key} className="flex items-center gap-2 py-0.5">
                <span className="h-2.5 w-2.5 rounded-sm" style={{ backgroundColor: color }} />
                {label}
              </div>
            ))}
          </div>
        </div>

        <aside className="flex min-h-0 flex-1 flex-col border-t border-slate-200 bg-slate-50 lg:w-[440px] lg:flex-none lg:border-l lg:border-t-0">
          <nav className="flex flex-none overflow-x-auto border-b border-slate-200 bg-white" aria-label="Sections">
            {TABS.map(({ id, label }) => (
              <button
                key={id}
                type="button"
                onClick={() => selectTab(id)}
                aria-current={tab === id ? 'page' : undefined}
                className={`relative flex-1 whitespace-nowrap border-b-2 px-3 py-2.5 text-sm font-medium transition-colors ${
                  tab === id ? 'border-indigo-600 text-indigo-700' : 'border-transparent text-slate-500 hover:text-slate-800'
                }`}
              >
                {label}
                {id === 'alerts' && unread > 0 && tab !== 'alerts' && (
                  <span className="ml-1.5 rounded-full bg-red-600 px-1.5 py-0.5 text-[10px] font-semibold text-white">{unread > 99 ? '99+' : unread}</span>
                )}
              </button>
            ))}
          </nav>

          {/* key={tab}: each tab starts scrolled to the top. */}
          <div key={tab} className="min-h-0 flex-1 overflow-y-auto p-3">
            {tab === 'geofences' && (
              <GeofencePanel
                geofences={geofences}
                draftText={draftText}
                onDraftTextChange={setDraftText}
                drawing={mapMode === 'draw'}
                onToggleDrawing={() => toggleMode('draw')}
                onCreated={() => {
                  setDraftText('')
                  setMapMode(null)
                  refreshGeofences().catch((err) => pushToast({ type: 'error', title: 'Could not reload geofences', message: err.message }))
                }}
                onFocus={(geofence) => setFocus({ bounds: geofence.coordinates })}
                notify={pushToast}
              />
            )}
            {tab === 'vehicles' && (
              <VehiclePanel
                vehicles={vehicles}
                statuses={statuses}
                loading={loading && vehicles.length === 0}
                picked={picked}
                onPickedChange={setPicked}
                picking={mapMode === 'pick'}
                onTogglePicking={() => toggleMode('pick')}
                onVehicleCreated={() => refreshVehicles().catch((err) => pushToast({ type: 'error', title: 'Could not reload vehicles', message: err.message }))}
                onLocationUpdated={(vehicleId) => {
                  refreshStatus(vehicleId)
                  setHistorySignal((n) => n + 1)
                }}
                onFocus={(vehicle) => {
                  const location = statuses[vehicle.id]?.current_location
                  if (location) setFocus({ point: [location.latitude, location.longitude] })
                }}
                notify={pushToast}
              />
            )}
            {tab === 'rules' && <AlertRulesPanel geofences={geofences} vehicles={vehicles} notify={pushToast} />}
            {tab === 'alerts' && (
              <AlertFeed alerts={alerts} socketStatus={socketStatus} onFocus={(alert) => setFocus({ point: [alert.location.latitude, alert.location.longitude] })} />
            )}
            {tab === 'history' && <HistoryPanel geofences={geofences} vehicles={vehicles} refreshSignal={historySignal} />}
          </div>
        </aside>
      </main>

      <Toasts toasts={toasts} onDismiss={dismissToast} />
    </div>
  )
}
