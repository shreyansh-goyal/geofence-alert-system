package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"geofence-api/internal/geo"
	"geofence-api/internal/models"
	"geofence-api/internal/store"
)

// List endpoints are paginated with ?limit=&offset=. The defaults are large
// enough that small deployments get everything in one call.
const (
	defaultListLimit = 100
	maxListLimit     = 1000

	defaultViolationLimit = 50
	maxViolationLimit     = 500
)

// ---- Geofences ----

type createGeofenceRequest struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Coordinates [][]float64 `json:"coordinates"`
	Category    string      `json:"category"`
}

func (s *Server) createGeofence(w http.ResponseWriter, r *http.Request) {
	var req createGeofenceRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Description = strings.TrimSpace(req.Description)

	if req.Name == "" {
		writeError(w, r, http.StatusBadRequest, "name is required")
		return
	}
	if !models.ValidCategory(req.Category) {
		writeError(w, r, http.StatusBadRequest, "category must be one of: delivery_zone, restricted_zone, toll_zone, customer_area")
		return
	}
	if req.Coordinates == nil {
		writeError(w, r, http.StatusBadRequest, "coordinates is required")
		return
	}
	polygon, err := geo.NewPolygon(req.Coordinates)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	g, err := s.store.CreateGeofence(r.Context(), store.NewGeofence{
		Name: req.Name, Description: req.Description, Category: req.Category, Polygon: polygon,
	})
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, map[string]any{"id": g.ID, "name": g.Name, "status": g.Status})
}

func (s *Server) listGeofences(w http.ResponseWriter, r *http.Request) {
	category := r.URL.Query().Get("category")
	if category != "" && !models.ValidCategory(category) {
		writeError(w, r, http.StatusBadRequest, "category must be one of: delivery_zone, restricted_zone, toll_zone, customer_area")
		return
	}
	page, err := parsePage(r, defaultListLimit, maxListLimit)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}

	geofences, total, err := s.store.ListGeofences(r.Context(), category, page)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"geofences": geofences, "total_count": total})
}

// ---- Vehicles ----

type createVehicleRequest struct {
	VehicleNumber string `json:"vehicle_number"`
	DriverName    string `json:"driver_name"`
	VehicleType   string `json:"vehicle_type"`
	Phone         string `json:"phone"`
}

func (s *Server) createVehicle(w http.ResponseWriter, r *http.Request) {
	var req createVehicleRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	fields := []struct {
		name  string
		value *string
	}{
		{"vehicle_number", &req.VehicleNumber},
		{"driver_name", &req.DriverName},
		{"vehicle_type", &req.VehicleType},
		{"phone", &req.Phone},
	}
	for _, f := range fields {
		*f.value = strings.TrimSpace(*f.value)
		if *f.value == "" {
			writeError(w, r, http.StatusBadRequest, f.name+" is required")
			return
		}
	}

	v, err := s.store.CreateVehicle(r.Context(), store.NewVehicle{
		VehicleNumber: req.VehicleNumber, DriverName: req.DriverName, VehicleType: req.VehicleType, Phone: req.Phone,
	})
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusCreated, map[string]any{"id": v.ID, "vehicle_number": v.VehicleNumber, "status": v.Status})
}

func (s *Server) listVehicles(w http.ResponseWriter, r *http.Request) {
	page, err := parsePage(r, defaultListLimit, maxListLimit)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	vehicles, total, err := s.store.ListVehicles(r.Context(), page)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"vehicles": vehicles, "total_count": total})
}

// ---- Locations ----

type updateLocationRequest struct {
	VehicleID string `json:"vehicle_id"`
	// Pointers distinguish "missing" from a legitimate 0.
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Timestamp string   `json:"timestamp"`
}

type locationGeofence struct {
	GeofenceID   string `json:"geofence_id"`
	GeofenceName string `json:"geofence_name"`
	Status       string `json:"status,omitempty"`
	Category     string `json:"category,omitempty"`
}

func (s *Server) updateLocation(w http.ResponseWriter, r *http.Request) {
	var req updateLocationRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.VehicleID = strings.TrimSpace(req.VehicleID)
	switch {
	case req.VehicleID == "":
		writeError(w, r, http.StatusBadRequest, "vehicle_id is required")
		return
	case req.Latitude == nil || req.Longitude == nil:
		writeError(w, r, http.StatusBadRequest, "latitude and longitude are required")
		return
	case req.Timestamp == "":
		writeError(w, r, http.StatusBadRequest, "timestamp is required")
		return
	}
	if err := geo.ValidCoordinate(*req.Latitude, *req.Longitude); err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	timestamp, err := time.Parse(time.RFC3339, req.Timestamp)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "timestamp must be ISO 8601, for example 2025-01-15T10:35:00Z")
		return
	}

	result, err := s.store.RecordLocation(r.Context(), models.LocationUpdate{
		VehicleID: req.VehicleID, Latitude: *req.Latitude, Longitude: *req.Longitude, Timestamp: timestamp.UTC(),
	})
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	// Publish only queues the alert; the hub goroutine does the network
	// writes, so slow WebSocket clients never delay this response.
	for _, alert := range result.Alerts {
		s.hub.Publish(alert)
	}

	current := make([]locationGeofence, 0, len(result.CurrentGeofences))
	for _, g := range result.CurrentGeofences {
		current = append(current, locationGeofence{GeofenceID: g.ID, GeofenceName: g.Name, Status: "inside"})
	}
	writeJSON(w, r, http.StatusOK, map[string]any{
		"vehicle_id":        req.VehicleID,
		"location_updated":  true,
		"current_geofences": current,
	})
}

func (s *Server) getVehicleLocation(w http.ResponseWriter, r *http.Request) {
	status, err := s.store.GetVehicleStatus(r.Context(), r.PathValue("vehicle_id"))
	if err != nil {
		writeStoreError(w, r, err)
		return
	}

	current := make([]locationGeofence, 0, len(status.CurrentGeofences))
	for _, g := range status.CurrentGeofences {
		current = append(current, locationGeofence{GeofenceID: g.ID, GeofenceName: g.Name, Category: g.Category})
	}
	// current_location is null until the vehicle reports its first position.
	writeJSON(w, r, http.StatusOK, map[string]any{
		"vehicle_id":        status.Vehicle.ID,
		"vehicle_number":    status.Vehicle.VehicleNumber,
		"current_location":  status.Location,
		"current_geofences": current,
	})
}

// ---- Alert rules ----

type configureAlertRequest struct {
	GeofenceID string  `json:"geofence_id"`
	VehicleID  *string `json:"vehicle_id"`
	EventType  string  `json:"event_type"`
}

func (s *Server) configureAlert(w http.ResponseWriter, r *http.Request) {
	var req configureAlertRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.GeofenceID = strings.TrimSpace(req.GeofenceID)
	if req.GeofenceID == "" {
		writeError(w, r, http.StatusBadRequest, "geofence_id is required")
		return
	}
	if !models.ValidRuleEventType(req.EventType) {
		writeError(w, r, http.StatusBadRequest, "event_type must be one of: entry, exit, both")
		return
	}
	// An empty vehicle_id means the same as leaving it out: all vehicles.
	if req.VehicleID != nil {
		if trimmed := strings.TrimSpace(*req.VehicleID); trimmed == "" {
			req.VehicleID = nil
		} else {
			req.VehicleID = &trimmed
		}
	}

	rule, created, err := s.store.CreateAlertRule(r.Context(), store.NewAlertRule{
		GeofenceID: req.GeofenceID, VehicleID: req.VehicleID, EventType: req.EventType,
	})
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK
	}
	writeJSON(w, r, status, map[string]any{
		"alert_id":    rule.AlertID,
		"geofence_id": rule.GeofenceID,
		"vehicle_id":  rule.VehicleID,
		"event_type":  rule.EventType,
		"status":      rule.Status,
	})
}

func (s *Server) listAlerts(w http.ResponseWriter, r *http.Request) {
	page, err := parsePage(r, defaultListLimit, maxListLimit)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	rules, total, err := s.store.ListAlertRules(r.Context(), store.AlertRuleFilter{
		GeofenceID: q.Get("geofence_id"), VehicleID: q.Get("vehicle_id"),
	}, page)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"alerts": rules, "total_count": total})
}

func (s *Server) deleteAlert(w http.ResponseWriter, r *http.Request) {
	alertID := r.PathValue("alert_id")
	if err := s.store.DeleteAlertRule(r.Context(), alertID); err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"alert_id": alertID, "status": "deleted"})
}

func (s *Server) listAlertHistory(w http.ResponseWriter, r *http.Request) {
	page, err := parsePage(r, defaultViolationLimit, maxViolationLimit)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	alerts, total, err := s.store.ListAlertHistory(r.Context(), page)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"alerts": alerts, "total_count": total})
}

// ---- Violation history ----

func (s *Server) listViolations(w http.ResponseWriter, r *http.Request) {
	page, err := parsePage(r, defaultViolationLimit, maxViolationLimit)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, err.Error())
		return
	}
	q := r.URL.Query()
	filter := store.ViolationFilter{VehicleID: q.Get("vehicle_id"), GeofenceID: q.Get("geofence_id")}
	if filter.Start, err = parseDateParam(q.Get("start_date"), false); err != nil {
		writeError(w, r, http.StatusBadRequest, "start_date "+err.Error())
		return
	}
	if filter.End, err = parseDateParam(q.Get("end_date"), true); err != nil {
		writeError(w, r, http.StatusBadRequest, "end_date "+err.Error())
		return
	}
	if filter.Start != nil && filter.End != nil && filter.End.Before(*filter.Start) {
		writeError(w, r, http.StatusBadRequest, "end_date must not be before start_date")
		return
	}

	violations, total, err := s.store.ListViolations(r.Context(), filter, page)
	if err != nil {
		writeStoreError(w, r, err)
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"violations": violations, "total_count": total})
}

// parseDateParam accepts a full ISO 8601 timestamp or a plain date. A plain
// date used as an end bound covers that whole day.
func parseDateParam(value string, endOfDay bool) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		t = t.UTC()
		return &t, nil
	}
	if t, err := time.Parse(time.DateOnly, value); err == nil {
		if endOfDay {
			t = t.Add(24*time.Hour - time.Nanosecond)
		}
		return &t, nil
	}
	return nil, errors.New("must be ISO 8601, for example 2025-01-01T00:00:00Z")
}
