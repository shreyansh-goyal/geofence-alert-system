# 0009. Add `time_ns` in one place for every response

- Status: Accepted
- Date: 2026-11-13

## Context

Every API response must include `"time_ns"`: the execution time in nanoseconds, as a string. That includes errors. Adding the field by hand in each handler would be repetitive and easy to forget.

## Decision

- The outermost middleware records `time.Now()` in the request context.
- All responses — success and error — go through one function, `writeJSON`. It encodes the payload, then appends `"time_ns":"<elapsed>"` as the last field of the JSON object.
- Middleware that rejects requests (API key, rate limit, panic recovery, unknown route) uses the same function, so those responses carry `time_ns` too.

## Alternatives considered

- **A `TimeNS` field on every response struct** — each handler must remember to fill it, and the measurement would stop before encoding.
- **A generic wrapper `{ "data": ..., "time_ns": ... }`** — clean, but the brief shows `time_ns` at the top level next to the other fields.
- **Converting every payload to a map** — works, but loses struct field order and costs an extra encode/decode.

## Consequences

- It is not possible to send a response without `time_ns`; a test helper asserts it on every call in the test suite.
- The time covers everything from the request reaching the server to just before the body is written, including middleware and JSON encoding.
- Payloads must encode to a JSON object (not an array or a bare value). The function checks this and reports a server error otherwise.
- Empty lists are always `[]`, never `null`, so clients can iterate without checks.
