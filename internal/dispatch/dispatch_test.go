package dispatch

import (
	"testing"

	"ejina-gridops/internal/domain"
	"ejina-gridops/internal/store"
)

func TestFindNearestIdleTeam(t *testing.T) {
	s := store.New("")
	// Three inspection teams at varying distances from the equipment.
	_ = s.SaveTeam(&domain.Team{
		ID: "T-FAR", Name: "Far Team", Type: domain.TeamInspection,
		Location: domain.Location{Lat: 42.0000, Lng: 101.1000}, Status: domain.TeamIdle,
	})
	_ = s.SaveTeam(&domain.Team{
		ID: "T-NEAR", Name: "Near Team", Type: domain.TeamInspection,
		Location: domain.Location{Lat: 41.9550, Lng: 101.0680}, Status: domain.TeamIdle,
	})
	_ = s.SaveTeam(&domain.Team{
		ID: "T-MID", Name: "Mid Team", Type: domain.TeamInspection,
		Location: domain.Location{Lat: 41.9570, Lng: 101.0700}, Status: domain.TeamIdle,
	})
	// A busy team that should be excluded.
	_ = s.SaveTeam(&domain.Team{
		ID: "T-BUSY", Name: "Busy Team", Type: domain.TeamInspection,
		Location: domain.Location{Lat: 41.9541, Lng: 101.0671}, Status: domain.TeamBusy,
	})
	// A repair team that should be excluded.
	_ = s.SaveTeam(&domain.Team{
		ID: "T-REP", Name: "Repair Team", Type: domain.TeamRepair,
		Location: domain.Location{Lat: 41.9540, Lng: 101.0670}, Status: domain.TeamIdle,
	})

	d := New(s)
	eqLoc := domain.Location{Lat: 41.9547, Lng: 101.0675}

	team, err := d.FindNearestIdleTeam(eqLoc, domain.TeamInspection)
	if err != nil {
		t.Fatalf("find nearest: %v", err)
	}
	if team.ID != "T-NEAR" {
		t.Errorf("nearest team = %s, want T-NEAR", team.ID)
	}

	// Assign the team and verify it becomes busy.
	if err := d.AssignTeam("T-NEAR", "WO-1"); err != nil {
		t.Fatalf("assign: %v", err)
	}
	assigned, _ := s.GetTeam("T-NEAR")
	if assigned.Status != domain.TeamBusy || assigned.CurrentOrderID != "WO-1" {
		t.Errorf("team not marked busy: %+v", assigned)
	}

	// Next nearest should now be T-MID.
	team2, _ := d.FindNearestIdleTeam(eqLoc, domain.TeamInspection)
	if team2.ID != "T-MID" {
		t.Errorf("second nearest = %s, want T-MID", team2.ID)
	}

	// Release the team.
	if err := d.ReleaseTeam("T-NEAR"); err != nil {
		t.Fatalf("release: %v", err)
	}
	released, _ := s.GetTeam("T-NEAR")
	if released.Status != domain.TeamIdle {
		t.Errorf("team not released: %+v", released)
	}
}

func TestNoIdleTeam(t *testing.T) {
	s := store.New("")
	// Only a repair team, no inspection teams.
	_ = s.SaveTeam(&domain.Team{
		ID: "T-R", Type: domain.TeamRepair,
		Location: domain.Location{Lat: 41.95, Lng: 101.06}, Status: domain.TeamIdle,
	})

	d := New(s)
	_, err := d.FindNearestIdleTeam(domain.Location{Lat: 41.95, Lng: 101.06}, domain.TeamInspection)
	if err == nil {
		t.Fatal("expected error when no idle inspection teams available")
	}

	// Assign to a busy team should fail.
	_ = s.SaveTeam(&domain.Team{
		ID: "T-B", Type: domain.TeamInspection,
		Location: domain.Location{Lat: 41.95, Lng: 101.06}, Status: domain.TeamBusy,
	})
	if err := d.AssignTeam("T-B", "WO-X"); err == nil {
		t.Error("expected error assigning busy team")
	}
}
