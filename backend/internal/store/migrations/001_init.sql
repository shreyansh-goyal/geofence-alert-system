CREATE EXTENSION IF NOT EXISTS postgis;

-- Public ids are prefixed strings (geo_1, veh_1, ...) generated from sequences.
CREATE SEQUENCE geofence_id_seq;
CREATE SEQUENCE vehicle_id_seq;
CREATE SEQUENCE alert_rule_id_seq;
CREATE SEQUENCE geofence_event_id_seq;
CREATE SEQUENCE alert_id_seq;

CREATE TABLE geofences (
    id          TEXT PRIMARY KEY DEFAULT 'geo_' || nextval('geofence_id_seq'),
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    category    TEXT NOT NULL CHECK (category IN ('delivery_zone', 'restricted_zone', 'toll_zone', 'customer_area')),
    -- The boundary exactly as the client sent it: [[lat, lng], ...].
    coordinates JSONB NOT NULL,
    -- The same boundary as a PostGIS polygon (x = longitude, y = latitude).
    boundary    geometry(Polygon, 4326) NOT NULL,
    status      TEXT NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Spatial index: point-in-polygon lookups only test polygons whose bounding
-- box contains the point.
CREATE INDEX geofences_boundary_idx ON geofences USING GIST (boundary);
CREATE INDEX geofences_category_idx ON geofences (category);

CREATE TABLE vehicles (
    id             TEXT PRIMARY KEY DEFAULT 'veh_' || nextval('vehicle_id_seq'),
    vehicle_number TEXT NOT NULL UNIQUE,
    driver_name    TEXT NOT NULL,
    vehicle_type   TEXT NOT NULL,
    phone          TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'active',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Append-only position history.
CREATE TABLE vehicle_locations (
    id          BIGSERIAL PRIMARY KEY,
    vehicle_id  TEXT NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    latitude    DOUBLE PRECISION NOT NULL,
    longitude   DOUBLE PRECISION NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Serves "latest position of vehicle X".
CREATE INDEX vehicle_locations_latest_idx ON vehicle_locations (vehicle_id, recorded_at DESC, id DESC);

-- Which geofences each vehicle is inside right now. Entry and exit events are
-- found by comparing this with the result of the next location update.
CREATE TABLE vehicle_geofence_state (
    vehicle_id  TEXT NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    geofence_id TEXT NOT NULL REFERENCES geofences (id) ON DELETE CASCADE,
    entered_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (vehicle_id, geofence_id)
);

CREATE TABLE alert_rules (
    id          TEXT PRIMARY KEY DEFAULT 'alert_' || nextval('alert_rule_id_seq'),
    geofence_id TEXT NOT NULL REFERENCES geofences (id) ON DELETE CASCADE,
    -- NULL means the rule applies to every vehicle.
    vehicle_id  TEXT REFERENCES vehicles (id) ON DELETE CASCADE,
    event_type  TEXT NOT NULL CHECK (event_type IN ('entry', 'exit', 'both')),
    status      TEXT NOT NULL DEFAULT 'active',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX alert_rules_unique_idx ON alert_rules (geofence_id, COALESCE(vehicle_id, ''), event_type);
CREATE INDEX alert_rules_vehicle_idx ON alert_rules (vehicle_id);

-- Every geofence entry and exit ("violations" in the API).
CREATE TABLE geofence_events (
    id          TEXT PRIMARY KEY DEFAULT 'viol_' || nextval('geofence_event_id_seq'),
    vehicle_id  TEXT NOT NULL REFERENCES vehicles (id) ON DELETE CASCADE,
    geofence_id TEXT NOT NULL REFERENCES geofences (id) ON DELETE CASCADE,
    event_type  TEXT NOT NULL CHECK (event_type IN ('entry', 'exit')),
    latitude    DOUBLE PRECISION NOT NULL,
    longitude   DOUBLE PRECISION NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    -- clock_timestamp() so events from one transaction keep their order.
    created_at  TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX geofence_events_time_idx ON geofence_events (occurred_at DESC);
CREATE INDEX geofence_events_vehicle_idx ON geofence_events (vehicle_id, occurred_at DESC);
CREATE INDEX geofence_events_geofence_idx ON geofence_events (geofence_id, occurred_at DESC);

-- Alerts that were raised: the subset of geofence events that matched an
-- alert rule (or the built-in restricted-zone rule).
CREATE TABLE alerts (
    id         TEXT PRIMARY KEY DEFAULT 'evt_' || nextval('alert_id_seq'),
    event_id   TEXT NOT NULL REFERENCES geofence_events (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX alerts_created_idx ON alerts (created_at DESC);
CREATE INDEX alerts_event_idx ON alerts (event_id);
