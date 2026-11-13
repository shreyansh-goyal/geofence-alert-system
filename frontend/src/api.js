// Thin client for the Go backend. Every function returns the parsed JSON body
// or throws an Error whose message is safe to show to the user.

const API_URL = (import.meta.env.VITE_API_URL || 'http://localhost:8080').replace(/\/+$/, '')
const API_KEY = import.meta.env.VITE_API_KEY || ''

// Browsers cannot set headers on WebSocket connections, so the key (if any)
// goes in the query string there.
export const ALERTS_WS_URL =
  API_URL.replace(/^http/, 'ws') + '/ws/alerts' + (API_KEY ? `?api_key=${encodeURIComponent(API_KEY)}` : '')

async function request(method, path, { body, query } = {}) {
  const url = new URL(API_URL + path)
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined && value !== null && value !== '') url.searchParams.set(key, value)
  }

  const headers = {}
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (API_KEY) headers['X-API-Key'] = API_KEY

  let response
  try {
    response = await fetch(url, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  } catch {
    throw new Error('Cannot reach the server. Check that the backend is running.')
  }

  let data = null
  try {
    data = await response.json()
  } catch {
    // Non-JSON response (for example from a proxy); handled below.
  }
  if (!response.ok) {
    throw new Error(data?.error || `Request failed (${response.status})`)
  }
  return data
}

// List endpoints are paginated; the dashboard asks for the maximum page so
// the map and the dropdowns have everything.
const ALL = { limit: 1000 }

export const api = {
  listGeofences: (category) => request('GET', '/geofences', { query: { ...ALL, category } }),
  createGeofence: (geofence) => request('POST', '/geofences', { body: geofence }),

  listVehicles: () => request('GET', '/vehicles', { query: ALL }),
  createVehicle: (vehicle) => request('POST', '/vehicles', { body: vehicle }),

  updateLocation: (update) => request('POST', '/vehicles/location', { body: update }),
  getVehicleStatus: (vehicleId) => request('GET', `/vehicles/location/${encodeURIComponent(vehicleId)}`),

  listAlertRules: (filters) => request('GET', '/alerts', { query: { ...ALL, ...filters } }),
  configureAlert: (rule) => request('POST', '/alerts/configure', { body: rule }),
  deleteAlertRule: (alertId) => request('DELETE', `/alerts/${encodeURIComponent(alertId)}`),
  listAlertHistory: (limit = 50) => request('GET', '/alerts/history', { query: { limit } }),

  listViolations: (filters) => request('GET', '/violations/history', { query: filters }),
}
