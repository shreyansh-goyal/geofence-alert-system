# 0014. Multi-stage distroless image and Docker Compose

- Status: Accepted
- Date: 2026-11-13

## Context

The backend must be containerised, pushed to Docker Hub and deployable to any platform that runs containers. Reviewers should be able to start the whole system locally with one command.

## Decision

**Backend image** — a two-stage build.

- Build stage: `golang:alpine`, dependencies downloaded in their own cached layer, a static binary (`CGO_ENABLED=0`).
- Runtime stage: `gcr.io/distroless/static`, running as a non-root user, containing only the binary.
- SQL migrations are embedded in the binary (`go:embed`) and applied at start-up, guarded by a PostgreSQL advisory lock so several instances starting together do not collide.

**Compose** — three services: `db` (`postgis/postgis`), `backend`, and `frontend` (static build served by nginx).

- The backend waits for the database's health check, and also retries its own connection for up to a minute.
- All configuration is environment variables with working defaults.

## Alternatives considered

- **Alpine or Debian runtime image** — has a shell for debugging, but is larger and has more to patch.
- **A separate migration tool or container** (golang-migrate, Flyway) — more control over rollbacks, but another moving part for one schema file.
- **Serving the frontend from the Go binary** — one container fewer, but the brief deploys the frontend separately to a static host.

## Consequences

- A small image with a minimal attack surface and nothing to configure beyond environment variables.
- No shell in the container: debugging is done through logs (structured JSON on stdout) and `/health`.
- Migrations only move forward; there are no down migrations.
- The API address is fixed into the frontend when it is built (`VITE_API_URL`), so pointing the dashboard at a different backend means rebuilding it.
- The database is not published to the host by default; add a `ports` entry to the `db` service to connect with a local client.
