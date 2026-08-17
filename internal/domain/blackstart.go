package domain

import "time"

// DrillState represents the lifecycle of a black-start drill.
type DrillState string

const (
	DrillActive    DrillState = "active"
	DrillCompleted DrillState = "completed"
)

// BlackStartDrill represents a black-start exercise targeting one or more
// storage cabins. While active, regular inspection work on the same cabin
// is suspended and automatically resumed when the drill completes.
type BlackStartDrill struct {
	ID              string     `json:"id"`
	CabinNumber     string     `json:"cabin_number"`
	State           DrillState `json:"state"`
	StartedAt       time.Time  `json:"started_at"`
	EndedAt         *time.Time `json:"ended_at,omitempty"`
	SuspendedOrders []string   `json:"suspended_orders,omitempty"`
}

// IsActive reports whether the drill is currently in progress.
func (d *BlackStartDrill) IsActive() bool {
	return d.State == DrillActive
}

// AddSuspendedOrder records a work-order ID that was suspended for this drill.
func (d *BlackStartDrill) AddSuspendedOrder(orderID string) {
	for _, id := range d.SuspendedOrders {
		if id == orderID {
			return
		}
	}
	d.SuspendedOrders = append(d.SuspendedOrders, orderID)
}
