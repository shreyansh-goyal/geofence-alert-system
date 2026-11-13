# 0004. Validate polygons in Go before they reach the database

- Status: Accepted
- Date: 2026-11-13

## Context

The brief lists rules for geofence coordinates: at least 4 points, first and last identical, latitude and longitude in range. Users also draw shapes by hand, so shapes that satisfy those rules but are still broken (a "bow tie" whose edges cross, three points in a line) will happen. A broken polygon gives wrong containment answers.

## Decision

`geo.NewPolygon` checks everything up front and returns a specific message for each problem:

- 4 to 1000 points, each a `[latitude, longitude]` pair within range
- first and last point identical
- no point repeated back-to-back, at least 3 distinct points
- edges do not cross or overlap
- the shape has an area

The insert also filters on PostGIS `ST_IsValid` as a second check, so nothing invalid can be stored even if the Go rules miss a case.

## Alternatives considered

- **Only the rules in the brief** — would accept self-intersecting shapes.
- **Only `ST_IsValid`** — correct, but its messages are technical, and the in-memory store would then accept shapes the real one rejects.
- **Auto-repair with `ST_MakeValid`** — silently changes what the user drew; an explicit error is easier to understand.

## Consequences

- Clients get a clear 400 with the reason before any database work happens.
- The crossing check compares every pair of edges (O(n²)). With the 1000-point cap that is at most about half a million cheap comparisons, once, at creation time.
- The frontend closes the ring automatically, so users drawing on the map never see the "must be closed" error.
