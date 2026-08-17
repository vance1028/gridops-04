package domain

import (
	"testing"
)

func TestClassifySeverity(t *testing.T) {
	tests := []struct {
		name     string
		report   FaultReport
		expected Severity
	}{
		{
			name:     "voltage minor",
			report:   FaultReport{FaultType: FaultVoltageOver, VoltageDeviationPct: 5.0},
			expected: SeverityNormal,
		},
		{
			name:     "voltage urgent",
			report:   FaultReport{FaultType: FaultVoltageOver, VoltageDeviationPct: 10.0},
			expected: SeverityUrgent,
		},
		{
			name:     "voltage critical",
			report:   FaultReport{FaultType: FaultVoltageOver, VoltageDeviationPct: 18.0},
			expected: SeverityCritical,
		},
		{
			name:     "temperature minor",
			report:   FaultReport{FaultType: FaultTemperatureOver, TemperatureExcess: 5.0},
			expected: SeverityNormal,
		},
		{
			name:     "temperature urgent",
			report:   FaultReport{FaultType: FaultTemperatureOver, TemperatureExcess: 12.0},
			expected: SeverityUrgent,
		},
		{
			name:     "temperature critical",
			report:   FaultReport{FaultType: FaultTemperatureOver, TemperatureExcess: 25.0},
			expected: SeverityCritical,
		},
		{
			name:     "comm minor",
			report:   FaultReport{FaultType: FaultCommInterrupt, CommInterruptMinutes: 5},
			expected: SeverityNormal,
		},
		{
			name:     "comm urgent",
			report:   FaultReport{FaultType: FaultCommInterrupt, CommInterruptMinutes: 15},
			expected: SeverityUrgent,
		},
		{
			name:     "comm critical",
			report:   FaultReport{FaultType: FaultCommInterrupt, CommInterruptMinutes: 45},
			expected: SeverityCritical,
		},
		{
			name:     "boundary voltage urgent",
			report:   FaultReport{FaultType: FaultVoltageOver, VoltageDeviationPct: 8.0},
			expected: SeverityUrgent,
		},
		{
			name:     "boundary voltage critical",
			report:   FaultReport{FaultType: FaultVoltageOver, VoltageDeviationPct: 15.0},
			expected: SeverityCritical,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClassifySeverity(tt.report)
			if got != tt.expected {
				t.Errorf("ClassifySeverity() = %s, want %s", got, tt.expected)
			}
		})
	}
}

func TestWorkOrderTransition(t *testing.T) {
	wo := &WorkOrder{ID: "WO-1", State: StateCreated}

	transitions := []WorkOrderState{
		StateDispatched,
		StateAccepted,
		StatePartsCollected,
		StateDisposing,
		StateDataSubmitted,
		StateReviewed,
		StateClosed,
	}
	for _, target := range transitions {
		if err := wo.Transition(target); err != nil {
			t.Fatalf("transition to %s: %v", target, err)
		}
	}
	if !wo.IsTerminal() {
		t.Error("expected terminal state after full lifecycle")
	}
}

func TestWorkOrderInvalidTransition(t *testing.T) {
	wo := &WorkOrder{ID: "WO-2", State: StateCreated}

	// Cannot jump from Created directly to Accepted.
	if err := wo.Transition(StateAccepted); err == nil {
		t.Error("expected error transitioning created -> accepted")
	}

	// Cannot transition from a terminal state.
	wo.State = StateClosed
	if err := wo.Transition(StateReviewed); err == nil {
		t.Error("expected error transitioning closed -> reviewed")
	}

	// Cannot transition from suspended state via Transition().
	wo.State = StateSuspended
	wo.PreviousState = StateAccepted
	if err := wo.Transition(StatePartsCollected); err == nil {
		t.Error("expected error transitioning suspended -> parts_collected via Transition()")
	}
}

func TestWorkOrderSuspendResume(t *testing.T) {
	wo := &WorkOrder{ID: "WO-3", State: StateAccepted}

	// Suspend.
	if err := wo.Suspend(); err != nil {
		t.Fatalf("suspend: %v", err)
	}
	if wo.State != StateSuspended {
		t.Errorf("after suspend state = %s, want suspended", wo.State)
	}
	if wo.PreviousState != StateAccepted {
		t.Errorf("previous state = %s, want accepted", wo.PreviousState)
	}

	// Double suspend is a no-op.
	if err := wo.Suspend(); err != nil {
		t.Fatalf("double suspend: %v", err)
	}

	// Resume.
	if err := wo.Resume(); err != nil {
		t.Fatalf("resume: %v", err)
	}
	if wo.State != StateAccepted {
		t.Errorf("after resume state = %s, want accepted", wo.State)
	}
	if wo.PreviousState != "" {
		t.Errorf("after resume previous state = %s, want empty", wo.PreviousState)
	}

	// Cannot resume a non-suspended order.
	if err := wo.Resume(); err == nil {
		t.Error("expected error resuming non-suspended order")
	}

	// Cannot suspend a terminal order.
	wo.State = StateClosed
	if err := wo.Suspend(); err == nil {
		t.Error("expected error suspending terminal order")
	}
}

func TestSeverityRequiresAutoDispatch(t *testing.T) {
	if SeverityNormal.RequiresAutoDispatch() {
		t.Error("normal should not require auto dispatch")
	}
	if !SeverityUrgent.RequiresAutoDispatch() {
		t.Error("urgent should require auto dispatch")
	}
	if !SeverityCritical.RequiresAutoDispatch() {
		t.Error("critical should require auto dispatch")
	}
}

func TestDistance(t *testing.T) {
	// Ejina Banner area coordinates.
	loc1 := Location{Lat: 41.9547, Lng: 101.0675}
	loc2 := Location{Lat: 41.9550, Lng: 101.0680}
	d := Distance(loc1, loc2)
	if d <= 0 {
		t.Errorf("distance should be positive, got %f", d)
	}
	if d > 1.0 {
		t.Errorf("distance between nearby points should be < 1 km, got %f", d)
	}

	// Same point → zero.
	if d0 := Distance(loc1, loc1); d0 != 0 {
		t.Errorf("distance to self should be 0, got %f", d0)
	}

	// Far apart.
	far := Location{Lat: 42.0000, Lng: 101.1000}
	dFar := Distance(loc1, far)
	if dFar <= d {
		t.Errorf("far point should be farther than near point: far=%f near=%f", dFar, d)
	}
}
