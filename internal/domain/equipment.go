package domain

import (
	"math"
	"time"
)

// EquipmentType identifies the kind of field device.
type EquipmentType string

const (
	EquipWindSolarStation EquipmentType = "wind_solar_station" // 风电光伏场站
	EquipBatteryCabin     EquipmentType = "battery_cabin"      // 储能电池舱
	EquipConverter        EquipmentType = "converter"          // 构网型储能变流器
)

// TeamType distinguishes inspection teams from repair teams.
type TeamType string

const (
	TeamInspection TeamType = "inspection" // 巡检班组
	TeamRepair     TeamType = "repair"     // 抢修班组
)

// TeamStatus indicates whether a team is available for assignment.
type TeamStatus string

const (
	TeamIdle TeamStatus = "idle"
	TeamBusy TeamStatus = "busy"
)

// Location is a geographic coordinate pair (WGS-84 degrees).
type Location struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Equipment represents a monitored field device.
type Equipment struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Type        EquipmentType `json:"type"`
	Location    Location      `json:"location"`
	CabinNumber string        `json:"cabin_number,omitempty"`

	// Calibration bookkeeping. LastCalibratedAt is the day the calibration was
	// carried out; CalibrationDue is derived from it and is what the inspection
	// plan is built on.
	LastCalibratedAt *time.Time `json:"last_calibrated_at,omitempty"`
	CalibrationDue   *time.Time `json:"calibration_due,omitempty"`
}

// Team represents an inspection or repair crew.
type Team struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Type           TeamType   `json:"type"`
	Location       Location   `json:"location"`
	Status         TeamStatus `json:"status"`
	CurrentOrderID string     `json:"current_order_id,omitempty"`
}

// Distance returns the great-circle distance between two locations in
// kilometres using the haversine formula.
func Distance(a, b Location) float64 {
	const earthRadiusKm = 6371.0
	dLat := toRad(b.Lat - a.Lat)
	dLon := toRad(b.Lng - a.Lng)
	lat1 := toRad(a.Lat)
	lat2 := toRad(b.Lat)
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
	return earthRadiusKm * c
}

func toRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}

// MarkBusy assigns the team to a work order and sets status to busy.
func (t *Team) MarkBusy(orderID string) {
	t.Status = TeamBusy
	t.CurrentOrderID = orderID
}

// MarkIdle releases the team from its current assignment.
func (t *Team) MarkIdle() {
	t.Status = TeamIdle
	t.CurrentOrderID = ""
}
