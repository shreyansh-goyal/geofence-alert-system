# 0003. Hide storage behind an interface with a second, in-memory implementation

- Status: Accepted
- Date: 2026-11-13

## Context

The HTTP handlers need persistence, but tests that require a running PostGIS database are slow to set up and cannot run everywhere. Reviewers may also want to try the API without installing anything.

## Decision

Define a `store.Store` interface that covers everything the API needs. Provide two implementations:

- `Postgres` — the real one, used by default and in Docker.
- `Memory` — maps and slices behind a mutex, selected with `STORE=memory`.

The entry/exit rules that must not differ between the two (`diffMembership`, `ruleCovers`, the restricted-zone default) live in shared functions that both call.

`RecordLocation` is one interface method that does the whole location update atomically, instead of exposing transactions to the handler.

## Alternatives considered

- **Postgres only, tests via testcontainers** — tests the real SQL, but needs Docker wherever tests run.
- **Mocking the store in handler tests** — fast, but tests would assert on calls rather than behaviour.
- **A service layer orchestrating smaller store methods inside a transaction** — more reusable, but it pushes a transaction abstraction through every layer for a single use case.

## Consequences

- `go test ./...` exercises the full HTTP API and a real WebSocket connection with no external services.
- The API can be demoed with one command and no database.
- The in-memory store's point-in-polygon code (`internal/geo`) is a second implementation of what PostGIS does. It is unit-tested, but the two could disagree on extreme edge cases.
- The SQL in `Postgres` is not covered by the automated tests. Integration tests against a real PostGIS database are the main gap to close next.
