# 0002. Store data in PostgreSQL with PostGIS

- Status: Accepted
- Date: 2026-11-13

## Context

The core question the system answers is "which geofences contain this point?", asked on every location update. It must stay fast as the number of geofences grows. The system also needs ordinary relational storage: vehicles, rules, an event history with filters.

## Decision

Use PostgreSQL with the PostGIS extension.

- Each geofence boundary is stored as `geometry(Polygon, 4326)` with a **GiST index**.
- Containment is checked with `ST_Covers(boundary, point)`. The index narrows the search to polygons whose bounding box contains the point; only those get the exact test.
- `ST_Covers` is used rather than `ST_Contains` so a point exactly on the boundary counts as inside.
- The coordinates as the client sent them are also stored as JSONB and returned unchanged by `GET /geofences`.

## Alternatives considered

- **Point-in-polygon in Go over all geofences** — simple, but every update scans every geofence unless we build and maintain our own spatial index, and it does not work across several API instances without a shared cache.
- **`geography` type instead of `geometry`** — exact on the sphere, but slower, and the difference is irrelevant for city-sized polygons.
- **MongoDB / Redis geo features** — capable, but the rest of the data is relational and benefits from joins, foreign keys and transactions.

## Consequences

- Lookups are index-assisted and stay fast with many geofences.
- The database must have PostGIS available; the compose file uses the `postgis/postgis` image and the first migration runs `CREATE EXTENSION IF NOT EXISTS postgis`.
- Geometry is planar: edges are straight lines in latitude/longitude space, not great-circle arcs. Polygons crossing the antimeridian (±180° longitude) are not supported.
- Keeping coordinates twice (JSONB and geometry) costs a little space but means responses echo exactly what was submitted, with no float or ordering changes.
