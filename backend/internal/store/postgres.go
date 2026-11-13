package store

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"geofence-api/internal/models"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrationLockID is an arbitrary advisory lock key so that several API
// instances starting together do not run migrations at the same time.
const migrationLockID = 727274001

// Postgres is the PostGIS-backed Store.
type Postgres struct {
	pool *pgxpool.Pool
	opts Options
}

// NewPostgres connects (retrying while the database starts up) and applies
// any pending migrations.
func NewPostgres(ctx context.Context, databaseURL string, opts Options) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}

	deadline := time.Now().Add(60 * time.Second)
	for {
		if err = pool.Ping(ctx); err == nil {
			break
		}
		if time.Now().After(deadline) {
			pool.Close()
			return nil, fmt.Errorf("connect to database: %w", err)
		}
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}

	p := &Postgres{pool: pool, opts: opts}
	if err := p.migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return p, nil
}

func (p *Postgres) migrate(ctx context.Context) error {
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return err
	}
	defer conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, migrationLockID)

	if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}

	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		var applied bool
		if err := conn.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, name).Scan(&applied); err != nil {
			return err
		}
		if applied {
			continue
		}
		sql, err := migrationFiles.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("%s: %w", name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, name); err != nil {
			tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

func (p *Postgres) Close() { p.pool.Close() }

// limitClause appends LIMIT/OFFSET placeholders to args and returns the SQL.
func limitClause(args *[]any, page Page) string {
	*args = append(*args, page.Limit, page.Offset)
	return fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(*args)-1, len(*args))
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (p *Postgres) CreateGeofence(ctx context.Context, in NewGeofence) (models.Geofence, error) {
	coords := in.Polygon.Coordinates()
	coordsJSON, err := json.Marshal(coords)
	if err != nil {
		return models.Geofence{}, err
	}

	g := models.Geofence{Name: in.Name, Description: in.Description, Category: in.Category, Coordinates: coords}
	// ST_IsValid is a second line of defence behind the Go validation: an
	// invalid polygon would give wrong containment answers.
	err = p.pool.QueryRow(ctx, `
		INSERT INTO geofences (name, description, category, coordinates, boundary)
		SELECT $1, $2, $3, $4::jsonb, shape.geom
		FROM (SELECT ST_GeomFromText($5, 4326) AS geom) AS shape
		WHERE ST_IsValid(shape.geom)
		RETURNING id, status, created_at`,
		in.Name, in.Description, in.Category, string(coordsJSON), in.Polygon.WKT(),
	).Scan(&g.ID, &g.Status, &g.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Geofence{}, ErrInvalidPolygon
	}
	if err != nil {
		return models.Geofence{}, err
	}
	g.CreatedAt = g.CreatedAt.UTC()
	return g, nil
}

func (p *Postgres) ListGeofences(ctx context.Context, category string, page Page) ([]models.Geofence, int, error) {
	where, args := "", []any{}
	if category != "" {
		where, args = " WHERE category = $1", append(args, category)
	}

	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM geofences`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `SELECT id, name, description, coordinates, category, status, created_at FROM geofences` +
		where + ` ORDER BY created_at, id` + limitClause(&args, page)
	rows, err := p.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []models.Geofence{}
	for rows.Next() {
		var g models.Geofence
		if err := rows.Scan(&g.ID, &g.Name, &g.Description, &g.Coordinates, &g.Category, &g.Status, &g.CreatedAt); err != nil {
			return nil, 0, err
		}
		g.CreatedAt = g.CreatedAt.UTC()
		out = append(out, g)
	}
	return out, total, rows.Err()
}

func (p *Postgres) CreateVehicle(ctx context.Context, in NewVehicle) (models.Vehicle, error) {
	v := models.Vehicle{VehicleNumber: in.VehicleNumber, DriverName: in.DriverName, VehicleType: in.VehicleType, Phone: in.Phone}
	err := p.pool.QueryRow(ctx, `
		INSERT INTO vehicles (vehicle_number, driver_name, vehicle_type, phone)
		VALUES ($1, $2, $3, $4)
		RETURNING id, status, created_at`,
		in.VehicleNumber, in.DriverName, in.VehicleType, in.Phone,
	).Scan(&v.ID, &v.Status, &v.CreatedAt)
	if isUniqueViolation(err) {
		return models.Vehicle{}, fmt.Errorf("vehicle number %q %w", in.VehicleNumber, ErrConflict)
	}
	if err != nil {
		return models.Vehicle{}, err
	}
	v.CreatedAt = v.CreatedAt.UTC()
	return v, nil
}

func (p *Postgres) ListVehicles(ctx context.Context, page Page) ([]models.Vehicle, int, error) {
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM vehicles`).Scan(&total); err != nil {
		return nil, 0, err
	}

	args := []any{}
	rows, err := p.pool.Query(ctx, `
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at
		FROM vehicles ORDER BY created_at, id`+limitClause(&args, page), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []models.Vehicle{}
	for rows.Next() {
		var v models.Vehicle
		if err := rows.Scan(&v.ID, &v.VehicleNumber, &v.DriverName, &v.VehicleType, &v.Phone, &v.Status, &v.CreatedAt); err != nil {
			return nil, 0, err
		}
		v.CreatedAt = v.CreatedAt.UTC()
		out = append(out, v)
	}
	return out, total, rows.Err()
}

// queryGeofenceRefs runs a query that returns (id, name, category) rows.
func queryGeofenceRefs(ctx context.Context, q pgx.Tx, sql string, args ...any) ([]models.GeofenceRef, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.GeofenceRef{}
	for rows.Next() {
		var g models.GeofenceRef
		if err := rows.Scan(&g.ID, &g.Name, &g.Category); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

const currentGeofencesSQL = `
	SELECT g.id, g.name, g.category
	FROM vehicle_geofence_state s
	JOIN geofences g ON g.id = s.geofence_id
	WHERE s.vehicle_id = $1
	ORDER BY g.created_at, g.id`

func (p *Postgres) RecordLocation(ctx context.Context, upd models.LocationUpdate) (models.LocationResult, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return models.LocationResult{}, err
	}
	defer tx.Rollback(ctx)

	// Locking the vehicle row makes concurrent updates for the same vehicle
	// run one after another, so entry/exit detection never sees a half-applied
	// state. Updates for different vehicles do not block each other.
	var vehicle models.AlertVehicle
	err = tx.QueryRow(ctx, `SELECT id, vehicle_number, driver_name FROM vehicles WHERE id = $1 FOR UPDATE`, upd.VehicleID).
		Scan(&vehicle.VehicleID, &vehicle.VehicleNumber, &vehicle.DriverName)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.LocationResult{}, fmt.Errorf("vehicle %q %w", upd.VehicleID, ErrNotFound)
	}
	if err != nil {
		return models.LocationResult{}, err
	}

	var latest *time.Time
	if err := tx.QueryRow(ctx, `SELECT max(recorded_at) FROM vehicle_locations WHERE vehicle_id = $1`, vehicle.VehicleID).Scan(&latest); err != nil {
		return models.LocationResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO vehicle_locations (vehicle_id, latitude, longitude, recorded_at) VALUES ($1, $2, $3, $4)`,
		vehicle.VehicleID, upd.Latitude, upd.Longitude, upd.Timestamp); err != nil {
		return models.LocationResult{}, err
	}

	previous, err := queryGeofenceRefs(ctx, tx, currentGeofencesSQL, vehicle.VehicleID)
	if err != nil {
		return models.LocationResult{}, err
	}

	// A late-arriving older position is kept in the history but must not
	// rewind the vehicle's geofence state.
	if latest != nil && upd.Timestamp.Before(*latest) {
		if err := tx.Commit(ctx); err != nil {
			return models.LocationResult{}, err
		}
		return models.LocationResult{CurrentGeofences: previous, Stale: true}, nil
	}

	// ST_Covers (unlike ST_Contains) counts points on the boundary as inside
	// and uses the GiST index on boundary.
	current, err := queryGeofenceRefs(ctx, tx, `
		SELECT id, name, category
		FROM geofences
		WHERE status = 'active'
		  AND ST_Covers(boundary, ST_SetSRID(ST_MakePoint($1, $2), 4326))
		ORDER BY created_at, id`,
		upd.Longitude, upd.Latitude)
	if err != nil {
		return models.LocationResult{}, err
	}

	result := models.LocationResult{CurrentGeofences: current}
	transitions := diffMembership(previous, current)
	if len(transitions) == 0 {
		return result, tx.Commit(ctx)
	}

	ruleEvents, err := matchingRuleEvents(ctx, tx, vehicle.VehicleID, transitions)
	if err != nil {
		return models.LocationResult{}, err
	}

	for _, t := range transitions {
		var eventID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO geofence_events (vehicle_id, geofence_id, event_type, latitude, longitude, occurred_at)
			VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			vehicle.VehicleID, t.Geofence.ID, t.EventType, upd.Latitude, upd.Longitude, upd.Timestamp).Scan(&eventID); err != nil {
			return models.LocationResult{}, err
		}

		if t.EventType == models.EventEntry {
			_, err = tx.Exec(ctx, `
				INSERT INTO vehicle_geofence_state (vehicle_id, geofence_id, entered_at) VALUES ($1, $2, $3)
				ON CONFLICT DO NOTHING`, vehicle.VehicleID, t.Geofence.ID, upd.Timestamp)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM vehicle_geofence_state WHERE vehicle_id = $1 AND geofence_id = $2`,
				vehicle.VehicleID, t.Geofence.ID)
		}
		if err != nil {
			return models.LocationResult{}, err
		}

		if !p.opts.isDefaultAlert(t) && !ruleEvents[t.Geofence.ID+"|"+t.EventType] {
			continue
		}
		alert := models.AlertMessage{
			EventType: t.EventType,
			Timestamp: upd.Timestamp.UTC(),
			Vehicle:   vehicle,
			Geofence:  models.AlertGeofence{GeofenceID: t.Geofence.ID, GeofenceName: t.Geofence.Name, Category: t.Geofence.Category},
			Location:  models.AlertLocation{Latitude: upd.Latitude, Longitude: upd.Longitude},
		}
		if err := tx.QueryRow(ctx, `INSERT INTO alerts (event_id) VALUES ($1) RETURNING id`, eventID).Scan(&alert.EventID); err != nil {
			return models.LocationResult{}, err
		}
		result.Alerts = append(result.Alerts, alert)
	}

	if err := tx.Commit(ctx); err != nil {
		return models.LocationResult{}, err
	}
	return result, nil
}

// matchingRuleEvents returns a set of "geofenceID|eventType" keys for which
// at least one active alert rule applies to this vehicle.
func matchingRuleEvents(ctx context.Context, tx pgx.Tx, vehicleID string, transitions []transition) (map[string]bool, error) {
	geofenceIDs := make([]string, 0, len(transitions))
	for _, t := range transitions {
		geofenceIDs = append(geofenceIDs, t.Geofence.ID)
	}
	rows, err := tx.Query(ctx, `
		SELECT geofence_id, event_type
		FROM alert_rules
		WHERE status = 'active'
		  AND geofence_id = ANY($1)
		  AND (vehicle_id IS NULL OR vehicle_id = $2)`, geofenceIDs, vehicleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	matched := map[string]bool{}
	for rows.Next() {
		var geofenceID, ruleEventType string
		if err := rows.Scan(&geofenceID, &ruleEventType); err != nil {
			return nil, err
		}
		for _, eventType := range []string{models.EventEntry, models.EventExit} {
			if ruleCovers(ruleEventType, eventType) {
				matched[geofenceID+"|"+eventType] = true
			}
		}
	}
	return matched, rows.Err()
}

func (p *Postgres) GetVehicleStatus(ctx context.Context, vehicleID string) (models.VehicleStatus, error) {
	// A read-only transaction gives one consistent snapshot across the three reads.
	tx, err := p.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return models.VehicleStatus{}, err
	}
	defer tx.Rollback(ctx)

	var status models.VehicleStatus
	v := &status.Vehicle
	err = tx.QueryRow(ctx, `
		SELECT id, vehicle_number, driver_name, vehicle_type, phone, status, created_at
		FROM vehicles WHERE id = $1`, vehicleID).
		Scan(&v.ID, &v.VehicleNumber, &v.DriverName, &v.VehicleType, &v.Phone, &v.Status, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.VehicleStatus{}, fmt.Errorf("vehicle %q %w", vehicleID, ErrNotFound)
	}
	if err != nil {
		return models.VehicleStatus{}, err
	}
	v.CreatedAt = v.CreatedAt.UTC()

	var loc models.Location
	err = tx.QueryRow(ctx, `
		SELECT latitude, longitude, recorded_at
		FROM vehicle_locations
		WHERE vehicle_id = $1
		ORDER BY recorded_at DESC, id DESC
		LIMIT 1`, vehicleID).Scan(&loc.Latitude, &loc.Longitude, &loc.Timestamp)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return models.VehicleStatus{}, err
	default:
		loc.Timestamp = loc.Timestamp.UTC()
		status.Location = &loc
	}

	status.CurrentGeofences, err = queryGeofenceRefs(ctx, tx, currentGeofencesSQL, vehicleID)
	if err != nil {
		return models.VehicleStatus{}, err
	}
	return status, nil
}

const alertRuleSelect = `
	SELECT r.id, r.geofence_id, g.name, r.vehicle_id, v.vehicle_number, r.event_type, r.status, r.created_at
	FROM alert_rules r
	JOIN geofences g ON g.id = r.geofence_id
	LEFT JOIN vehicles v ON v.id = r.vehicle_id`

func scanAlertRule(row pgx.Row) (models.AlertRule, error) {
	var r models.AlertRule
	err := row.Scan(&r.AlertID, &r.GeofenceID, &r.GeofenceName, &r.VehicleID, &r.VehicleNumber, &r.EventType, &r.Status, &r.CreatedAt)
	r.CreatedAt = r.CreatedAt.UTC()
	return r, err
}

func (p *Postgres) CreateAlertRule(ctx context.Context, in NewAlertRule) (models.AlertRule, bool, error) {
	var exists bool
	if err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM geofences WHERE id = $1)`, in.GeofenceID).Scan(&exists); err != nil {
		return models.AlertRule{}, false, err
	}
	if !exists {
		return models.AlertRule{}, false, fmt.Errorf("geofence %q %w", in.GeofenceID, ErrNotFound)
	}
	if in.VehicleID != nil {
		if err := p.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM vehicles WHERE id = $1)`, *in.VehicleID).Scan(&exists); err != nil {
			return models.AlertRule{}, false, err
		}
		if !exists {
			return models.AlertRule{}, false, fmt.Errorf("vehicle %q %w", *in.VehicleID, ErrNotFound)
		}
	}

	created := true
	var id string
	err := p.pool.QueryRow(ctx, `
		INSERT INTO alert_rules (geofence_id, vehicle_id, event_type) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING
		RETURNING id`, in.GeofenceID, in.VehicleID, in.EventType).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		// The same rule already exists; return it instead of failing.
		created = false
		err = p.pool.QueryRow(ctx, `
			SELECT id FROM alert_rules
			WHERE geofence_id = $1 AND COALESCE(vehicle_id, '') = COALESCE($2, '') AND event_type = $3`,
			in.GeofenceID, in.VehicleID, in.EventType).Scan(&id)
	}
	if err != nil {
		return models.AlertRule{}, false, err
	}

	rule, err := scanAlertRule(p.pool.QueryRow(ctx, alertRuleSelect+` WHERE r.id = $1`, id))
	return rule, created, err
}

func (p *Postgres) ListAlertRules(ctx context.Context, filter AlertRuleFilter, page Page) ([]models.AlertRule, int, error) {
	var conds []string
	args := []any{}
	if filter.GeofenceID != "" {
		args = append(args, filter.GeofenceID)
		conds = append(conds, fmt.Sprintf("r.geofence_id = $%d", len(args)))
	}
	if filter.VehicleID != "" {
		args = append(args, filter.VehicleID)
		conds = append(conds, fmt.Sprintf("r.vehicle_id = $%d", len(args)))
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM alert_rules r`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := p.pool.Query(ctx, alertRuleSelect+where+` ORDER BY r.created_at, r.id`+limitClause(&args, page), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []models.AlertRule{}
	for rows.Next() {
		r, err := scanAlertRule(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

func (p *Postgres) DeleteAlertRule(ctx context.Context, alertID string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM alert_rules WHERE id = $1`, alertID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("alert %q %w", alertID, ErrNotFound)
	}
	return nil
}

func (p *Postgres) ListViolations(ctx context.Context, filter ViolationFilter, page Page) ([]models.Violation, int, error) {
	var conds []string
	args := []any{}
	add := func(cond string, value any) {
		args = append(args, value)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	if filter.VehicleID != "" {
		add("e.vehicle_id = $%d", filter.VehicleID)
	}
	if filter.GeofenceID != "" {
		add("e.geofence_id = $%d", filter.GeofenceID)
	}
	if filter.Start != nil {
		add("e.occurred_at >= $%d", *filter.Start)
	}
	if filter.End != nil {
		add("e.occurred_at <= $%d", *filter.End)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM geofence_events e`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	rows, err := p.pool.Query(ctx, `
		SELECT e.id, e.vehicle_id, v.vehicle_number, e.geofence_id, g.name, g.category,
		       e.event_type, e.latitude, e.longitude, e.occurred_at
		FROM geofence_events e
		JOIN vehicles v ON v.id = e.vehicle_id
		JOIN geofences g ON g.id = e.geofence_id`+where+`
		ORDER BY e.occurred_at DESC, e.created_at DESC`+limitClause(&args, page), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []models.Violation{}
	for rows.Next() {
		var v models.Violation
		if err := rows.Scan(&v.ID, &v.VehicleID, &v.VehicleNumber, &v.GeofenceID, &v.GeofenceName, &v.GeofenceCategory,
			&v.EventType, &v.Latitude, &v.Longitude, &v.Timestamp); err != nil {
			return nil, 0, err
		}
		v.Timestamp = v.Timestamp.UTC()
		out = append(out, v)
	}
	return out, total, rows.Err()
}

func (p *Postgres) ListAlertHistory(ctx context.Context, page Page) ([]models.AlertMessage, int, error) {
	var total int
	if err := p.pool.QueryRow(ctx, `SELECT count(*) FROM alerts`).Scan(&total); err != nil {
		return nil, 0, err
	}

	args := []any{}
	rows, err := p.pool.Query(ctx, `
		SELECT a.id, e.event_type, e.occurred_at,
		       v.id, v.vehicle_number, v.driver_name,
		       g.id, g.name, g.category,
		       e.latitude, e.longitude
		FROM alerts a
		JOIN geofence_events e ON e.id = a.event_id
		JOIN vehicles v ON v.id = e.vehicle_id
		JOIN geofences g ON g.id = e.geofence_id
		ORDER BY a.created_at DESC`+limitClause(&args, page), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	out := []models.AlertMessage{}
	for rows.Next() {
		var a models.AlertMessage
		if err := rows.Scan(&a.EventID, &a.EventType, &a.Timestamp,
			&a.Vehicle.VehicleID, &a.Vehicle.VehicleNumber, &a.Vehicle.DriverName,
			&a.Geofence.GeofenceID, &a.Geofence.GeofenceName, &a.Geofence.Category,
			&a.Location.Latitude, &a.Location.Longitude); err != nil {
			return nil, 0, err
		}
		a.Timestamp = a.Timestamp.UTC()
		out = append(out, a)
	}
	return out, total, rows.Err()
}
