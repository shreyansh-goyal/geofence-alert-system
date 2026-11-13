package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"geofence-api/internal/models"
	"geofence-api/internal/realtime"
	"geofence-api/internal/store"
)

type testAPI struct {
	t      *testing.T
	server *httptest.Server
}

func newTestAPI(t *testing.T, opts Options) *testAPI {
	t.Helper()
	hub := realtime.NewHub(nil)
	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)

	st := store.NewMemory(store.Options{AlertOnRestrictedEntry: true})
	server := httptest.NewServer(NewHandler(st, hub, opts))
	t.Cleanup(func() {
		cancel()
		server.Close()
	})
	return &testAPI{t: t, server: server}
}

// call sends a request and decodes the JSON response. It fails the test if
// the response has no valid time_ns field, since every response must.
func (a *testAPI) call(method, path string, body any) (int, map[string]any) {
	a.t.Helper()
	var reader *bytes.Reader
	if raw, ok := body.(string); ok {
		reader = bytes.NewReader([]byte(raw))
	} else {
		encoded, _ := json.Marshal(body)
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequest(method, a.server.URL+path, reader)
	if err != nil {
		a.t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()

	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		a.t.Fatalf("%s %s: response is not JSON: %v", method, path, err)
	}
	ns, ok := out["time_ns"].(string)
	if !ok {
		a.t.Fatalf("%s %s: time_ns missing or not a string: %v", method, path, out)
	}
	if n, err := strconv.ParseInt(ns, 10, 64); err != nil || n <= 0 {
		a.t.Fatalf("%s %s: time_ns = %q, want a positive integer", method, path, ns)
	}
	return resp.StatusCode, out
}

func (a *testAPI) mustCreate(path string, body any) map[string]any {
	a.t.Helper()
	status, out := a.call(http.MethodPost, path, body)
	if status != http.StatusCreated {
		a.t.Fatalf("POST %s: status %d, body %v", path, status, out)
	}
	return out
}

func (a *testAPI) move(vehicleID string, lat, lng float64, ts string) []any {
	a.t.Helper()
	status, out := a.call(http.MethodPost, "/vehicles/location", map[string]any{
		"vehicle_id": vehicleID, "latitude": lat, "longitude": lng, "timestamp": ts,
	})
	if status != http.StatusOK || out["location_updated"] != true {
		a.t.Fatalf("location update: status %d, body %v", status, out)
	}
	return out["current_geofences"].([]any)
}

func squareAround(lat, lng float64) [][]float64 {
	return [][]float64{
		{lat - 0.01, lng - 0.01}, {lat + 0.01, lng - 0.01}, {lat + 0.01, lng + 0.01}, {lat - 0.01, lng + 0.01}, {lat - 0.01, lng - 0.01},
	}
}

func geofenceBody(name, category string, lat, lng float64) map[string]any {
	return map[string]any{"name": name, "description": "test", "category": category, "coordinates": squareAround(lat, lng)}
}

func vehicleBody(number string) map[string]any {
	return map[string]any{"vehicle_number": number, "driver_name": "John Doe", "vehicle_type": "truck", "phone": "+1234567890"}
}

func TestEntryExitFlowWithWebSocketAlerts(t *testing.T) {
	a := newTestAPI(t, Options{})

	depot := a.mustCreate("/geofences", geofenceBody("Depot", models.CategoryDeliveryZone, 10, 10))["id"].(string)
	restricted := a.mustCreate("/geofences", geofenceBody("No-go", models.CategoryRestrictedZone, 20, 20))["id"].(string)
	vehicle := a.mustCreate("/vehicles", vehicleBody("KA-01-AB-1234"))["id"].(string)
	if depot != "geo_1" || vehicle != "veh_1" {
		t.Fatalf("unexpected ids: %s %s", depot, vehicle)
	}

	// Alert on both entry and exit of the depot for this vehicle only.
	rule := a.mustCreate("/alerts/configure", map[string]any{"geofence_id": depot, "vehicle_id": vehicle, "event_type": "both"})
	if rule["alert_id"] != "alert_1" || rule["status"] != "active" {
		t.Fatalf("unexpected rule: %v", rule)
	}
	// Configuring the same rule again returns the existing one.
	if status, again := a.call(http.MethodPost, "/alerts/configure", map[string]any{"geofence_id": depot, "vehicle_id": vehicle, "event_type": "both"}); status != http.StatusOK || again["alert_id"] != "alert_1" {
		t.Fatalf("duplicate rule: status %d, body %v", status, again)
	}

	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(a.server.URL, "http")+"/ws/alerts", nil)
	if err != nil {
		t.Fatalf("websocket dial: %v", err)
	}
	defer ws.Close()
	// Wait until the hub has registered the client before triggering alerts.
	waitFor(t, func() bool {
		_, health := a.call(http.MethodGet, "/health", nil)
		return health["websocket_clients"] == float64(1)
	})
	nextAlert := func() models.AlertMessage {
		t.Helper()
		ws.SetReadDeadline(time.Now().Add(2 * time.Second))
		var msg models.AlertMessage
		if err := ws.ReadJSON(&msg); err != nil {
			t.Fatalf("expected an alert on the websocket: %v", err)
		}
		return msg
	}

	// 1. Outside everything: no geofences, no events.
	if got := a.move(vehicle, 0, 0, "2025-01-15T10:00:00Z"); len(got) != 0 {
		t.Fatalf("expected no geofences, got %v", got)
	}

	// 2. Into the depot: entry event and alert.
	got := a.move(vehicle, 10, 10, "2025-01-15T10:05:00Z")
	if len(got) != 1 || got[0].(map[string]any)["geofence_id"] != depot || got[0].(map[string]any)["status"] != "inside" {
		t.Fatalf("expected to be inside the depot, got %v", got)
	}
	alert := nextAlert()
	if alert.EventType != "entry" || alert.Geofence.GeofenceID != depot || alert.Vehicle.VehicleNumber != "KA-01-AB-1234" ||
		alert.Vehicle.DriverName != "John Doe" || alert.Location.Latitude != 10 || alert.EventID != "evt_1" {
		t.Fatalf("unexpected entry alert: %+v", alert)
	}

	// 3. Moving within the depot: no new event.
	a.move(vehicle, 10.001, 10.001, "2025-01-15T10:06:00Z")

	// 4. An older, late-arriving position must not change state.
	if got := a.move(vehicle, 0, 0, "2025-01-15T09:00:00Z"); len(got) != 1 {
		t.Fatalf("stale update changed geofence state: %v", got)
	}

	// 5. Straight into the restricted zone: exit from depot (rule) and
	// entry into the restricted zone (built-in alert, no rule configured).
	a.move(vehicle, 20, 20, "2025-01-15T10:10:00Z")
	first, second := nextAlert(), nextAlert()
	if first.EventType != "entry" || first.Geofence.GeofenceID != restricted || first.Geofence.Category != models.CategoryRestrictedZone {
		t.Fatalf("unexpected restricted entry alert: %+v", first)
	}
	if second.EventType != "exit" || second.Geofence.GeofenceID != depot {
		t.Fatalf("unexpected depot exit alert: %+v", second)
	}

	// Current status endpoint.
	status, loc := a.call(http.MethodGet, "/vehicles/location/"+vehicle, nil)
	current := loc["current_location"].(map[string]any)
	fences := loc["current_geofences"].([]any)
	if status != http.StatusOK || current["latitude"] != float64(20) || current["timestamp"] != "2025-01-15T10:10:00Z" ||
		len(fences) != 1 || fences[0].(map[string]any)["category"] != models.CategoryRestrictedZone {
		t.Fatalf("unexpected vehicle status: %v", loc)
	}

	// History: three events, newest first.
	_, history := a.call(http.MethodGet, "/violations/history?vehicle_id="+vehicle, nil)
	violations := history["violations"].([]any)
	if history["total_count"] != float64(3) || len(violations) != 3 {
		t.Fatalf("expected 3 violations, got %v", history)
	}
	if oldest := violations[2].(map[string]any); oldest["event_type"] != "entry" || oldest["geofence_id"] != depot || oldest["timestamp"] != "2025-01-15T10:05:00Z" {
		t.Fatalf("unexpected oldest violation: %v", oldest)
	}

	// Filters and pagination.
	_, filtered := a.call(http.MethodGet, "/violations/history?geofence_id="+restricted+"&start_date=2025-01-15T10:10:00Z&end_date=2025-01-15", nil)
	if filtered["total_count"] != float64(1) {
		t.Fatalf("expected 1 filtered violation, got %v", filtered)
	}
	_, paged := a.call(http.MethodGet, "/violations/history?limit=2&offset=2", nil)
	if len(paged["violations"].([]any)) != 1 || paged["total_count"] != float64(3) {
		t.Fatalf("unexpected page: %v", paged)
	}

	// Stored alerts are available after the fact.
	_, stored := a.call(http.MethodGet, "/alerts/history", nil)
	if stored["total_count"] != float64(3) {
		t.Fatalf("expected 3 stored alerts, got %v", stored)
	}

	// Rule listing with names, then delete.
	_, rules := a.call(http.MethodGet, "/alerts?vehicle_id="+vehicle, nil)
	listed := rules["alerts"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["geofence_name"] != "Depot" || listed[0].(map[string]any)["vehicle_number"] != "KA-01-AB-1234" {
		t.Fatalf("unexpected rules: %v", rules)
	}
	if status, _ := a.call(http.MethodDelete, "/alerts/alert_1", nil); status != http.StatusOK {
		t.Fatalf("delete rule: status %d", status)
	}
	if status, _ := a.call(http.MethodDelete, "/alerts/alert_1", nil); status != http.StatusNotFound {
		t.Fatalf("second delete: status %d, want 404", status)
	}
}

func TestEventWithoutRuleRaisesNoAlert(t *testing.T) {
	a := newTestAPI(t, Options{})
	a.mustCreate("/geofences", geofenceBody("Customer", models.CategoryCustomerArea, 5, 5))
	vehicle := a.mustCreate("/vehicles", vehicleBody("V-1"))["id"].(string)

	a.move(vehicle, 5, 5, "2025-01-15T10:00:00Z")

	_, history := a.call(http.MethodGet, "/violations/history", nil)
	_, alerts := a.call(http.MethodGet, "/alerts/history", nil)
	if history["total_count"] != float64(1) || alerts["total_count"] != float64(0) {
		t.Fatalf("want 1 event and 0 alerts, got %v and %v", history["total_count"], alerts["total_count"])
	}
}

func TestValidation(t *testing.T) {
	a := newTestAPI(t, Options{})
	vehicle := a.mustCreate("/vehicles", vehicleBody("V-1"))["id"].(string)
	geofence := a.mustCreate("/geofences", geofenceBody("Zone", models.CategoryTollZone, 1, 1))["id"].(string)

	open := geofenceBody("Open", models.CategoryTollZone, 1, 1)
	open["coordinates"] = [][]float64{{0, 0}, {0, 1}, {1, 1}, {1, 0}}

	tests := []struct {
		name, method, path string
		body               any
		want               int
	}{
		{"malformed json", "POST", "/geofences", `{"name":`, 400},
		{"geofence without name", "POST", "/geofences", geofenceBody("", models.CategoryTollZone, 1, 1), 400},
		{"geofence bad category", "POST", "/geofences", geofenceBody("X", "parking", 1, 1), 400},
		{"geofence not closed", "POST", "/geofences", open, 400},
		{"geofence latitude out of range", "POST", "/geofences", geofenceBody("X", models.CategoryTollZone, 95, 1), 400},
		{"geofence filter bad category", "GET", "/geofences?category=nope", nil, 400},
		{"vehicle missing phone", "POST", "/vehicles", map[string]any{"vehicle_number": "V-2", "driver_name": "A", "vehicle_type": "car"}, 400},
		{"vehicle duplicate number", "POST", "/vehicles", vehicleBody("V-1"), 409},
		{"location unknown vehicle", "POST", "/vehicles/location", map[string]any{"vehicle_id": "veh_999", "latitude": 1, "longitude": 1, "timestamp": "2025-01-15T10:00:00Z"}, 404},
		{"location missing latitude", "POST", "/vehicles/location", map[string]any{"vehicle_id": vehicle, "longitude": 1, "timestamp": "2025-01-15T10:00:00Z"}, 400},
		{"location longitude out of range", "POST", "/vehicles/location", map[string]any{"vehicle_id": vehicle, "latitude": 1, "longitude": 181, "timestamp": "2025-01-15T10:00:00Z"}, 400},
		{"location bad timestamp", "POST", "/vehicles/location", map[string]any{"vehicle_id": vehicle, "latitude": 1, "longitude": 1, "timestamp": "yesterday"}, 400},
		{"location status unknown vehicle", "GET", "/vehicles/location/veh_999", nil, 404},
		{"alert bad event type", "POST", "/alerts/configure", map[string]any{"geofence_id": geofence, "event_type": "enter"}, 400},
		{"alert unknown geofence", "POST", "/alerts/configure", map[string]any{"geofence_id": "geo_999", "event_type": "entry"}, 404},
		{"alert unknown vehicle", "POST", "/alerts/configure", map[string]any{"geofence_id": geofence, "vehicle_id": "veh_999", "event_type": "entry"}, 404},
		{"history bad limit", "GET", "/violations/history?limit=abc", nil, 400},
		{"history bad date", "GET", "/violations/history?start_date=jan", nil, 400},
		{"unknown route", "GET", "/nope", nil, 404},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, out := a.call(tt.method, tt.path, tt.body)
			if status != tt.want {
				t.Fatalf("status = %d, want %d (body %v)", status, tt.want, out)
			}
			if msg, _ := out["error"].(string); msg == "" {
				t.Fatalf("expected an error message, got %v", out)
			}
		})
	}

	// A vehicle that has never reported has a null location, not an error.
	status, out := a.call("GET", "/vehicles/location/"+vehicle, nil)
	if status != 200 || out["current_location"] != nil || len(out["current_geofences"].([]any)) != 0 {
		t.Fatalf("unexpected status for a vehicle without location: %d %v", status, out)
	}

	// A rule without vehicle_id applies to all vehicles.
	rule := a.mustCreate("/alerts/configure", map[string]any{"geofence_id": geofence, "event_type": "entry"})
	if rule["vehicle_id"] != nil {
		t.Fatalf("expected vehicle_id null, got %v", rule["vehicle_id"])
	}
}

func TestListFiltersAndLimits(t *testing.T) {
	a := newTestAPI(t, Options{})
	a.mustCreate("/geofences", geofenceBody("A", models.CategoryDeliveryZone, 1, 1))
	a.mustCreate("/geofences", geofenceBody("B", models.CategoryTollZone, 2, 2))
	a.mustCreate("/geofences", geofenceBody("C", models.CategoryTollZone, 3, 3))

	_, all := a.call("GET", "/geofences", nil)
	_, tolls := a.call("GET", "/geofences?category=toll_zone", nil)
	_, page := a.call("GET", "/geofences?limit=1&offset=1", nil)
	if len(all["geofences"].([]any)) != 3 || len(tolls["geofences"].([]any)) != 2 {
		t.Fatalf("unexpected geofence lists: %v / %v", all, tolls)
	}
	if got := page["geofences"].([]any); len(got) != 1 || got[0].(map[string]any)["name"] != "B" || page["total_count"] != float64(3) {
		t.Fatalf("unexpected page: %v", page)
	}
	if coords := all["geofences"].([]any)[0].(map[string]any)["coordinates"].([]any); len(coords) != 5 {
		t.Fatalf("coordinates not returned as sent: %v", coords)
	}

	_, empty := a.call("GET", "/vehicles", nil)
	if list, ok := empty["vehicles"].([]any); !ok || len(list) != 0 {
		t.Fatalf("empty list must be [], got %v", empty["vehicles"])
	}
}

func TestAPIKey(t *testing.T) {
	a := newTestAPI(t, Options{APIKey: "secret"})

	if status, _ := a.call("GET", "/vehicles", nil); status != http.StatusUnauthorized {
		t.Fatalf("without key: status %d, want 401", status)
	}
	if status, _ := a.call("GET", "/vehicles?api_key=secret", nil); status != http.StatusOK {
		t.Fatalf("with key: status %d, want 200", status)
	}
	if status, _ := a.call("GET", "/health", nil); status != http.StatusOK {
		t.Fatalf("health must not need a key: status %d", status)
	}
}

func TestLocationRateLimit(t *testing.T) {
	a := newTestAPI(t, Options{RateLimitRPS: 1, RateLimitBurst: 3})
	vehicle := a.mustCreate("/vehicles", vehicleBody("V-1"))["id"].(string)

	limited := 0
	for i := 0; i < 10; i++ {
		status, _ := a.call("POST", "/vehicles/location", map[string]any{
			"vehicle_id": vehicle, "latitude": 1, "longitude": 1, "timestamp": fmt.Sprintf("2025-01-15T10:00:%02dZ", i),
		})
		if status == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited < 6 {
		t.Fatalf("expected most of 10 rapid requests to be limited with burst 3, got %d", limited)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
