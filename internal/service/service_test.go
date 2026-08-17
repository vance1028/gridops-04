package service

import (
	"context"
	"testing"
	"time"

	"ejina-gridops/internal/config"
	"ejina-gridops/internal/dispatch"
	"ejina-gridops/internal/domain"
	"ejina-gridops/internal/store"
)

// newTestService creates a fully wired service with seeded equipment, teams,
// and parts for testing. The escalation timeout is set very short so tests
// can exercise the escalation path quickly.
func newTestService() *Service {
	cfg := config.Default()
	cfg.Dispatch.EscalationTimeoutMinutes = 30
	cfg.Dispatch.CheckIntervalSeconds = 10

	st := store.New("")
	parts := store.NewPartsInventory()
	disp := dispatch.New(st)
	svc := New(st, parts, disp, cfg)

	// Equipment.
	_, _ = svc.RegisterEquipment(RegisterEquipmentInput{
		ID: "EQ-CAB-01", Name: "Cabin 1", Type: domain.EquipBatteryCabin,
		Lat: 41.9547, Lng: 101.0675, CabinNumber: "CAB-01",
	})
	_, _ = svc.RegisterEquipment(RegisterEquipmentInput{
		ID: "EQ-CAB-02", Name: "Cabin 2", Type: domain.EquipBatteryCabin,
		Lat: 41.9550, Lng: 101.0680, CabinNumber: "CAB-02",
	})

	// Teams.
	_, _ = svc.RegisterTeam(RegisterTeamInput{
		ID: "INSP-01", Name: "Inspection 1", Type: domain.TeamInspection,
		Lat: 41.9540, Lng: 101.0670,
	})
	_, _ = svc.RegisterTeam(RegisterTeamInput{
		ID: "REP-01", Name: "Repair 1", Type: domain.TeamRepair,
		Lat: 41.9530, Lng: 101.0660,
	})

	// Parts.
	_ = svc.RegisterParts("CAB-01", "BCU_MODULE", 5)
	_ = svc.RegisterParts("CAB-01", "THERMAL_SENSOR", 10)

	return svc
}

func TestCreateWorkOrderAutoDispatch(t *testing.T) {
	svc := newTestService()

	// Urgent order should be auto-dispatched.
	wo, err := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:         "EQ-CAB-01",
		FaultType:           domain.FaultVoltageOver,
		VoltageDeviationPct: 10.0, // urgent
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if wo.Severity != domain.SeverityUrgent {
		t.Errorf("severity = %s, want urgent", wo.Severity)
	}
	if wo.State != domain.StateDispatched {
		t.Errorf("state = %s, want dispatched", wo.State)
	}
	if wo.TeamID != "INSP-01" {
		t.Errorf("team = %s, want INSP-01", wo.TeamID)
	}
	if wo.DispatchedAt == nil {
		t.Error("dispatched_at should be set")
	}

	// Normal order should NOT be auto-dispatched.
	wo2, _ := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:         "EQ-CAB-01",
		FaultType:           domain.FaultVoltageOver,
		VoltageDeviationPct: 5.0, // normal
	})
	if wo2.Severity != domain.SeverityNormal {
		t.Errorf("severity = %s, want normal", wo2.Severity)
	}
	if wo2.State != domain.StateCreated {
		t.Errorf("state = %s, want created (no auto-dispatch)", wo2.State)
	}
	if wo2.TeamID != "" {
		t.Errorf("team = %s, want empty (no dispatch)", wo2.TeamID)
	}
}

func TestFullWorkflow(t *testing.T) {
	svc := newTestService()

	wo, _ := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:       "EQ-CAB-01",
		FaultType:         domain.FaultTemperatureOver,
		TemperatureExcess: 12.0, // urgent
	})

	// Accept.
	if err := svc.AcceptWorkOrder(wo.ID, "INSP-01"); err != nil {
		t.Fatalf("accept: %v", err)
	}

	// Collect parts.
	parts := map[string]int{"BCU_MODULE": 2, "THERMAL_SENSOR": 1}
	if err := svc.CollectParts(wo.ID, "INSP-01", parts); err != nil {
		t.Fatalf("collect parts: %v", err)
	}
	// Verify parts were locked.
	if av := svc.parts.Available("CAB-01", "BCU_MODULE"); av != 3 {
		t.Errorf("BCU_MODULE available = %d, want 3", av)
	}

	// Start disposal.
	if err := svc.StartDisposal(wo.ID, "INSP-01"); err != nil {
		t.Fatalf("start disposal: %v", err)
	}

	// Submit data.
	if err := svc.SubmitData(wo.ID, "INSP-01", "voltage=380V temp=45C", "replaced BCU module, normal operation restored"); err != nil {
		t.Fatalf("submit data: %v", err)
	}

	// Review (approved).
	if err := svc.ReviewWorkOrder(wo.ID, true, "data verified, disposal correct"); err != nil {
		t.Fatalf("review: %v", err)
	}

	// Close.
	if err := svc.CloseWorkOrder(wo.ID); err != nil {
		t.Fatalf("close: %v", err)
	}

	// Verify final state.
	final, _ := svc.GetWorkOrder(wo.ID)
	if final.State != domain.StateClosed {
		t.Errorf("final state = %s, want closed", final.State)
	}
	if final.CompletedAt == nil {
		t.Error("completed_at should be set")
	}

	// Verify parts confirmed (permanently consumed).
	if av := svc.parts.Available("CAB-01", "BCU_MODULE"); av != 3 {
		t.Errorf("BCU_MODULE available after close = %d, want 3", av)
	}

	// Verify team released.
	team, _ := svc.store.GetTeam("INSP-01")
	if team.Status != domain.TeamIdle {
		t.Errorf("team status = %s, want idle", team.Status)
	}
}

func TestEscalation(t *testing.T) {
	svc := newTestService()

	// Set very short timeout for testing.
	svc.monitor.SetTimeout(50 * time.Millisecond)
	svc.monitor.interval = 20 * time.Millisecond

	// Create a critical order — auto-dispatched to inspection team.
	wo, err := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:         "EQ-CAB-01",
		FaultType:           domain.FaultVoltageOver,
		VoltageDeviationPct: 20.0, // critical
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if wo.Severity != domain.SeverityCritical {
		t.Fatalf("severity = %s, want critical", wo.Severity)
	}

	// Do NOT accept — wait for timeout.
	time.Sleep(100 * time.Millisecond)

	// Trigger escalation check.
	svc.monitor.CheckOnce(context.Background())

	// Verify escalated.
	updated, _ := svc.GetWorkOrder(wo.ID)
	if updated.State != domain.StateEscalated {
		t.Errorf("state = %s, want escalated", updated.State)
	}
	if !updated.Escalated {
		t.Error("escalated flag should be true")
	}
	if updated.BackupTeamID != "REP-01" {
		t.Errorf("backup team = %s, want REP-01", updated.BackupTeamID)
	}

	// Verify emergency duty notification was created.
	notifications := svc.ListNotifications()
	foundEmergency := false
	for _, n := range notifications {
		if n.Type == domain.NotifyEmergencyDuty && n.WorkOrderID == wo.ID {
			foundEmergency = true
		}
	}
	if !foundEmergency {
		t.Error("expected emergency duty notification")
	}

	// Original inspection team should be released.
	insp, _ := svc.store.GetTeam("INSP-01")
	if insp.Status != domain.TeamIdle {
		t.Errorf("inspection team status = %s, want idle after escalation", insp.Status)
	}

	// Backup repair team should be busy.
	rep, _ := svc.store.GetTeam("REP-01")
	if rep.Status != domain.TeamBusy {
		t.Errorf("repair team status = %s, want busy after escalation", rep.Status)
	}

	// Escalated order should be acceptable by the backup team.
	if err := svc.AcceptWorkOrder(wo.ID, "REP-01"); err != nil {
		t.Fatalf("accept by backup: %v", err)
	}
}

func TestBlackStartCoordination(t *testing.T) {
	svc := newTestService()

	// Create a normal-severity order for CAB-01.
	wo, err := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:         "EQ-CAB-01",
		FaultType:           domain.FaultVoltageOver,
		VoltageDeviationPct: 5.0, // normal
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Start a black-start drill on CAB-01.
	drill, err := svc.StartDrill("CAB-01")
	if err != nil {
		t.Fatalf("start drill: %v", err)
	}
	if drill.State != domain.DrillActive {
		t.Errorf("drill state = %s, want active", drill.State)
	}

	// The normal order should be suspended.
	suspended, _ := svc.GetWorkOrder(wo.ID)
	if suspended.State != domain.StateSuspended {
		t.Errorf("order state = %s, want suspended", suspended.State)
	}
	if suspended.PreviousState != domain.StateCreated {
		t.Errorf("previous state = %s, want created", suspended.PreviousState)
	}

	// Creating a new normal order during the drill should also be suspended.
	wo2, _ := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:       "EQ-CAB-01",
		FaultType:         domain.FaultTemperatureOver,
		TemperatureExcess: 5.0, // normal
	})
	wo2Check, _ := svc.GetWorkOrder(wo2.ID)
	if wo2Check.State != domain.StateSuspended {
		t.Errorf("new order during drill state = %s, want suspended", wo2Check.State)
	}

	// Stop the drill — orders should auto-resume.
	if err := svc.StopDrill(drill.ID); err != nil {
		t.Fatalf("stop drill: %v", err)
	}

	resumed1, _ := svc.GetWorkOrder(wo.ID)
	if resumed1.State != domain.StateCreated {
		t.Errorf("order 1 after drill state = %s, want created", resumed1.State)
	}
	resumed2, _ := svc.GetWorkOrder(wo2.ID)
	if resumed2.State != domain.StateCreated {
		t.Errorf("order 2 after drill state = %s, want created", resumed2.State)
	}

	// Drill should be completed.
	stopped, _ := svc.store.GetDrill(drill.ID)
	if stopped.State != domain.DrillCompleted {
		t.Errorf("drill state = %s, want completed", stopped.State)
	}
}

func TestRepairFailure(t *testing.T) {
	svc := newTestService()

	wo, _ := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:       "EQ-CAB-01",
		FaultType:         domain.FaultTemperatureOver,
		TemperatureExcess: 12.0, // urgent
	})

	_ = svc.AcceptWorkOrder(wo.ID, "INSP-01")
	_ = svc.CollectParts(wo.ID, "INSP-01", map[string]int{"BCU_MODULE": 1})
	_ = svc.StartDisposal(wo.ID, "INSP-01")

	// Fail the repair.
	review, err := svc.FailRepair(wo.ID, "BCU module replacement failed, short circuit detected")
	if err != nil {
		t.Fatalf("fail repair: %v", err)
	}

	// Verify review order created.
	if !review.IsReviewOrder {
		t.Error("review order should have IsReviewOrder=true")
	}
	if review.ParentOrderID != wo.ID {
		t.Errorf("parent order id = %s, want %s", review.ParentOrderID, wo.ID)
	}

	// Verify parent order is failed.
	parent, _ := svc.GetWorkOrder(wo.ID)
	if parent.State != domain.StateFailed {
		t.Errorf("parent state = %s, want failed", parent.State)
	}
	if parent.ReviewOrderID != review.ID {
		t.Error("parent should reference review order")
	}

	// Verify parts released (not consumed).
	if av := svc.parts.Available("CAB-01", "BCU_MODULE"); av != 5 {
		t.Errorf("BCU_MODULE available after failure = %d, want 5 (released)", av)
	}

	// Verify team released.
	team, _ := svc.store.GetTeam("INSP-01")
	if team.Status != domain.TeamIdle {
		t.Errorf("team status = %s, want idle", team.Status)
	}

	// Verify load switch notification.
	notifications := svc.ListNotifications()
	foundLoadSwitch := false
	for _, n := range notifications {
		if n.Type == domain.NotifyLoadSwitch && n.WorkOrderID == wo.ID {
			foundLoadSwitch = true
		}
	}
	if !foundLoadSwitch {
		t.Error("expected load switch notification")
	}

	// Perform load switch.
	if err := svc.SwitchLoad(wo.ID, "EQ-CAB-02"); err != nil {
		t.Fatalf("switch load: %v", err)
	}

	// Verify parent order is now closed with load switched.
	closed, _ := svc.GetWorkOrder(wo.ID)
	if closed.State != domain.StateClosed {
		t.Errorf("state after switch load = %s, want closed", closed.State)
	}
	if !closed.LoadSwitched {
		t.Error("load_switched should be true")
	}
	if closed.BackupUnitID != "EQ-CAB-02" {
		t.Errorf("backup unit = %s, want EQ-CAB-02", closed.BackupUnitID)
	}
}

func TestIdempotency(t *testing.T) {
	svc := newTestService()

	input := CreateWorkOrderInput{
		EquipmentID:         "EQ-CAB-01",
		FaultType:           domain.FaultVoltageOver,
		VoltageDeviationPct: 10.0, // urgent
		RequestID:           "REQ-UNIQUE-001",
	}

	wo1, err := svc.CreateWorkOrder(input)
	if err != nil {
		t.Fatalf("create 1: %v", err)
	}

	// Create again with the same request ID — should return the same order.
	wo2, err := svc.CreateWorkOrder(input)
	if err != nil {
		t.Fatalf("create 2: %v", err)
	}
	if wo1.ID != wo2.ID {
		t.Errorf("idempotent create returned different IDs: %s vs %s", wo1.ID, wo2.ID)
	}

	// Different request ID should create a new order.
	input.RequestID = "REQ-UNIQUE-002"
	wo3, _ := svc.CreateWorkOrder(input)
	if wo3.ID == wo1.ID {
		t.Error("different request ID should create different order")
	}
}

func TestReviewRejection(t *testing.T) {
	svc := newTestService()

	wo, _ := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:       "EQ-CAB-01",
		FaultType:         domain.FaultTemperatureOver,
		TemperatureExcess: 12.0, // urgent
	})

	_ = svc.AcceptWorkOrder(wo.ID, "INSP-01")
	_ = svc.CollectParts(wo.ID, "INSP-01", map[string]int{"THERMAL_SENSOR": 1})
	_ = svc.StartDisposal(wo.ID, "INSP-01")
	_ = svc.SubmitData(wo.ID, "INSP-01", "partial data", "inconclusive")

	// Reject the review — should go back to disposing.
	if err := svc.ReviewWorkOrder(wo.ID, false, "data incomplete, re-measure required"); err != nil {
		t.Fatalf("review reject: %v", err)
	}

	rejected, _ := svc.GetWorkOrder(wo.ID)
	if rejected.State != domain.StateDisposing {
		t.Errorf("state after rejection = %s, want disposing", rejected.State)
	}
	if rejected.ReviewApproved {
		t.Error("review_approved should be false")
	}

	// Redo: submit new data and get approved.
	_ = svc.SubmitData(wo.ID, "INSP-01", "complete data temp=42C", "replaced sensor, verified normal")
	_ = svc.ReviewWorkOrder(wo.ID, true, "verified")
	_ = svc.CloseWorkOrder(wo.ID)

	closed, _ := svc.GetWorkOrder(wo.ID)
	if closed.State != domain.StateClosed {
		t.Errorf("final state = %s, want closed", closed.State)
	}
}

func TestWrongTeamAccept(t *testing.T) {
	svc := newTestService()

	wo, _ := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID:         "EQ-CAB-01",
		FaultType:           domain.FaultVoltageOver,
		VoltageDeviationPct: 10.0, // urgent → dispatched to INSP-01
	})

	// Repair team should not be able to accept a dispatched (non-escalated) order.
	err := svc.AcceptWorkOrder(wo.ID, "REP-01")
	if err == nil {
		t.Error("expected error when wrong team accepts")
	}
}
