package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"ejina-gridops/internal/config"
	"ejina-gridops/internal/dispatch"
	"ejina-gridops/internal/domain"
	"ejina-gridops/internal/store"
)

// EscalationMonitor is a background task that watches for critical work
// orders that have not been accepted within the configured timeout. When
// the deadline elapses, the order is re-dispatched to the nearest backup
// repair team and the county emergency duty office is notified.
type EscalationMonitor struct {
	store      *store.Store
	dispatcher *dispatch.Dispatcher
	cfg        *config.Config
	coord      *BlackStartCoordinator
	relay      *NotifyRelay
	interval   time.Duration
	timeout    time.Duration
}

// NewEscalationMonitor creates a monitor with intervals derived from cfg, with
// the relay every outbound notification passes through.
func NewEscalationMonitor(s *store.Store, d *dispatch.Dispatcher, cfg *config.Config, coord *BlackStartCoordinator, relay *NotifyRelay) *EscalationMonitor {
	interval := time.Duration(cfg.Dispatch.CheckIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 10 * time.Second
	}
	timeout := time.Duration(cfg.Dispatch.EscalationTimeoutMinutes) * time.Minute
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	return &EscalationMonitor{
		store:      s,
		dispatcher: d,
		cfg:        cfg,
		coord:      coord,
		relay:      relay,
		interval:   interval,
		timeout:    timeout,
	}
}

// Run starts the monitoring loop until ctx is cancelled.
func (m *EscalationMonitor) Run(ctx context.Context) {
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	log.Printf("escalation monitor started: interval=%s timeout=%s", m.interval, m.timeout)
	for {
		select {
		case <-ctx.Done():
			log.Println("escalation monitor stopped")
			return
		case <-ticker.C:
			m.checkOnce(ctx)
		}
	}
}

// checkOnce scans for timed-out critical orders and escalates them.
func (m *EscalationMonitor) checkOnce(ctx context.Context) {
	orders := m.store.ListWorkOrdersByState(domain.StateDispatched)
	for _, wo := range orders {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if wo.Severity != domain.SeverityCritical {
			continue
		}
		if wo.DispatchedAt == nil {
			continue
		}
		if time.Since(*wo.DispatchedAt) < m.timeout {
			continue
		}
		if err := m.escalate(wo); err != nil {
			log.Printf("escalation failed for %s: %v", wo.ID, err)
		}
	}
}

// escalate re-dispatches a timed-out critical order to the nearest backup
// repair team and records a notification to the emergency duty office.
func (m *EscalationMonitor) escalate(wo domain.WorkOrder) error {
	eq, err := m.store.GetEquipment(wo.EquipmentID)
	if err != nil {
		return fmt.Errorf("lookup equipment: %w", err)
	}
	backup, err := m.dispatcher.FindNearestIdleTeam(eq.Location, domain.TeamRepair)
	if err != nil {
		return fmt.Errorf("find backup team: %w", err)
	}

	// Release the original inspection team if still assigned.
	if wo.TeamID != "" {
		_ = m.dispatcher.ReleaseTeam(wo.TeamID)
	}

	now := time.Now()
	if err := m.store.UpdateWorkOrder(wo.ID, func(w *domain.WorkOrder) error {
		// Re-check state inside the lock to avoid races.
		if w.State != domain.StateDispatched {
			return nil // already accepted or changed
		}
		if err := advance(w, domain.StateEscalated, now); err != nil {
			return err
		}
		w.BackupTeamID = backup.ID
		w.Escalated = true
		w.EscalatedAt = &now
		return nil
	}); err != nil {
		return err
	}

	// Assign backup team.
	if err := m.dispatcher.AssignTeam(backup.ID, wo.ID); err != nil {
		return fmt.Errorf("assign backup team: %w", err)
	}

	// Notify the county emergency duty office.
	m.relay.Publish(domain.Notification{
		ID:          nextID("NTF"),
		Type:        domain.NotifyEmergencyDuty,
		Message:     fmt.Sprintf("特急工单 %s 无人接单，已转派抢修班组 %s", wo.ID, backup.Name),
		WorkOrderID: wo.ID,
	})

	log.Printf("escalated critical order %s to backup team %s", wo.ID, backup.Name)
	return nil
}

// SetTimeout overrides the escalation timeout. Intended for testing.
func (m *EscalationMonitor) SetTimeout(d time.Duration) {
	m.timeout = d
}

// CheckOnce runs a single escalation-check cycle. Intended for testing.
func (m *EscalationMonitor) CheckOnce(ctx context.Context) {
	m.checkOnce(ctx)
}
