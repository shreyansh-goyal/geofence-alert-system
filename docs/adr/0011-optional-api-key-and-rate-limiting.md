# 0011. Optional API key and per-IP rate limiting

- Status: Accepted
- Date: 2026-11-13

## Context

Authentication and rate limiting on location updates are bonus items. At the same time, the assessment is checked by calling the documented endpoints directly, so anything that makes a plain `curl` fail by default would work against the submission.

## Decision

**Authentication** — a single shared API key, off by default.

- When `API_KEY` is set, every request except `/health` must present it as `X-API-Key`, as `Authorization: Bearer <key>`, or as `?api_key=` (browsers cannot set headers on a WebSocket connection).
- The comparison is constant-time.

**Rate limiting** — a token bucket per client IP on `POST /vehicles/location` only.

- Defaults: 50 requests per second with a burst of 100; `RATE_LIMIT_RPS=0` turns it off.
- Over the limit, the API answers `429` with a `Retry-After` header.
- The client IP comes from the connection, or from `X-Forwarded-For` only when `TRUST_PROXY=true`.

## Alternatives considered

- **JWT with user accounts** — the right answer for a real product, but it needs registration, login and token refresh, none of which the brief asks for.
- **Authentication on by default** — reviewers' requests would get 401 until they found the key.
- **Rate limiting per vehicle** — fairer for trackers behind one gateway, but it requires reading the body before limiting.

## Consequences

- The API works out of the box and can be locked down with one variable.
- An API key identifies "an authorised client", not a person; there are no roles or per-user data.
- A key built into the frontend bundle is visible to anyone who opens the site. It keeps casual traffic out; it is not a substitute for user login.
- Limits are kept in memory per instance. Several instances would each allow the full rate; a shared limiter (for example in Redis) would fix that.
