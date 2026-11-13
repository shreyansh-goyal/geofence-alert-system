# Architecture Decision Records

Each file records one design decision: the situation, what was decided, the alternatives, and what the decision costs. They are numbered in the order the decisions were made. To change a decision, add a new ADR that supersedes the old one instead of editing history.

| # | Decision | Status |
| --- | --- | --- |
| [0001](0001-go-standard-library-http.md) | Use Go's standard library for HTTP routing | Accepted |
| [0002](0002-postgresql-postgis.md) | Store data in PostgreSQL with PostGIS | Accepted |
| [0003](0003-store-interface-with-memory-implementation.md) | Hide storage behind an interface with a second, in-memory implementation | Accepted |
| [0004](0004-polygon-validation-in-go.md) | Validate polygons in Go before they reach the database | Accepted |
| [0005](0005-entry-exit-detection.md) | Detect entries and exits from a per-vehicle state table, inside one transaction | Accepted |
| [0006](0006-out-of-order-location-updates.md) | Keep late location updates as history without changing state | Accepted |
| [0007](0007-when-alerts-fire.md) | Alert on matching rules, plus restricted-zone entries by default | Accepted |
| [0008](0008-websocket-alert-delivery.md) | Deliver alerts over WebSocket through a single hub goroutine | Accepted |
| [0009](0009-response-envelope-and-time-ns.md) | Add `time_ns` in one place for every response | Accepted |
| [0010](0010-prefixed-sequential-ids.md) | Use prefixed sequential IDs | Accepted |
| [0011](0011-optional-api-key-and-rate-limiting.md) | Optional API key and per-IP rate limiting | Accepted |
| [0012](0012-pagination.md) | Limit/offset pagination on every list endpoint | Accepted |
| [0013](0013-frontend-stack.md) | React with Vite, Tailwind and Leaflet; no state library | Accepted |
| [0014](0014-containers.md) | Multi-stage distroless image and Docker Compose | Accepted |

## Template

```markdown
# NNNN. Title

- Status: Proposed | Accepted | Superseded by NNNN
- Date: YYYY-MM-DD

## Context
What problem or constraint forced a decision?

## Decision
What we chose.

## Alternatives considered
What else was on the table and why it lost.

## Consequences
What becomes easier, what becomes harder, what we now have to live with.
```
