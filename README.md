# Geofence Tracker

A geofencing and vehicle tracking system with real-time alerts, built for the MapUp full-stack assessment.

## What it does

A **geofence** is a virtual boundary drawn on a map — a delivery area, a toll zone, a place vehicles must not enter.

With this system you can:

1. **Draw geofences** on a map (or type their coordinates) and give each a category.
2. **Register vehicles** and report where they are.
3. **Get alerted instantly** when a vehicle crosses a boundary. The alert pops up in the dashboard the moment it happens — no page refresh.
4. **Look back** at every entry and exit, filtered by vehicle, geofence and date.

## How it works, in short

```
 Browser (React + Leaflet)
     │  REST calls                      ▲  live alerts
     ▼                                  │  (WebSocket)
 Go API ──► works out which geofences ──┘
     │      the vehicle entered or left
     ▼
 PostgreSQL + PostGIS (geofences, vehicles, positions, events)
```

1. A vehicle's position arrives at `POST /vehicles/location`.
2. The database finds every geofence containing that point (a PostGIS spatial query using an index).
3. The API compares the answer with where the vehicle was before. A geofence that is new is an **entry**; one that is gone is an **exit**.
4. Every entry and exit is saved. If one matches an alert rule — or is an entry into a restricted zone — an alert is saved too and pushed to every open dashboard over a WebSocket.

## What is in this repository

| Path | What it is |
| --- | --- |
| `backend/` | Go API and WebSocket server |
| `frontend/` | React dashboard (Vite, Tailwind CSS, Leaflet) |
| `docker-compose.yml` | Runs database + API + dashboard with one command |
| `SETUP.md` | How to run, test and use everything, with curl examples |
| `docs/adr/` | Architecture Decision Records — why each design choice was made |

## Quick start

You need Docker with Docker Compose.

```bash
docker compose up --build
```

Then open:

- Dashboard: http://localhost:3000
- API: http://localhost:8080 (try http://localhost:8080/health)

No Docker? See [SETUP.md](SETUP.md) for running the pieces directly, including a mode that needs no database.

## API at a glance

| Method | Path | Purpose |
| --- | --- | --- |
| POST | `/geofences` | Create a geofence |
| GET | `/geofences` | List geofences (`?category=`) |
| POST | `/vehicles` | Register a vehicle |
| GET | `/vehicles` | List vehicles |
| POST | `/vehicles/location` | Report a position; detects entries and exits |
| GET | `/vehicles/location/{vehicle_id}` | A vehicle's latest position and geofences |
| POST | `/alerts/configure` | Create an alert rule |
| GET | `/alerts` | List alert rules (`?geofence_id=`, `?vehicle_id=`) |
| GET | `/violations/history` | Entry/exit history with filters and paging |
| WS | `/ws/alerts` | Live alert stream |

Every JSON response includes `time_ns`: how long the server took, in nanoseconds.

Three small additions beyond the brief: `DELETE /alerts/{alert_id}` (remove a rule), `GET /alerts/history` (alerts already raised) and `GET /health`.

## Features

- All nine required endpoints, with the exact paths and response shapes from the brief
- Point-in-polygon detection in PostGIS with a spatial (GiST) index
- Real-time alerts over WebSocket with automatic reconnect in the browser
- Interactive map: draw geofences, click to place vehicles, see everything live
- Bonus items: optional API-key authentication, rate limiting on location updates, pagination on every list endpoint, unit and API tests

## Design decisions

Each significant choice is written up as a short ADR in [`docs/adr/`](docs/adr/README.md): the problem, the options, what was chosen and what it costs.

## Submission links

- Demo video: _add link_
- Deployed frontend: https://geofence-alert-system-green.vercel.app
- Deployed backend: https://geofence-backend-latest-7leh.onrender.com (health check: `/health`; the free tier sleeps when idle, so the first request can take up to a minute)
- Docker Hub image: https://hub.docker.com/r/7678488813/geofence-backend (`docker pull 7678488813/geofence-backend:latest`)
