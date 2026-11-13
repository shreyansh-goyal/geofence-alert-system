# 0006. Keep late location updates as history without changing state

- Status: Accepted
- Date: 2026-11-13

## Context

Each update carries the client's own `timestamp`. Real trackers buffer and retry, so an update can arrive with a timestamp older than one already processed. If the system treated it as the newest position, a vehicle that had left a zone could appear to re-enter it, producing false events and alerts.

## Decision

If an update's timestamp is earlier than the vehicle's newest stored position:

- store it in `vehicle_locations` (it is a true fact about the past);
- do **not** change `vehicle_geofence_state`, and do not create events or alerts;
- answer normally with `location_updated: true` and the vehicle's actual current geofences.

"Current location" always means the position with the latest `timestamp`, not the latest to arrive.

## Alternatives considered

- **Reject with 409** — makes clients handle an error for a normal situation and loses the data.
- **Process in arrival order** — produces false entries and exits.
- **Re-derive the whole event history when old data arrives** — the most accurate, but it would mean retracting alerts that were already sent.

## Consequences

- No false alerts from delayed data.
- A crossing that is only visible in late-arriving data is not recorded as an event. The raw positions are kept, so it can be reconstructed later.
- Timestamps in the future are accepted as-is. A device with a badly wrong clock could make its later, correct updates look stale; rejecting timestamps too far ahead of server time would be a sensible addition.
