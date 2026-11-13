# 0007. Alert on matching rules, plus restricted-zone entries by default

- Status: Accepted
- Date: 2026-11-13

## Context

The brief says two things that pull in different directions:

- alerts are triggered "based on configured alert rules" (`POST /alerts/configure`);
- the system "sends real-time alerts when vehicles enter restricted zones", and restricted zones are singled out repeatedly.

A reviewer who creates a restricted zone and drives a vehicle into it will expect an alert, whether or not they created a rule first.

## Decision

Every entry and exit is always recorded in the history. An **alert** is raised for an event when either:

1. an active alert rule matches — same geofence, the rule's vehicle is this vehicle or "all vehicles", and the rule's event type is this event type or `both`; or
2. the event is an **entry** into a geofence of category `restricted_zone`.

The second, built-in rule can be switched off with `ALERT_ON_RESTRICTED_ENTRY=false`.

One event raises at most one alert, even when several rules match it.

Asking for a rule that already exists (same geofence, vehicle and event type) returns the existing rule with `200` instead of creating a duplicate.

## Alternatives considered

- **Rules only** — simplest to explain, but a restricted zone without a rule would be silently ignored, which defeats its purpose.
- **Alert on every event** — makes rules pointless and floods the dashboard.

## Consequences

- Restricted zones are safe by default; other categories are opt-in.
- "History" and "alerts" are distinct: `GET /violations/history` lists all crossings, `GET /alerts/history` lists only those that alerted.
- The built-in rule is behaviour that is not visible in `GET /alerts`. The dashboard states it next to the rule form, and it is documented here and in the setup guide.
