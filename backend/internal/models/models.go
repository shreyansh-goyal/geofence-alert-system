// Package models holds the domain types shared by the store, the API and the
// real-time hub. JSON tags follow the assessment's API contract exactly.
package models

import "time"

// Geofence categories.
const (
	CategoryDeliveryZone   = "delivery_zone"
	CategoryRestrictedZone = "restricted_zone"
	CategoryTollZone       = "toll_zone"
	CategoryCustomerArea   = "customer_area"
)

// Event types. EventBoth is only valid on alert rules.
const (
	EventEntry = "entry"
	EventExit  = "exit"
	EventBoth  = "both"
)

const StatusActive = "active"

// ValidCategory reports whether c is one of the supported geofence categories.
func ValidCategory(c string) bool {
	switch c {
	case CategoryDeliveryZone, CategoryRestrictedZone, CategoryTollZone, CategoryCustomerArea:
		return true
	}
	return false
}

// ValidRuleEventType reports whether e can be used on an alert rule.
func ValidRuleEventType(e string) bool {
	return e == EventEntry || e == EventExit || e == EventBoth
}

// Geofence is a closed polygon. Coordinates are [latitude, longitude] pairs
// and the first and last pair are identical.
type Geofence struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Coordinates [][2]float64 `json:"coordinates"`
	Category    string       `json:"category"`
	Status      string       `json:"status"`
	CreatedAt   time.Time    `json:"created_at"`
}

type Vehicle struct {
	ID            string    `json:"id"`
	VehicleNumber string    `json:"vehicle_number"`
	DriverName    string    `json:"driver_name"`
	VehicleType   string    `json:"vehicle_type"`
	Phone         string    `json:"phone"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// AlertRule says "notify me when this vehicle (or any vehicle, when VehicleID
// is nil) triggers this event type on this geofence".
type AlertRule struct {
	AlertID       string    `json:"alert_id"`
	GeofenceID    string    `json:"geofence_id"`
	GeofenceName  string    `json:"geofence_name"`
	VehicleID     *string   `json:"vehicle_id"`
	VehicleNumber *string   `json:"vehicle_number"`
	EventType     string    `json:"event_type"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

// Violation is one recorded geofence entry or exit.
type Violation struct {
	ID               string    `json:"id"`
	VehicleID        string    `json:"vehicle_id"`
	VehicleNumber    string    `json:"vehicle_number"`
	GeofenceID       string    `json:"geofence_id"`
	GeofenceName     string    `json:"geofence_name"`
	GeofenceCategory string    `json:"geofence_category"`
	EventType        string    `json:"event_type"`
	Latitude         float64   `json:"latitude"`
	Longitude        float64   `json:"longitude"`
	Timestamp        time.Time `json:"timestamp"`
}

// GeofenceRef is the short form of a geofence used in location responses.
type GeofenceRef struct {
	ID       string
	Name     string
	Category string
}

// Location is a recorded vehicle position.
type Location struct {
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	Timestamp time.Time `json:"timestamp"`
}

// LocationUpdate is the input to Store.RecordLocation.
type LocationUpdate struct {
	VehicleID string
	Latitude  float64
	Longitude float64
	Timestamp time.Time
}

// LocationResult is what a location update produced.
type LocationResult struct {
	// CurrentGeofences are the geofences the vehicle is inside after the update.
	CurrentGeofences []GeofenceRef
	// Alerts are the alerts raised by this update, already persisted and
	// ready to be pushed to real-time subscribers.
	Alerts []AlertMessage
	// Stale is true when the update was older than the vehicle's latest known
	// position. It is kept in the history but does not change geofence state.
	Stale bool
}

// VehicleStatus is a vehicle's latest position and geofence membership.
type VehicleStatus struct {
	Vehicle          Vehicle
	Location         *Location
	CurrentGeofences []GeofenceRef
}

// AlertMessage is the payload broadcast to real-time subscribers.
type AlertMessage struct {
	EventID   string        `json:"event_id"`
	EventType string        `json:"event_type"`
	Timestamp time.Time     `json:"timestamp"`
	Vehicle   AlertVehicle  `json:"vehicle"`
	Geofence  AlertGeofence `json:"geofence"`
	Location  AlertLocation `json:"location"`
}

type AlertVehicle struct {
	VehicleID     string `json:"vehicle_id"`
	VehicleNumber string `json:"vehicle_number"`
	DriverName    string `json:"driver_name"`
}

type AlertGeofence struct {
	GeofenceID   string `json:"geofence_id"`
	GeofenceName string `json:"geofence_name"`
	Category     string `json:"category"`
}

type AlertLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}
