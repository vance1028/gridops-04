package store

import (
	"testing"
)

func TestPartsInventoryLockConfirmRelease(t *testing.T) {
	p := NewPartsInventory()
	p.Register("CAB-1", "MODULE_A", 10)

	// Available should be 10.
	if av := p.Available("CAB-1", "MODULE_A"); av != 10 {
		t.Fatalf("available = %d, want 10", av)
	}

	// Lock 3.
	if err := p.Lock("CAB-1", map[string]int{"MODULE_A": 3}); err != nil {
		t.Fatalf("lock: %v", err)
	}
	if av := p.Available("CAB-1", "MODULE_A"); av != 7 {
		t.Errorf("after lock available = %d, want 7", av)
	}

	// Confirm 3 (permanent consumption).
	p.Confirm("CAB-1", map[string]int{"MODULE_A": 3})
	if av := p.Available("CAB-1", "MODULE_A"); av != 7 {
		t.Errorf("after confirm available = %d, want 7", av)
	}

	// Lock 5, then release.
	if err := p.Lock("CAB-1", map[string]int{"MODULE_A": 5}); err != nil {
		t.Fatalf("lock 2: %v", err)
	}
	if av := p.Available("CAB-1", "MODULE_A"); av != 2 {
		t.Errorf("after second lock available = %d, want 2", av)
	}
	p.Release("CAB-1", map[string]int{"MODULE_A": 5})
	if av := p.Available("CAB-1", "MODULE_A"); av != 7 {
		t.Errorf("after release available = %d, want 7", av)
	}
}

func TestPartsInventoryInsufficient(t *testing.T) {
	p := NewPartsInventory()
	p.Register("CAB-2", "MODULE_B", 5)

	// Try to lock more than available.
	err := p.Lock("CAB-2", map[string]int{"MODULE_B": 10})
	if err == nil {
		t.Fatal("expected error locking more than available")
	}

	// Lock 5 (all available), then try to lock 1 more.
	if err := p.Lock("CAB-2", map[string]int{"MODULE_B": 5}); err != nil {
		t.Fatalf("lock all: %v", err)
	}
	if err := p.Lock("CAB-2", map[string]int{"MODULE_B": 1}); err == nil {
		t.Fatal("expected error locking when nothing available")
	}

	// Nonexistent cabin/part.
	if av := p.Available("CAB-999", "MODULE_X"); av != 0 {
		t.Errorf("available for nonexistent = %d, want 0", av)
	}
}

func TestPartsInventoryMultiPart(t *testing.T) {
	p := NewPartsInventory()
	p.Register("CAB-3", "PART_X", 20)
	p.Register("CAB-3", "PART_Y", 10)

	// Lock both at once.
	err := p.Lock("CAB-3", map[string]int{"PART_X": 5, "PART_Y": 3})
	if err != nil {
		t.Fatalf("lock multi: %v", err)
	}

	snap := p.StockSnapshot()
	if snap["CAB-3"]["PART_X"] != 15 {
		t.Errorf("PART_X available = %d, want 15", snap["CAB-3"]["PART_X"])
	}
	if snap["CAB-3"]["PART_Y"] != 7 {
		t.Errorf("PART_Y available = %d, want 7", snap["CAB-3"]["PART_Y"])
	}

	// Partial failure: PART_Z has no stock, so the whole lock should fail
	// and PART_X/PART_Y should remain unchanged.
	err = p.Lock("CAB-3", map[string]int{"PART_X": 1, "PART_Z": 1})
	if err == nil {
		t.Fatal("expected error for partial lock with nonexistent part")
	}
	if av := p.Available("CAB-3", "PART_X"); av != 15 {
		t.Errorf("after failed lock PART_X = %d, want 15 (unchanged)", av)
	}
}
