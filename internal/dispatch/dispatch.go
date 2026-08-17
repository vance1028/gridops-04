package dispatch

import (
	"fmt"
	"math"

	"ejina-gridops/internal/domain"
	"ejina-gridops/internal/store"
)

// Dispatcher selects the nearest idle team for a given location and team
// type using great-circle distance.
type Dispatcher struct {
	store *store.Store
}

// New creates a Dispatcher backed by the given store.
func New(s *store.Store) *Dispatcher {
	return &Dispatcher{store: s}
}

// FindNearestIdleTeam returns the closest idle team of the requested type
// to the given location. Returns an error if no idle team is available.
func (d *Dispatcher) FindNearestIdleTeam(loc domain.Location, teamType domain.TeamType) (domain.Team, error) {
	teams := d.store.ListIdleTeamsByType(teamType)
	if len(teams) == 0 {
		return domain.Team{}, fmt.Errorf("no idle %s teams available", teamType)
	}
	nearest := teams[0]
	minDist := math.MaxFloat64
	for _, t := range teams {
		dist := domain.Distance(loc, t.Location)
		if dist < minDist {
			minDist = dist
			nearest = t
		}
	}
	return nearest, nil
}

// AssignTeam marks the team busy and records the order assignment.
func (d *Dispatcher) AssignTeam(teamID, orderID string) error {
	return d.store.UpdateTeam(teamID, func(t *domain.Team) error {
		if t.Status != domain.TeamIdle {
			return fmt.Errorf("team %s is not idle (status=%s)", teamID, t.Status)
		}
		t.MarkBusy(orderID)
		return nil
	})
}

// ReleaseTeam marks the team idle, releasing it from its current order.
func (d *Dispatcher) ReleaseTeam(teamID string) error {
	return d.store.UpdateTeam(teamID, func(t *domain.Team) error {
		t.MarkIdle()
		return nil
	})
}
