# 0013. React with Vite, Tailwind and Leaflet; no state library

- Status: Accepted
- Date: 2026-11-13

## Context

The dashboard needs a map for drawing geofences and placing vehicles, five functional areas (geofences, vehicles, alert rules, live alerts, history) and a live alert feed. It will be deployed as static files to Vercel, Netlify or Cloudflare Pages.

## Decision

- **Vite + React** — a single-page app that builds to static files.
- **Tailwind CSS** — styling next to the markup; a few shared components (`Button`, `Field`, `Section`) keep the panels consistent.
- **Leaflet with react-leaflet and OpenStreetMap tiles** — no API key or account needed.
- **Drawing implemented directly**: in draw mode, each map click appends a point. The points live in one text box (`latitude, longitude` per line), which is the single source of truth — so drawing on the map and typing coordinates are the same feature.
- **State with React hooks only.** `App` holds what the map and the panels share (geofences, vehicles, vehicle positions, alerts, map mode). Each panel owns its own forms and lists.
- **One layout**: map plus a tabbed side panel, so the map stays visible while working in any tab. On narrow screens the map sits above the panel.
- **`useAlertSocket` hook** owns the WebSocket and its reconnect logic.

## Alternatives considered

- **Next.js** — server rendering and routing are not needed for a dashboard that is entirely client-side behind an API.
- **Mapbox / Google Maps** — nicer tiles, but they need API keys and billing accounts.
- **leaflet-draw / Geoman plugins** — full editing tools (drag vertices, edit existing shapes), at the cost of an extra dependency and its own UI. Click-to-add-points covers what is required.
- **Redux / Zustand / React Query** — useful with more shared state or caching needs; here they would add more code than they remove.

## Consequences

- Small dependency list and a static build that deploys anywhere.
- Geofences cannot be edited or deleted after creation, and vertices cannot be dragged (the API has no such endpoints either).
- Vehicle positions are fetched one request per vehicle because the brief's `GET /vehicles` does not include location. Fine for tens of vehicles; a fleet-wide status endpoint would be needed for hundreds.
- The map shows other users' vehicle movements only when they raise an alert; movements without an alert appear after a reload.
- The app is plain JavaScript. TypeScript would catch mismatches with the API at build time and is a reasonable next step.
