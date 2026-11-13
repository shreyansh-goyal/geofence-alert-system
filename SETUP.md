# Setup guide

- [Prerequisites](#prerequisites)
- [Run with Docker Compose](#run-with-docker-compose)
- [Run locally without Docker](#run-locally-without-docker)
- [Configuration](#configuration)
- [API testing guide](#api-testing-guide)
- [Frontend usage guide](#frontend-usage-guide)
- [Tests](#tests)
- [Publishing and deployment](#publishing-and-deployment)
- [Architecture overview](#architecture-overview)

## Prerequisites

| To do this | You need |
| --- | --- |
| Run everything with Docker | Docker 24+ with Docker Compose v2 |
| Run the backend directly | Go 1.26+ |
| Run the backend against a real database | PostgreSQL 14+ with the PostGIS extension |
| Run the frontend directly | Node.js 22+ and npm |

Backend dependencies: `pgx` (PostgreSQL driver), `gorilla/websocket`, `golang.org/x/time` (rate limiting).
Frontend dependencies: React 19, Vite, Tailwind CSS 4, Leaflet with react-leaflet.

## Run with Docker Compose

From the repository root:

```bash
docker compose up --build
```

This starts three containers:

| Service | Address | Notes |
| --- | --- | --- |
| `frontend` | http://localhost:3000 | The dashboard, served by nginx |
| `backend` | http://localhost:8080 | The Go API and WebSocket |
| `db` | internal only | PostgreSQL 16 + PostGIS 3.4, data kept in the `db-data` volume |

The backend creates its tables on first start. Stop with `Ctrl+C`; remove everything including data with `docker compose down -v`.

Optional settings, as environment variables or in a `.env` file next to `docker-compose.yml`:

```bash
API_KEY=my-secret                     # turn on API-key authentication
ALLOWED_ORIGINS=http://localhost:3000 # restrict CORS / WebSocket origins
VITE_API_URL=http://localhost:8080    # backend address the browser should use
```

## Run locally without Docker

### Backend

The quickest way needs no database — data is kept in memory and lost on restart:

```bash
cd backend
STORE=memory go run ./cmd/server
```

PowerShell: `$env:STORE="memory"; go run ./cmd/server`

With PostgreSQL + PostGIS (create an empty database first; the server creates the schema):

```bash
cd backend
DATABASE_URL="postgres://geofence:geofence@localhost:5432/geofence?sslmode=disable" go run ./cmd/server
```

The database user must be allowed to run `CREATE EXTENSION postgis`, or the extension must already be enabled in that database.

### Frontend

```bash
cd frontend
cp .env.example .env    # set VITE_API_URL if the backend is not on localhost:8080
npm install
npm run dev
```

Open http://localhost:5173.

## Configuration

Backend environment variables (see `backend/.env.example`):

| Variable | Default | Meaning |
| --- | --- | --- |
| `PORT` | `8080` | Port to listen on |
| `STORE` | `postgres` | `postgres` or `memory` |
| `DATABASE_URL` | — | Required when `STORE=postgres` |
| `ALLOWED_ORIGINS` | `*` | Comma-separated origins for CORS and the WebSocket |
| `API_KEY` | empty | When set, required on every request except `/health` |
| `RATE_LIMIT_RPS` | `50` | Location updates per second per client IP (`0` = off) |
| `RATE_LIMIT_BURST` | `100` | Burst allowance for the rate limit |
| `TRUST_PROXY` | `false` | Take the client IP from `X-Forwarded-For` |
| `ALERT_ON_RESTRICTED_ENTRY` | `true` | Alert on restricted-zone entry even without a rule |

Frontend build-time variables (see `frontend/.env.example`): `VITE_API_URL`, `VITE_API_KEY`.

## API testing guide

The examples assume the backend is on `http://localhost:8080` and a fresh database, so the first IDs are `geo_1`, `veh_1` and `alert_1`. If `API_KEY` is set, add `-H "X-API-Key: <key>"` to each command.

Every response ends with `"time_ns"`, the server-side handling time in nanoseconds.

### 1. Create a geofence

```bash
curl -X POST http://localhost:8080/geofences \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Downtown Delivery Zone",
    "description": "Main delivery area for downtown customers",
    "coordinates": [
      [37.7749, -122.4194],
      [37.7849, -122.4194],
      [37.7849, -122.4094],
      [37.7749, -122.4094],
      [37.7749, -122.4194]
    ],
    "category": "delivery_zone"
  }'
```

```json
{"id":"geo_1","name":"Downtown Delivery Zone","status":"active","time_ns":"1234567"}
```

Add a restricted zone too (used below):

```bash
curl -X POST http://localhost:8080/geofences \
  -H "Content-Type: application/json" \
  -d '{
    "name": "Port Restricted Area",
    "coordinates": [[37.790,-122.400],[37.798,-122.400],[37.798,-122.390],[37.790,-122.390],[37.790,-122.400]],
    "category": "restricted_zone"
  }'
```

### 2. List geofences

```bash
curl "http://localhost:8080/geofences"
curl "http://localhost:8080/geofences?category=delivery_zone"
```

### 3. Register a vehicle

```bash
curl -X POST http://localhost:8080/vehicles \
  -H "Content-Type: application/json" \
  -d '{"vehicle_number":"KA-01-AB-1234","driver_name":"John Doe","vehicle_type":"truck","phone":"+1234567890"}'
```

### 4. List vehicles

```bash
curl http://localhost:8080/vehicles
```

### 5. Configure an alert rule

Alert when `veh_1` enters or leaves `geo_1`. Leave out `vehicle_id` to cover all vehicles.

```bash
curl -X POST http://localhost:8080/alerts/configure \
  -H "Content-Type: application/json" \
  -d '{"geofence_id":"geo_1","vehicle_id":"veh_1","event_type":"both"}'
```

### 6. List alert rules

```bash
curl "http://localhost:8080/alerts"
curl "http://localhost:8080/alerts?geofence_id=geo_1&vehicle_id=veh_1"
```

### 7. Listen for live alerts

Open a second terminal before sending positions. With [websocat](https://github.com/vi/websocat):

```bash
websocat ws://localhost:8080/ws/alerts
```

Or simply keep the dashboard open — alerts show up as pop-ups and in the **Live alerts** tab.

### 8. Update a vehicle's location

Move the vehicle into the delivery zone (an **entry**, which matches the rule, so an alert is sent):

```bash
curl -X POST http://localhost:8080/vehicles/location \
  -H "Content-Type: application/json" \
  -d '{"vehicle_id":"veh_1","latitude":37.7799,"longitude":-122.4144,"timestamp":"2025-01-15T10:35:00Z"}'
```

```json
{"current_geofences":[{"geofence_id":"geo_1","geofence_name":"Downtown Delivery Zone","status":"inside"}],"location_updated":true,"vehicle_id":"veh_1","time_ns":"2345678"}
```

Move it into the restricted zone (an **exit** from `geo_1` and an **entry** into `geo_2` — two alerts):

```bash
curl -X POST http://localhost:8080/vehicles/location \
  -H "Content-Type: application/json" \
  -d '{"vehicle_id":"veh_1","latitude":37.794,"longitude":-122.395,"timestamp":"2025-01-15T10:40:00Z"}'
```

### 9. Current location of a vehicle

```bash
curl http://localhost:8080/vehicles/location/veh_1
```

### 10. Violation history

```bash
curl "http://localhost:8080/violations/history"
curl "http://localhost:8080/violations/history?vehicle_id=veh_1&limit=100"
curl "http://localhost:8080/violations/history?geofence_id=geo_2&start_date=2025-01-01T00:00:00Z&end_date=2025-12-31T23:59:59Z&limit=10&offset=0"
```

`limit` defaults to 50 and is capped at 500. `total_count` is the number of matching events across all pages.

### Extras

```bash
curl http://localhost:8080/health                    # liveness + database check
curl "http://localhost:8080/alerts/history?limit=20" # alerts already raised, newest first
curl -X DELETE http://localhost:8080/alerts/alert_1  # remove an alert rule
```

`GET /geofences`, `GET /vehicles` and `GET /alerts` also accept `limit` (default 100, max 1000) and `offset`, and return `total_count`.

### Errors

Errors use the matching HTTP status and the same JSON shape:

```json
{"error":"first and last coordinates must be identical (closed polygon)","time_ns":"45210"}
```

| Status | When |
| --- | --- |
| 400 | Invalid JSON, a missing or malformed field, an invalid polygon |
| 401 | `API_KEY` is set and the request's key is missing or wrong |
| 404 | Unknown vehicle, geofence, alert rule or path |
| 409 | A vehicle with that `vehicle_number` already exists |
| 429 | Too many location updates from one client |

## Frontend usage guide

The dashboard is a map on the left and a panel with five tabs on the right. The pill in the top-right corner shows whether the live alert connection is up.

**Geofences**
1. Enter a name, an optional description and a category.
2. Click **Draw on map**, then click the map once per corner. Each click adds a point (you can also type `latitude, longitude` lines in the box). **Undo** removes the last point.
3. Click **Create geofence**. The shape is closed for you and appears on the map in its category colour.
4. The list below can be filtered by category; click an item to zoom to it.

**Vehicles**
1. Fill in **Register vehicle** and submit.
2. To report a position: choose the vehicle (or click **Move** in the list), click **Pick position on map** and click the map — or type the latitude and longitude. Untick **Use the current time** to send a specific timestamp.
3. Click **Send location update**. The result shows which geofences the vehicle is now inside, and its marker moves on the map. A marker turns red while the vehicle is in a restricted zone.

**Alert rules**
Choose a geofence, a vehicle (or **All vehicles**) and whether to alert on entry, exit or both. Existing rules are listed below and can be removed.

**Live alerts**
Every alert, newest first. New alerts also pop up in the corner from any tab, and a red counter appears on this tab. Click an alert to jump to where it happened.

**History**
Every entry and exit. Filter by vehicle, geofence and date range, choose a page size and step through pages.

**Try it:** create a *Restricted zone*, register a vehicle, then send a location inside the zone. An alert appears immediately — entering a restricted zone always alerts, even without a rule.

## Tests

```bash
cd backend
go test ./...
```

- `internal/geo` — polygon validation and point-in-polygon cases (edges, vertices, concave shapes)
- `internal/api` — the whole HTTP API against the in-memory store, including a real WebSocket client receiving alerts, validation errors, pagination, API key and rate limiting

## Publishing and deployment

**Backend image to Docker Hub**

```bash
docker build -t <dockerhub-user>/geofence-backend:latest ./backend
docker push <dockerhub-user>/geofence-backend:latest
```

**Backend hosting** — any platform that runs a container and offers PostgreSQL with PostGIS (Render, Railway, Fly.io, …). Set `DATABASE_URL`, and set `ALLOWED_ORIGINS` to the frontend's URL. The server reads `PORT`. Set `TRUST_PROXY=true` when the platform puts a proxy in front of the container.

**Frontend hosting** — Vercel, Netlify or Cloudflare Pages:

- Root directory: `frontend`
- Build command: `npm run build`
- Output directory: `dist`
- Environment variable: `VITE_API_URL=https://<your-backend-host>`

The WebSocket address is derived from `VITE_API_URL` (`https://` becomes `wss://`).

## Architecture overview

```
frontend/src
  App.jsx                 state shared by the map and the panels
  api.js                  REST client
  hooks/useAlertSocket.js WebSocket with auto-reconnect
  components/             MapView + one panel per tab

backend
  cmd/server              wiring: config -> store -> hub -> HTTP server
  internal/api            routes, validation, middleware, time_ns
  internal/store          Store interface; Postgres (PostGIS) and in-memory
  internal/store/migrations   SQL schema, embedded in the binary
  internal/geo            polygon validation, point-in-polygon
  internal/realtime       WebSocket hub
  internal/models         shared types
```

**A location update, step by step** (`Postgres.RecordLocation`, one transaction):

1. Lock the vehicle's row, so updates for one vehicle are handled one at a time.
2. Insert the position into `vehicle_locations`.
3. If the position is older than the newest one already stored, stop here: it is history only.
4. Find the geofences containing the point: `ST_Covers(boundary, point)`, served by a GiST index.
5. Compare with `vehicle_geofence_state` (where the vehicle was). New geofences are entries, missing ones are exits.
6. Insert each entry/exit into `geofence_events` and update `vehicle_geofence_state`.
7. For events matching an alert rule (or a restricted-zone entry), insert into `alerts`.
8. Commit. The handler then queues the alerts on the WebSocket hub and returns; the hub delivers them on its own goroutine.

**Tables**

| Table | Holds |
| --- | --- |
| `geofences` | Name, category, original coordinates, PostGIS polygon (GiST index) |
| `vehicles` | Registered vehicles (`vehicle_number` unique) |
| `vehicle_locations` | Every reported position (index on vehicle + time) |
| `vehicle_geofence_state` | Which geofences each vehicle is inside right now |
| `alert_rules` | Configured rules |
| `geofence_events` | Every entry and exit (indexed by time, vehicle, geofence) |
| `alerts` | Events that raised an alert |

The reasoning behind these choices is in [`docs/adr/`](docs/adr/README.md).
