# 0008. Deliver alerts over WebSocket through a single hub goroutine

- Status: Accepted
- Date: 2026-11-13

## Context

Dashboards must show an alert the moment it happens. Delivery must not slow down `POST /vehicles/location`, must work for many connected clients, and one slow or dead client must not affect the others.

## Decision

Use WebSocket at `/ws/alerts` (the brief's recommended approach) with `gorilla/websocket`.

- A `Hub` runs in **one goroutine** that owns the set of clients. Registering, unregistering and broadcasting are messages on channels, so the client set needs no locks.
- `Publish` only places the alert on a buffered channel and returns. The HTTP handler never waits on a network write.
- Each client has its own buffered send queue and write goroutine. If a client's queue fills up, the hub disconnects it rather than wait.
- The server pings every 45 seconds and drops clients that stop answering.
- Alerts are written to the database **before** they are published, in the same transaction as the event.
- The browser reconnects automatically, backing off from 1 to 15 seconds, and loads recent alerts from `GET /alerts/history` on start.

## Alternatives considered

- **Server-Sent Events** — simpler and enough for one-way delivery, but WebSocket is what the brief recommends and leaves room for client messages later (for example, subscribing to specific vehicles).
- **Polling** — easiest, but not real-time and wasteful.
- **Writing to sockets directly from the request handler** — a slow client would slow down location updates.

## Consequences

- Location updates stay fast regardless of how many clients are connected.
- Live delivery is best-effort; the database is the record. A client that was offline can catch up from the history endpoint, but there is no automatic replay of missed alerts on reconnect.
- Every client receives every alert. Per-user filtering would need subscriptions and real user accounts.
- The hub lives in one process. Running several API instances needs a shared channel between them (PostgreSQL `LISTEN/NOTIFY` or Redis pub/sub) so an alert raised on one instance reaches clients connected to another.
