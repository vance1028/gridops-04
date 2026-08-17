package store

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"ejina-gridops/internal/domain"
)

// Store is a concurrency-safe, file-persisted in-memory repository for all
// domain entities. It uses a single mutex to serialise access.
type Store struct {
	mu            sync.Mutex
	path          string
	workOrders    map[string]*domain.WorkOrder
	equipment     map[string]*domain.Equipment
	teams         map[string]*domain.Team
	drills        map[string]*domain.BlackStartDrill
	notifications []domain.Notification
}

// New creates a Store that optionally persists snapshots to path. If path
// is empty, persistence is disabled (useful for tests).
func New(path string) *Store {
	return &Store{
		path:       path,
		workOrders: make(map[string]*domain.WorkOrder),
		equipment:  make(map[string]*domain.Equipment),
		teams:      make(map[string]*domain.Team),
		drills:     make(map[string]*domain.BlackStartDrill),
	}
}

// snapshot is the on-disk JSON representation.
type snapshot struct {
	WorkOrders    []domain.WorkOrder       `json:"work_orders"`
	Equipment     []domain.Equipment       `json:"equipment"`
	Teams         []domain.Team            `json:"teams"`
	Drills        []domain.BlackStartDrill `json:"drills"`
	Notifications []domain.Notification    `json:"notifications"`
}

// Load reads the persisted snapshot from disk if one exists.
func (s *Store) Load() error {
	if s.path == "" {
		return nil
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read snapshot %s: %w", s.path, err)
	}
	var snap snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		return fmt.Errorf("unmarshal snapshot: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range snap.WorkOrders {
		w := snap.WorkOrders[i]
		s.workOrders[w.ID] = &w
	}
	for i := range snap.Equipment {
		e := snap.Equipment[i]
		s.equipment[e.ID] = &e
	}
	for i := range snap.Teams {
		t := snap.Teams[i]
		s.teams[t.ID] = &t
	}
	for i := range snap.Drills {
		d := snap.Drills[i]
		s.drills[d.ID] = &d
	}
	s.notifications = snap.Notifications
	return nil
}

// saveLocked writes a snapshot atomically (temp file + rename). Caller must
// hold s.mu.
func (s *Store) saveLocked() error {
	if s.path == "" {
		return nil
	}
	snap := snapshot{
		WorkOrders:    s.collectWorkOrdersLocked(),
		Equipment:     s.collectEquipmentLocked(),
		Teams:         s.collectTeamsLocked(),
		Drills:        s.collectDrillsLocked(),
		Notifications: s.notifications,
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write temp snapshot: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("rename snapshot: %w", err)
	}
	return nil
}

// Save persists the current state to disk.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveLocked()
}

// ---------------------------------------------------------------------------
// WorkOrder operations
// ---------------------------------------------------------------------------

// SaveWorkOrder inserts or replaces a work order and persists.
func (s *Store) SaveWorkOrder(w *domain.WorkOrder) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workOrders[w.ID] = w
	return s.saveLocked()
}

// GetWorkOrder returns a copy of the work order with the given ID.
func (s *Store) GetWorkOrder(id string) (domain.WorkOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.workOrders[id]
	if !ok {
		return domain.WorkOrder{}, fmt.Errorf("%w: work order %s", domain.ErrNotFound, id)
	}
	return *w, nil
}

// UpdateWorkOrder atomically loads the work order, applies fn to the stored
// pointer, and persists. fn must not return the pointer outside its scope.
func (s *Store) UpdateWorkOrder(id string, fn func(w *domain.WorkOrder) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.workOrders[id]
	if !ok {
		return fmt.Errorf("%w: work order %s", domain.ErrNotFound, id)
	}
	if err := fn(w); err != nil {
		return err
	}
	return s.saveLocked()
}

// ListWorkOrders returns copies of all work orders.
func (s *Store) ListWorkOrders() []domain.WorkOrder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.collectWorkOrdersLocked()
}

// ListWorkOrdersByState returns work orders in the given state, in identifier
// order.
func (s *Store) ListWorkOrdersByState(state domain.WorkOrderState) []domain.WorkOrder {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]domain.WorkOrder, 0)
	for _, w := range s.workOrders {
		if w.State == state {
			result = append(result, *w)
		}
	}
	sortWorkOrders(result)
	return result
}

// ListWorkOrdersByCabin returns non-terminal work orders for a cabin, in
// identifier order.
func (s *Store) ListWorkOrdersByCabin(cabin string) []domain.WorkOrder {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]domain.WorkOrder, 0)
	for _, w := range s.workOrders {
		if w.CabinNumber == cabin && !w.IsTerminal() {
			result = append(result, *w)
		}
	}
	sortWorkOrders(result)
	return result
}

// GetWorkOrderByRequest returns a copy of a work order keyed by request ID
// (for idempotency). The lowest identifier wins, so the same history always
// answers with the same order.
func (s *Store) GetWorkOrderByRequest(reqID string) (domain.WorkOrder, bool) {
	if reqID == "" {
		return domain.WorkOrder{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var found *domain.WorkOrder
	for _, w := range s.workOrders {
		if w.RequestID != reqID {
			continue
		}
		if found == nil || w.ID < found.ID {
			found = w
		}
	}
	if found == nil {
		return domain.WorkOrder{}, false
	}
	return *found, true
}

func (s *Store) collectWorkOrdersLocked() []domain.WorkOrder {
	result := make([]domain.WorkOrder, 0, len(s.workOrders))
	for _, w := range s.workOrders {
		result = append(result, *w)
	}
	sortWorkOrders(result)
	return result
}

// sortWorkOrders puts a work-order list into identifier order. Every list this
// store hands out is sorted: a map is walked in a random order, and a response
// whose rows move around between two identical runs cannot be compared.
func sortWorkOrders(list []domain.WorkOrder) {
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
}

// ---------------------------------------------------------------------------
// Equipment operations
// ---------------------------------------------------------------------------

// SaveEquipment inserts or replaces equipment and persists.
func (s *Store) SaveEquipment(e *domain.Equipment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.equipment[e.ID] = e
	return s.saveLocked()
}

// GetEquipment returns a copy of the equipment with the given ID.
func (s *Store) GetEquipment(id string) (domain.Equipment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.equipment[id]
	if !ok {
		return domain.Equipment{}, fmt.Errorf("%w: equipment %s", domain.ErrNotFound, id)
	}
	return *e, nil
}

// ListEquipment returns copies of all equipment.
func (s *Store) ListEquipment() []domain.Equipment {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.collectEquipmentLocked()
}

func (s *Store) collectEquipmentLocked() []domain.Equipment {
	result := make([]domain.Equipment, 0, len(s.equipment))
	for _, e := range s.equipment {
		result = append(result, *e)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// ---------------------------------------------------------------------------
// Team operations
// ---------------------------------------------------------------------------

// SaveTeam inserts or replaces a team and persists.
func (s *Store) SaveTeam(t *domain.Team) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.teams[t.ID] = t
	return s.saveLocked()
}

// GetTeam returns a copy of the team with the given ID.
func (s *Store) GetTeam(id string) (domain.Team, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.teams[id]
	if !ok {
		return domain.Team{}, fmt.Errorf("%w: team %s", domain.ErrNotFound, id)
	}
	return *t, nil
}

// UpdateTeam atomically loads the team, applies fn, and persists.
func (s *Store) UpdateTeam(id string, fn func(t *domain.Team) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.teams[id]
	if !ok {
		return fmt.Errorf("%w: team %s", domain.ErrNotFound, id)
	}
	if err := fn(t); err != nil {
		return err
	}
	return s.saveLocked()
}

// ListTeams returns copies of all teams.
func (s *Store) ListTeams() []domain.Team {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.collectTeamsLocked()
}

// ListIdleTeamsByType returns idle teams of the given type, in identifier
// order, so that two teams at the same distance are always picked the same way.
func (s *Store) ListIdleTeamsByType(tt domain.TeamType) []domain.Team {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]domain.Team, 0)
	for _, t := range s.teams {
		if t.Type == tt && t.Status == domain.TeamIdle {
			result = append(result, *t)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (s *Store) collectTeamsLocked() []domain.Team {
	result := make([]domain.Team, 0, len(s.teams))
	for _, t := range s.teams {
		result = append(result, *t)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// ---------------------------------------------------------------------------
// Drill operations
// ---------------------------------------------------------------------------

// SaveDrill inserts or replaces a drill and persists.
func (s *Store) SaveDrill(d *domain.BlackStartDrill) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.drills[d.ID] = d
	return s.saveLocked()
}

// GetDrill returns a copy of the drill with the given ID.
func (s *Store) GetDrill(id string) (domain.BlackStartDrill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.drills[id]
	if !ok {
		return domain.BlackStartDrill{}, fmt.Errorf("%w: drill %s", domain.ErrNotFound, id)
	}
	return *d, nil
}

// GetActiveDrillByCabin returns the active drill for a cabin, if any. The
// lowest identifier wins, so the same history always answers with the same
// drill.
func (s *Store) GetActiveDrillByCabin(cabin string) (domain.BlackStartDrill, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found *domain.BlackStartDrill
	for _, d := range s.drills {
		if d.CabinNumber != cabin || !d.IsActive() {
			continue
		}
		if found == nil || d.ID < found.ID {
			found = d
		}
	}
	if found == nil {
		return domain.BlackStartDrill{}, false
	}
	return *found, true
}

// UpdateDrill atomically loads the drill, applies fn, and persists.
func (s *Store) UpdateDrill(id string, fn func(d *domain.BlackStartDrill) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.drills[id]
	if !ok {
		return fmt.Errorf("%w: drill %s", domain.ErrNotFound, id)
	}
	if err := fn(d); err != nil {
		return err
	}
	return s.saveLocked()
}

// ListDrills returns copies of all drills.
func (s *Store) ListDrills() []domain.BlackStartDrill {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.collectDrillsLocked()
}

func (s *Store) collectDrillsLocked() []domain.BlackStartDrill {
	result := make([]domain.BlackStartDrill, 0, len(s.drills))
	for _, d := range s.drills {
		result = append(result, *d)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

// ---------------------------------------------------------------------------
// Notification operations
// ---------------------------------------------------------------------------

// AddNotification records a notification and persists. A notification that
// already carries a creation time keeps it: it was stamped when it was published,
// which can be a while before it reaches the ledger.
func (s *Store) AddNotification(n domain.Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	s.notifications = append(s.notifications, n)
	return s.saveLocked()
}

// ListNotifications returns copies of all notifications.
func (s *Store) ListNotifications() []domain.Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]domain.Notification, len(s.notifications))
	copy(result, s.notifications)
	return result
}
