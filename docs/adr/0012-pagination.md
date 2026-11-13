# 0012. Limit/offset pagination on every list endpoint

- Status: Accepted
- Date: 2026-11-13

## Context

The brief defines `limit` for `GET /violations/history` (default 50, maximum 500) together with a `total_count`. Pagination on the other list endpoints is a bonus item. The history table grows without bound; the other lists grow slowly.

## Decision

All list endpoints accept `limit` and `offset` and return `total_count`.

| Endpoint | Default limit | Maximum |
| --- | --- | --- |
| `/violations/history`, `/alerts/history` | 50 | 500 |
| `/geofences`, `/vehicles`, `/alerts` | 100 | 1000 |

A `limit` above the maximum is reduced to the maximum rather than rejected. A `limit` or `offset` that is not a valid number is a 400.

## Alternatives considered

- **Cursor (keyset) pagination** — stays fast on deep pages and is stable while new rows arrive, but it cannot jump to page N and does not fit the `limit` + `total_count` shape the brief specifies.
- **No limit on the small lists** — matches "retrieve all" literally, but leaves endpoints whose response size is unbounded.

## Consequences

- The dashboard's history tab shows "26–50 of 245" with previous/next buttons using only `limit`, `offset` and `total_count`.
- The response shapes from the brief are unchanged; `total_count` on the other lists is an extra field.
- With more than 100 geofences, vehicles or rules, a client that sends no `limit` gets the first 100 and must page. The dashboard asks for 1000.
- Large offsets get slower because the database still walks the skipped rows, and counting all matches is a second query. If history grows very large, keyset pagination and an estimated count would be the next step.
