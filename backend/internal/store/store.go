// Package store persists geofences, vehicles, alert rules and geofence events.
// There are two implementations: Postgres (PostGIS) for real deployments and
// Memory for tests and zero-dependency local runs.
package store

import (
	"context"
	"errors"
	"time"

	"geofence-api/internal/geo"
	"geofence-api/internal/models"
)

var (
	// ErrNotFound is returned when a referenced record does not exist.
	ErrNotFound = errors.New("not found")
	// ErrConflict is returned when a unique value is already taken.
	ErrConflict = errors.New("already exists")
	// ErrInvalidPolygon is returned when the database rejects a boundary.
	ErrInvalidPolygon = errors.New("invalid polygon")
)

// Page is a limit/offset window over a list.
type Page struct {
	Limit  int
	Offset int
}

// NewGeofence is the input to CreateGeofence. Polygon is already validated.
type NewGeofence struct {
	Name        string
	Description string
	Category    string
	Polygon     *geo.Polygon
}

type NewVehicle struct {
	VehicleNumber string
	DriverName    string
	VehicleType   string
	Phone         string
}

type NewAlertRule struct {
	GeofenceID string
	VehicleID  *string
	EventType  string
}

type AlertRuleFilter struct {
	GeofenceID string
	VehicleID  string
}

type ViolationFilter struct {
	VehicleID  string
	GeofenceID string
	Start      *time.Time
	End        *time.Time
}

// Options tune store behaviour.
type Options struct {
	// AlertOnRestrictedEntry raises an alert whenever a vehicle enters a
	// restricted_zone geofence, even when no alert rule is configured for it.
	AlertOnRestrictedEntry bool
}

// Store is everything the API needs from persistence.
type Store interface {
	CreateGeofence(ctx context.Context, in NewGeofence) (models.Geofence, error)
	ListGeofences(ctx context.Context, category string, page Page) ([]models.Geofence, int, error)

	CreateVehicle(ctx context.Context, in NewVehicle) (models.Vehicle, error)
	ListVehicles(ctx context.Context, page Page) ([]models.Vehicle, int, error)

	// RecordLocation stores a position, works out which geofences the vehicle
	// entered and left, records those events and returns the alerts to send.
	// All of it happens atomically per vehicle.
	RecordLocation(ctx context.Context, upd models.LocationUpdate) (models.LocationResult, error)
	GetVehicleStatus(ctx context.Context, vehicleID string) (models.VehicleStatus, error)

	// CreateAlertRule is idempotent: asking for a rule that already exists
	// returns the existing one with created=false.
	CreateAlertRule(ctx context.Context, in NewAlertRule) (rule models.AlertRule, created bool, err error)
	ListAlertRules(ctx context.Context, filter AlertRuleFilter, page Page) ([]models.AlertRule, int, error)
	DeleteAlertRule(ctx context.Context, alertID string) error

	ListViolations(ctx context.Context, filter ViolationFilter, page Page) ([]models.Violation, int, error)
	// ListAlertHistory returns alerts that were raised, newest first.
	ListAlertHistory(ctx context.Context, page Page) ([]models.AlertMessage, int, error)

	Ping(ctx context.Context) error
	Close()
}

// transition is one geofence entry or exit detected by a location update.
type transition struct {
	Geofence  models.GeofenceRef
	EventType string
}

// diffMembership compares the geofences a vehicle was in with the ones it is
// in now. Entries come first, then exits, each in a stable order.
func diffMembership(previous, current []models.GeofenceRef) []transition {
	prev := make(map[string]struct{}, len(previous))
	for _, g := range previous {
		prev[g.ID] = struct{}{}
	}
	cur := make(map[string]struct{}, len(current))
	for _, g := range current {
		cur[g.ID] = struct{}{}
	}

	var out []transition
	for _, g := range current {
		if _, was := prev[g.ID]; !was {
			out = append(out, transition{Geofence: g, EventType: models.EventEntry})
		}
	}
	for _, g := range previous {
		if _, still := cur[g.ID]; !still {
			out = append(out, transition{Geofence: g, EventType: models.EventExit})
		}
	}
	return out
}

// ruleCovers reports whether an alert rule's event type covers an event.
func ruleCovers(ruleEventType, eventType string) bool {
	return ruleEventType == models.EventBoth || ruleEventType == eventType
}

// isDefaultAlert reports whether an event raises an alert without any rule.
func (o Options) isDefaultAlert(t transition) bool {
	return o.AlertOnRestrictedEntry &&
		t.Geofence.Category == models.CategoryRestrictedZone &&
		t.EventType == models.EventEntry
}
