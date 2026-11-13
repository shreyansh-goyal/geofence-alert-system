import { useEffect, useMemo, useRef } from 'react'
import L from 'leaflet'
import { CircleMarker, MapContainer, Marker, Polygon, Polyline, Popup, TileLayer, Tooltip, useMap, useMapEvents } from 'react-leaflet'
import { DEFAULT_CENTER, DEFAULT_ZOOM, categoryColor, categoryLabel, formatCoord, formatDateTime } from '../constants.js'

// divIcon takes raw HTML, so user-entered vehicle numbers must be escaped.
const escapeHtml = (text) =>
  String(text).replace(/[&<>"']/g, (ch) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[ch])

function vehicleIcon(label, alerting) {
  return L.divIcon({
    className: '',
    html: `<div class="vehicle-marker${alerting ? ' alerting' : ''}"><span class="dot"></span><span class="label">${escapeHtml(label)}</span></div>`,
    iconSize: [16, 16],
    iconAnchor: [8, 8],
  })
}

function ClickHandler({ onClick }) {
  useMapEvents({ click: (event) => onClick?.({ lat: event.latlng.lat, lng: event.latlng.lng }) })
  return null
}

/** Fits the map to the geofences the first time some are loaded. */
function FitToGeofences({ geofences }) {
  const map = useMap()
  const done = useRef(false)
  useEffect(() => {
    if (done.current || geofences.length === 0) return
    done.current = true
    map.fitBounds(L.latLngBounds(geofences.flatMap((g) => g.coordinates)), { padding: [40, 40], maxZoom: 15 })
  }, [geofences, map])
  return null
}

/** Moves the map when the user picks something from a list. */
function FocusOn({ focus }) {
  const map = useMap()
  useEffect(() => {
    if (!focus) return
    if (focus.bounds) map.flyToBounds(focus.bounds, { padding: [60, 60], maxZoom: 16, duration: 0.6 })
    else if (focus.point) map.flyTo(focus.point, Math.max(map.getZoom(), 15), { duration: 0.6 })
  }, [focus, map])
  return null
}

/** Leaflet measures its container once; re-measure when the layout changes. */
function ResizeWatcher() {
  const map = useMap()
  useEffect(() => {
    const observer = new ResizeObserver(() => map.invalidateSize())
    observer.observe(map.getContainer())
    return () => observer.disconnect()
  }, [map])
  return null
}

function VehicleMarker({ vehicle, status }) {
  const location = status.current_location
  const inRestricted = status.current_geofences.some((g) => g.category === 'restricted_zone')
  const icon = useMemo(() => vehicleIcon(vehicle.vehicle_number, inRestricted), [vehicle.vehicle_number, inRestricted])

  return (
    <Marker position={[location.latitude, location.longitude]} icon={icon} zIndexOffset={500}>
      <Popup>
        <strong>{vehicle.vehicle_number}</strong> · {vehicle.vehicle_type}
        <br />
        Driver: {vehicle.driver_name}
        <br />
        {formatCoord(location.latitude, location.longitude)}
        <br />
        {formatDateTime(location.timestamp)}
        <br />
        {status.current_geofences.length > 0
          ? `Inside: ${status.current_geofences.map((g) => g.geofence_name).join(', ')}`
          : 'Not inside any geofence'}
      </Popup>
    </Marker>
  )
}

export default function MapView({ geofences, vehicles, statuses, mode, draftPoints, pickedPoint, focus, onMapClick }) {
  return (
    <div className={`h-full w-full ${mode ? 'map-picking' : ''}`}>
      <MapContainer center={DEFAULT_CENTER} zoom={DEFAULT_ZOOM} scrollWheelZoom>
        <TileLayer
          attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors'
          url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
        />
        <ClickHandler onClick={onMapClick} />
        <FitToGeofences geofences={geofences} />
        <FocusOn focus={focus} />
        <ResizeWatcher />

        {geofences.map((geofence) => {
          const color = categoryColor(geofence.category)
          return (
            <Polygon
              key={geofence.id}
              positions={geofence.coordinates}
              // While drawing or picking, clicks must reach the map itself.
              interactive={!mode}
              pathOptions={{ color, weight: 2, fillColor: color, fillOpacity: 0.15 }}
            >
              <Tooltip sticky>
                <strong>{geofence.name}</strong>
                <br />
                {categoryLabel(geofence.category)}
              </Tooltip>
            </Polygon>
          )
        })}

        {vehicles.map((vehicle) => {
          const status = statuses[vehicle.id]
          return status?.current_location ? <VehicleMarker key={vehicle.id} vehicle={vehicle} status={status} /> : null
        })}

        {draftPoints.length > 0 && (
          <>
            {draftPoints.length >= 3 ? (
              <Polygon positions={draftPoints} interactive={false} pathOptions={{ color: '#4f46e5', weight: 2, dashArray: '6 6', fillOpacity: 0.1 }} />
            ) : (
              <Polyline positions={draftPoints} interactive={false} pathOptions={{ color: '#4f46e5', weight: 2, dashArray: '6 6' }} />
            )}
            {draftPoints.map((point, index) => (
              <CircleMarker
                key={`${index}-${point[0]}-${point[1]}`}
                center={point}
                radius={5}
                interactive={false}
                pathOptions={{ color: '#4f46e5', weight: 2, fillColor: '#fff', fillOpacity: 1 }}
              />
            ))}
          </>
        )}

        {pickedPoint && (
          <CircleMarker
            center={[pickedPoint.lat, pickedPoint.lng]}
            radius={9}
            interactive={false}
            pathOptions={{ color: '#0f172a', weight: 2, fillColor: '#facc15', fillOpacity: 0.9 }}
          />
        )}
      </MapContainer>
    </div>
  )
}
