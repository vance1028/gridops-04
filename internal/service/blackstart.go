package service

import (
	"fmt"
	"log"
	"time"

	"ejina-gridops/internal/domain"
	"ejina-gridops/internal/store"
)

// BlackStartCoordinator manages black-start drill lifecycle and the
// suspension/resumption of regular inspection work orders that conflict
// with active drills on the same storage cabin.
type BlackStartCoordinator struct {
	store *store.Store
	relay *NotifyRelay
}

// NewBlackStartCoordinator creates a coordinator backed by the given store, with
// the relay every outbound notification passes through.
func NewBlackStartCoordinator(s *store.Store, relay *NotifyRelay) *BlackStartCoordinator {
	return &BlackStartCoordinator{store: s, relay: relay}
}

// StartDrill begins a black-start drill on the given cabin. All active
// regular (normal-severity) inspection work orders on that cabin are
// suspended and recorded for automatic resumption when the drill ends.
// Urgent and critical orders are not suspended because they may be part
// of the emergency response itself.
func (c *BlackStartCoordinator) StartDrill(cabinNumber string) (domain.BlackStartDrill, error) {
	if cabinNumber == "" {
		return domain.BlackStartDrill{}, fmt.Errorf("%w: cabin number required", domain.ErrInvalidArgument)
	}
	if _, ok := c.store.GetActiveDrillByCabin(cabinNumber); ok {
		return domain.BlackStartDrill{}, fmt.Errorf("drill already active for cabin %s", cabinNumber)
	}

	drill := &domain.BlackStartDrill{
		ID:          nextID("DR"),
		CabinNumber: cabinNumber,
		State:       domain.DrillActive,
		StartedAt:   time.Now(),
	}

	// Suspend conflicting regular inspection orders.
	orders := c.store.ListWorkOrdersByCabin(cabinNumber)
	for _, wo := range orders {
		if wo.Severity != domain.SeverityNormal {
			continue // urgent/critical may proceed during drill
		}
		if err := c.store.UpdateWorkOrder(wo.ID, func(w *domain.WorkOrder) error {
			return w.Suspend()
		}); err != nil {
			log.Printf("suspend order %s for drill: %v", wo.ID, err)
			continue
		}
		drill.AddSuspendedOrder(wo.ID)
	}

	if err := c.store.SaveDrill(drill); err != nil {
		return domain.BlackStartDrill{}, err
	}

	c.relay.Publish(domain.Notification{
		ID:          nextID("NTF"),
		Type:        domain.NotifyBlackStart,
		Message:     fmt.Sprintf("黑启动演练开始: cabin=%s suspended_orders=%d", cabinNumber, len(drill.SuspendedOrders)),
		CabinNumber: cabinNumber,
	})

	log.Printf("black-start drill %s started on cabin %s, suspended %d orders", drill.ID, cabinNumber, len(drill.SuspendedOrders))
	return *drill, nil
}

// StopDrill ends a drill and automatically resumes all work orders that
// were suspended for it.
func (c *BlackStartCoordinator) StopDrill(drillID string) error {
	drill, err := c.store.GetDrill(drillID)
	if err != nil {
		return err
	}
	if !drill.IsActive() {
		return fmt.Errorf("%w: drill %s is not active", domain.ErrInvalidTransition, drillID)
	}

	now := time.Now()
	if err := c.store.UpdateDrill(drillID, func(d *domain.BlackStartDrill) error {
		d.State = domain.DrillCompleted
		d.EndedAt = &now
		return nil
	}); err != nil {
		return err
	}

	// Resume suspended orders.
	resumed := 0
	for _, orderID := range drill.SuspendedOrders {
		if err := c.store.UpdateWorkOrder(orderID, func(w *domain.WorkOrder) error {
			return w.Resume()
		}); err != nil {
			log.Printf("resume order %s after drill: %v", orderID, err)
			continue
		}
		resumed++
	}

	c.relay.Publish(domain.Notification{
		ID:          nextID("NTF"),
		Type:        domain.NotifyBlackStart,
		Message:     fmt.Sprintf("黑启动演练结束: cabin=%s resumed_orders=%d", drill.CabinNumber, resumed),
		CabinNumber: drill.CabinNumber,
	})

	log.Printf("black-start drill %s stopped, resumed %d orders", drillID, resumed)
	return nil
}
