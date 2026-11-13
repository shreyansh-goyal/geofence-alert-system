# 0005. Detect entries and exits from a per-vehicle state table, inside one transaction

- Status: Accepted
- Date: 2026-11-13

## Context

A location update only says where a vehicle is now. An entry or exit is a *change*: the vehicle is inside a geofence it was not inside before, or the reverse. So each update must be compared with the vehicle's previous situation — and two updates for the same vehicle arriving at once must not both see the same "before" and report the same entry twice.

## Decision

Keep a table `vehicle_geofence_state (vehicle_id, geofence_id, entered_at)` holding the geofences each vehicle is inside right now.

Each location update runs in one database transaction:

1. `SELECT ... FOR UPDATE` on the vehicle's row. This makes updates for one vehicle queue up; other vehicles are unaffected.
2. Insert the position.
3. Query the geofences containing the point.
4. Diff against `vehicle_geofence_state`: new ones are entries, missing ones are exits.
5. Insert the events, update the state table, insert any alerts.
6. Commit.

## Alternatives considered

- **Recompute "before" from the previous position** — run the containment query for the last point as well. This doubles the spatial work and gives wrong answers when a geofence was created or changed between the two updates.
- **Keep state in application memory** — fastest, but lost on restart and wrong as soon as there are two API instances.
- **No locking** — concurrent updates for one vehicle could produce duplicate or missing events.

## Consequences

- Events are exact: one entry per actual entry, even under concurrent requests and with several API instances.
- "Which geofences is vehicle X in?" is a primary-key lookup, used by `GET /vehicles/location/{vehicle_id}`.
- A vehicle that is already inside a geofence when the geofence is created produces an entry on its next update. That is accurate from the system's point of view, but worth knowing.
- Each update costs a handful of statements in one transaction. For very high volumes the next step would be batching updates per vehicle or moving event detection to a stream processor.
