# 0001. Use Go's standard library for HTTP routing

- Status: Accepted
- Date: 2026-11-13

## Context

The backend must be written in Go and expose about a dozen routes, one of them with a path parameter (`/vehicles/location/{vehicle_id}`). The brief evaluates "Go best practices and idioms".

## Decision

Use `net/http` and its `ServeMux` for routing, with small hand-written middleware (timing, logging, panic recovery, CORS, API key). No web framework.

## Alternatives considered

- **Gin / Echo / Fiber** — more features than needed (binding, rendering, their own context type). They add a dependency and a non-standard handler signature.
- **chi** — lightweight and idiomatic, but since Go 1.22 the standard mux already supports method matching and path parameters (`"GET /vehicles/location/{vehicle_id}"`), which was the main reason to reach for it.

## Consequences

- Handlers are plain `func(http.ResponseWriter, *http.Request)`; any Go developer can read them.
- Only three third-party dependencies in total (database driver, WebSocket, rate limiter).
- Request validation is written by hand. With this few endpoints that is clearer than struct-tag validation; it would become repetitive at several times the size.
- The mux answers unknown routes itself, so a catch-all route was added to keep the JSON error shape (with `time_ns`) for 404s.
