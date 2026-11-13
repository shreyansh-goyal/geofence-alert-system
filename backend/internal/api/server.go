// Package api is the HTTP layer: routing, validation and response shaping.
package api

import (
	"net/http"

	"geofence-api/internal/models"
	"geofence-api/internal/store"
)

// AlertPublisher delivers alerts to real-time subscribers without blocking.
type AlertPublisher interface {
	Publish(alert models.AlertMessage)
	ServeWS(w http.ResponseWriter, r *http.Request)
	Connected() int
}

// Options configure the HTTP layer.
type Options struct {
	OriginAllowed  func(origin string) bool
	APIKey         string
	RateLimitRPS   float64
	RateLimitBurst int
	TrustProxy     bool
}

// Server holds the dependencies of the HTTP handlers.
type Server struct {
	store store.Store
	hub   AlertPublisher
}

// NewHandler builds the complete HTTP handler for the API.
func NewHandler(st store.Store, hub AlertPublisher, opts Options) http.Handler {
	s := &Server{store: st, hub: hub}

	var locationLimiter *rateLimiter
	if opts.RateLimitRPS > 0 {
		locationLimiter = newRateLimiter(opts.RateLimitRPS, opts.RateLimitBurst, opts.TrustProxy)
	}
	if opts.OriginAllowed == nil {
		opts.OriginAllowed = func(string) bool { return true }
	}

	mux := http.NewServeMux()

	// Endpoints required by the assessment.
	mux.HandleFunc("POST /geofences", s.createGeofence)
	mux.HandleFunc("GET /geofences", s.listGeofences)
	mux.HandleFunc("POST /vehicles", s.createVehicle)
	mux.HandleFunc("GET /vehicles", s.listVehicles)
	mux.HandleFunc("POST /vehicles/location", locationLimiter.limit(s.updateLocation))
	mux.HandleFunc("GET /vehicles/location/{vehicle_id}", s.getVehicleLocation)
	mux.HandleFunc("POST /alerts/configure", s.configureAlert)
	mux.HandleFunc("GET /alerts", s.listAlerts)
	mux.HandleFunc("GET /violations/history", s.listViolations)
	mux.HandleFunc("GET /ws/alerts", hub.ServeWS)

	// Additions that support the frontend and operations.
	mux.HandleFunc("DELETE /alerts/{alert_id}", s.deleteAlert)
	mux.HandleFunc("GET /alerts/history", s.listAlertHistory)
	mux.HandleFunc("GET /health", s.health)

	// Unknown paths and wrong methods still answer in the API's JSON shape.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, http.StatusNotFound, "no such endpoint: "+r.Method+" "+r.URL.Path)
	})

	return chain(mux,
		withTiming,
		withLogging,
		withRecovery,
		withCORS(opts.OriginAllowed),
		withAPIKey(opts.APIKey),
	)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeJSON(w, r, http.StatusServiceUnavailable, map[string]any{"status": "unavailable", "error": "database is not reachable"})
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"status": "ok", "websocket_clients": s.hub.Connected()})
}
