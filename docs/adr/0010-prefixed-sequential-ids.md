# 0010. Use prefixed sequential IDs

- Status: Accepted
- Date: 2026-11-13

## Context

The brief's examples use IDs such as `geo_123`, `veh_456`, `alert_789`, `viol_111` and `evt_999`: a type prefix and a number.

## Decision

Each table has a text primary key whose default is a prefix plus the next value of a database sequence, for example `'geo_' || nextval('geofence_id_seq')`.

| Prefix | Meaning |
| --- | --- |
| `geo_` | Geofence |
| `veh_` | Vehicle |
| `alert_` | Alert rule |
| `viol_` | Entry/exit event |
| `evt_` | Raised alert |

## Alternatives considered

- **Numeric keys, prefix added in the API layer** — smaller keys, but every handler would have to parse and format IDs, and a malformed ID becomes its own error case.
- **UUIDs** — not guessable and safe to generate anywhere, but they do not match the brief's format and are awkward to type into curl commands.

## Consequences

- IDs look exactly like the brief's, are easy to read in logs, and the prefix shows what kind of thing an ID refers to.
- An unknown or malformed ID is simply "not found"; no parsing code is needed.
- IDs are guessable and reveal how many records exist. That is acceptable here; a public multi-tenant API would want random IDs.
- Text keys sort alphabetically (`geo_10` before `geo_2`), so lists are ordered by creation time instead of by ID.
