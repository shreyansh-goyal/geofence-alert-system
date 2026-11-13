export const CATEGORIES = {
  delivery_zone: { label: 'Delivery zone', color: '#2563eb' },
  restricted_zone: { label: 'Restricted zone', color: '#dc2626' },
  toll_zone: { label: 'Toll zone', color: '#d97706' },
  customer_area: { label: 'Customer area', color: '#059669' },
}

export const categoryLabel = (key) => CATEGORIES[key]?.label ?? key
export const categoryColor = (key) => CATEGORIES[key]?.color ?? '#64748b'

export const VEHICLE_TYPES = ['truck', 'van', 'car', 'motorcycle']

export const EVENT_TYPES = {
  entry: 'Entry',
  exit: 'Exit',
  both: 'Entry and exit',
}

// Where the map starts before there is any data to fit to (San Francisco).
export const DEFAULT_CENTER = [37.7799, -122.4144]
export const DEFAULT_ZOOM = 13

export const formatDateTime = (iso) => {
  if (!iso) return '—'
  const date = new Date(iso)
  return Number.isNaN(date.getTime()) ? iso : date.toLocaleString()
}

export const formatCoord = (lat, lng) => `${Number(lat).toFixed(5)}, ${Number(lng).toFixed(5)}`
