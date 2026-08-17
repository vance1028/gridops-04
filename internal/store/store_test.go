package store

import (
	"path/filepath"
	"testing"

	"ejina-gridops/internal/domain"
)

func TestStoreWorkOrderCRUD(t *testing.T) {
	s := New("")
	wo := &domain.WorkOrder{
		ID:          "WO-TEST-1",
		EquipmentID: "EQ-1",
		State:       domain.StateCreated,
	}
	if err := s.SaveWorkOrder(wo); err != nil {
		t.Fatalf("save: %v", err)
	}

	got, err := s.GetWorkOrder("WO-TEST-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ID != "WO-TEST-1" || got.State != domain.StateCreated {
		t.Errorf("unexpected work order: %+v", got)
	}

	// Update via UpdateWorkOrder.
	if err := s.UpdateWorkOrder("WO-TEST-1", func(w *domain.WorkOrder) error {
		return w.Transition(domain.StateDispatched)
	}); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ = s.GetWorkOrder("WO-TEST-1")
	if got.State != domain.StateDispatched {
		t.Errorf("state after update = %s, want dispatched", got.State)
	}

	// List.
	wo2 := &domain.WorkOrder{ID: "WO-TEST-2", State: domain.StateCreated}
	_ = s.SaveWorkOrder(wo2)
	list := s.ListWorkOrders()
	if len(list) != 2 {
		t.Errorf("list length = %d, want 2", len(list))
	}

	// List by state.
	dispatched := s.ListWorkOrdersByState(domain.StateDispatched)
	if len(dispatched) != 1 {
		t.Errorf("dispatched count = %d, want 1", len(dispatched))
	}

	// Not found.
	if _, err := s.GetWorkOrder("NONEXISTENT"); err == nil {
		t.Error("expected error for nonexistent work order")
	}
}

func TestStorePersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")

	// Write data.
	s1 := New(path)
	_ = s1.SaveEquipment(&domain.Equipment{ID: "EQ-P1", Type: domain.EquipBatteryCabin, CabinNumber: "CAB-1"})
	_ = s1.SaveTeam(&domain.Team{ID: "T-P1", Type: domain.TeamInspection, Status: domain.TeamIdle})
	_ = s1.SaveWorkOrder(&domain.WorkOrder{ID: "WO-P1", State: domain.StateCreated})
	_ = s1.AddNotification(domain.Notification{ID: "NTF-1", Type: "test"})

	// Load into a fresh store.
	s2 := New(path)
	if err := s2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	eq, err := s2.GetEquipment("EQ-P1")
	if err != nil {
		t.Fatalf("get equipment after load: %v", err)
	}
	if eq.CabinNumber != "CAB-1" {
		t.Errorf("cabin = %s, want CAB-1", eq.CabinNumber)
	}

	team, err := s2.GetTeam("T-P1")
	if err != nil {
		t.Fatalf("get team after load: %v", err)
	}
	if team.Status != domain.TeamIdle {
		t.Errorf("team status = %s, want idle", team.Status)
	}

	wo, err := s2.GetWorkOrder("WO-P1")
	if err != nil {
		t.Fatalf("get work order after load: %v", err)
	}
	if wo.State != domain.StateCreated {
		t.Errorf("work order state = %s, want created", wo.State)
	}

	notifications := s2.ListNotifications()
	if len(notifications) != 1 {
		t.Errorf("notifications count = %d, want 1", len(notifications))
	}

	// Loading from nonexistent file should succeed with empty store.
	s3 := New(filepath.Join(dir, "nonexistent.json"))
	if err := s3.Load(); err != nil {
		t.Fatalf("load nonexistent: %v", err)
	}
}

func TestStoreTeamAndDrillOps(t *testing.T) {
	s := New("")

	// Teams.
	_ = s.SaveTeam(&domain.Team{ID: "T1", Type: domain.TeamInspection, Status: domain.TeamIdle})
	_ = s.SaveTeam(&domain.Team{ID: "T2", Type: domain.TeamRepair, Status: domain.TeamBusy})
	_ = s.SaveTeam(&domain.Team{ID: "T3", Type: domain.TeamInspection, Status: domain.TeamIdle})

	idle := s.ListIdleTeamsByType(domain.TeamInspection)
	if len(idle) != 2 {
		t.Errorf("idle inspection teams = %d, want 2", len(idle))
	}

	// Update team.
	if err := s.UpdateTeam("T1", func(tm *domain.Team) error {
		tm.MarkBusy("WO-X")
		return nil
	}); err != nil {
		t.Fatalf("update team: %v", err)
	}
	t1, _ := s.GetTeam("T1")
	if t1.Status != domain.TeamBusy || t1.CurrentOrderID != "WO-X" {
		t.Errorf("team not updated correctly: %+v", t1)
	}

	// Drills.
	drill := &domain.BlackStartDrill{
		ID:          "DR-1",
		CabinNumber: "CAB-99",
		State:       domain.DrillActive,
	}
	_ = s.SaveDrill(drill)

	active, ok := s.GetActiveDrillByCabin("CAB-99")
	if !ok {
		t.Fatal("expected active drill for CAB-99")
	}
	if active.ID != "DR-1" {
		t.Errorf("drill id = %s, want DR-1", active.ID)
	}

	if _, ok := s.GetActiveDrillByCabin("CAB-OTHER"); ok {
		t.Error("did not expect active drill for other cabin")
	}
}
