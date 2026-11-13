package store

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"geofence-api/internal/geo"
	"geofence-api/internal/models"
)

// Memory is an in-process Store. Data is lost on restart. It is used by the
// test suite and by STORE=memory for running the API without a database.
type Memory struct {
	opts Options

	mu         sync.RWMutex
	seq        map[string]int
	geofences  []memGeofence
	vehicles   []models.Vehicle
	rules      []models.AlertRule
	violations []models.Violation
	alerts     []models.AlertMessage
	latest     map[string]models.Location      // vehicle id -> newest position
	inside     map[string][]models.GeofenceRef // vehicle id -> current geofences
}

type memGeofence struct {
	models.Geofence
	polygon *geo.Polygon
}

func NewMemory(opts Options) *Memory {
	return &Memory{
		opts:   opts,
		seq:    map[string]int{},
		latest: map[string]models.Location{},
		inside: map[string][]models.GeofenceRef{},
	}
}

func (m *Memory) nextID(prefix string) string {
	m.seq[prefix]++
	return fmt.Sprintf("%s_%d", prefix, m.seq[prefix])
}

func paginate[T any](items []T, page Page) []T {
	if page.Offset >= len(items) {
		return []T{}
	}
	end := page.Offset + page.Limit
	if page.Limit <= 0 || end > len(items) {
		end = len(items)
	}
	return append([]T{}, items[page.Offset:end]...)
}

func (m *Memory) CreateGeofence(_ context.Context, in NewGeofence) (models.Geofence, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := models.Geofence{
		ID:          m.nextID("geo"),
		Name:        in.Name,
		Description: in.Description,
		Coordinates: in.Polygon.Coordinates(),
		Category:    in.Category,
		Status:      models.StatusActive,
		CreatedAt:   time.Now().UTC(),
	}
	m.geofences = append(m.geofences, memGeofence{Geofence: g, polygon: in.Polygon})
	return g, nil
}

func (m *Memory) ListGeofences(_ context.Context, category string, page Page) ([]models.Geofence, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []models.Geofence
	for _, g := range m.geofences {
		if category == "" || g.Category == category {
			out = append(out, g.Geofence)
		}
	}
	return paginate(out, page), len(out), nil
}

func (m *Memory) CreateVehicle(_ context.Context, in NewVehicle) (models.Vehicle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range m.vehicles {
		if v.VehicleNumber == in.VehicleNumber {
			return models.Vehicle{}, fmt.Errorf("vehicle number %q %w", in.VehicleNumber, ErrConflict)
		}
	}
	v := models.Vehicle{
		ID:            m.nextID("veh"),
		VehicleNumber: in.VehicleNumber,
		DriverName:    in.DriverName,
		VehicleType:   in.VehicleType,
		Phone:         in.Phone,
		Status:        models.StatusActive,
		CreatedAt:     time.Now().UTC(),
	}
	m.vehicles = append(m.vehicles, v)
	return v, nil
}

func (m *Memory) ListVehicles(_ context.Context, page Page) ([]models.Vehicle, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return paginate(m.vehicles, page), len(m.vehicles), nil
}

func (m *Memory) findVehicle(id string) (models.Vehicle, bool) {
	for _, v := range m.vehicles {
		if v.ID == id {
			return v, true
		}
	}
	return models.Vehicle{}, false
}

func (m *Memory) findGeofence(id string) (models.Geofence, bool) {
	for _, g := range m.geofences {
		if g.ID == id {
			return g.Geofence, true
		}
	}
	return models.Geofence{}, false
}

func (m *Memory) RecordLocation(_ context.Context, upd models.LocationUpdate) (models.LocationResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	vehicle, ok := m.findVehicle(upd.VehicleID)
	if !ok {
		return models.LocationResult{}, fmt.Errorf("vehicle %q %w", upd.VehicleID, ErrNotFound)
	}

	previous := m.inside[vehicle.ID]
	if last, seen := m.latest[vehicle.ID]; seen && upd.Timestamp.Before(last.Timestamp) {
		return models.LocationResult{CurrentGeofences: previous, Stale: true}, nil
	}
	m.latest[vehicle.ID] = models.Location{Latitude: upd.Latitude, Longitude: upd.Longitude, Timestamp: upd.Timestamp}

	current := []models.GeofenceRef{}
	for _, g := range m.geofences {
		if g.Status == models.StatusActive && g.polygon.Contains(upd.Latitude, upd.Longitude) {
			current = append(current, models.GeofenceRef{ID: g.ID, Name: g.Name, Category: g.Category})
		}
	}
	m.inside[vehicle.ID] = current

	result := models.LocationResult{CurrentGeofences: current}
	for _, t := range diffMembership(previous, current) {
		m.violations = append(m.violations, models.Violation{
			ID:               m.nextID("viol"),
			VehicleID:        vehicle.ID,
			VehicleNumber:    vehicle.VehicleNumber,
			GeofenceID:       t.Geofence.ID,
			GeofenceName:     t.Geofence.Name,
			GeofenceCategory: t.Geofence.Category,
			EventType:        t.EventType,
			Latitude:         upd.Latitude,
			Longitude:        upd.Longitude,
			Timestamp:        upd.Timestamp,
		})
		if !m.opts.isDefaultAlert(t) && !m.hasMatchingRule(vehicle.ID, t) {
			continue
		}
		alert := models.AlertMessage{
			EventID:   m.nextID("evt"),
			EventType: t.EventType,
			Timestamp: upd.Timestamp,
			Vehicle:   models.AlertVehicle{VehicleID: vehicle.ID, VehicleNumber: vehicle.VehicleNumber, DriverName: vehicle.DriverName},
			Geofence:  models.AlertGeofence{GeofenceID: t.Geofence.ID, GeofenceName: t.Geofence.Name, Category: t.Geofence.Category},
			Location:  models.AlertLocation{Latitude: upd.Latitude, Longitude: upd.Longitude},
		}
		m.alerts = append(m.alerts, alert)
		result.Alerts = append(result.Alerts, alert)
	}
	return result, nil
}

func (m *Memory) hasMatchingRule(vehicleID string, t transition) bool {
	for _, r := range m.rules {
		if r.Status != models.StatusActive || r.GeofenceID != t.Geofence.ID {
			continue
		}
		if r.VehicleID != nil && *r.VehicleID != vehicleID {
			continue
		}
		if ruleCovers(r.EventType, t.EventType) {
			return true
		}
	}
	return false
}

func (m *Memory) GetVehicleStatus(_ context.Context, vehicleID string) (models.VehicleStatus, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	vehicle, ok := m.findVehicle(vehicleID)
	if !ok {
		return models.VehicleStatus{}, fmt.Errorf("vehicle %q %w", vehicleID, ErrNotFound)
	}
	status := models.VehicleStatus{Vehicle: vehicle, CurrentGeofences: m.inside[vehicleID]}
	if loc, seen := m.latest[vehicleID]; seen {
		status.Location = &loc
	}
	return status, nil
}

func (m *Memory) CreateAlertRule(_ context.Context, in NewAlertRule) (models.AlertRule, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	geofence, ok := m.findGeofence(in.GeofenceID)
	if !ok {
		return models.AlertRule{}, false, fmt.Errorf("geofence %q %w", in.GeofenceID, ErrNotFound)
	}
	var vehicleNumber *string
	if in.VehicleID != nil {
		vehicle, ok := m.findVehicle(*in.VehicleID)
		if !ok {
			return models.AlertRule{}, false, fmt.Errorf("vehicle %q %w", *in.VehicleID, ErrNotFound)
		}
		vehicleNumber = &vehicle.VehicleNumber
	}

	for _, r := range m.rules {
		sameVehicle := (r.VehicleID == nil && in.VehicleID == nil) ||
			(r.VehicleID != nil && in.VehicleID != nil && *r.VehicleID == *in.VehicleID)
		if r.GeofenceID == in.GeofenceID && sameVehicle && r.EventType == in.EventType {
			return r, false, nil
		}
	}

	rule := models.AlertRule{
		AlertID:       m.nextID("alert"),
		GeofenceID:    geofence.ID,
		GeofenceName:  geofence.Name,
		VehicleID:     in.VehicleID,
		VehicleNumber: vehicleNumber,
		EventType:     in.EventType,
		Status:        models.StatusActive,
		CreatedAt:     time.Now().UTC(),
	}
	m.rules = append(m.rules, rule)
	return rule, true, nil
}

func (m *Memory) ListAlertRules(_ context.Context, filter AlertRuleFilter, page Page) ([]models.AlertRule, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []models.AlertRule
	for _, r := range m.rules {
		if filter.GeofenceID != "" && r.GeofenceID != filter.GeofenceID {
			continue
		}
		if filter.VehicleID != "" && (r.VehicleID == nil || *r.VehicleID != filter.VehicleID) {
			continue
		}
		out = append(out, r)
	}
	return paginate(out, page), len(out), nil
}

func (m *Memory) DeleteAlertRule(_ context.Context, alertID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, r := range m.rules {
		if r.AlertID == alertID {
			m.rules = append(m.rules[:i], m.rules[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("alert %q %w", alertID, ErrNotFound)
}

func (m *Memory) ListViolations(_ context.Context, filter ViolationFilter, page Page) ([]models.Violation, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []models.Violation
	// Walk backwards so that events with equal timestamps stay newest first.
	for i := len(m.violations) - 1; i >= 0; i-- {
		v := m.violations[i]
		if filter.VehicleID != "" && v.VehicleID != filter.VehicleID {
			continue
		}
		if filter.GeofenceID != "" && v.GeofenceID != filter.GeofenceID {
			continue
		}
		if filter.Start != nil && v.Timestamp.Before(*filter.Start) {
			continue
		}
		if filter.End != nil && v.Timestamp.After(*filter.End) {
			continue
		}
		out = append(out, v)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Timestamp.After(out[j].Timestamp) })
	return paginate(out, page), len(out), nil
}

func (m *Memory) ListAlertHistory(_ context.Context, page Page) ([]models.AlertMessage, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]models.AlertMessage, 0, len(m.alerts))
	for i := len(m.alerts) - 1; i >= 0; i-- {
		out = append(out, m.alerts[i])
	}
	return paginate(out, page), len(out), nil
}

func (m *Memory) Ping(context.Context) error { return nil }

func (m *Memory) Close() {}
