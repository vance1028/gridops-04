package service

import (
	"errors"
	"testing"

	"ejina-gridops/internal/domain"
	"ejina-gridops/internal/store"
)

// readyForParts drives a work order up to the point where parts are collected.
func readyForParts(t *testing.T, svc *Service) domain.WorkOrder {
	t.Helper()
	wo, err := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID: "EQ-CAB-01", FaultType: domain.FaultVoltageOver, VoltageDeviationPct: 10.0,
	})
	if err != nil {
		t.Fatalf("创建工单: %v", err)
	}
	if err := svc.AcceptWorkOrder(wo.ID, "INSP-01"); err != nil {
		t.Fatalf("接单: %v", err)
	}
	return wo
}

// TestStockShortageIsRecognisedAsAShortage is the point of this file.
//
// The inventory refuses for two different reasons and the caller has to be able to
// tell them apart, because they are answered differently. Recognising them is done
// by identity: errors.Is compares the sentinel a failure carries, so a sentinel
// that is built fresh inside the function that returns it can never be recognised
// from outside, no matter how right its message reads.
func TestStockShortageIsRecognisedAsAShortage(t *testing.T) {
	ResetIDs()
	svc := newTestService()
	wo := readyForParts(t, svc)

	// CAB-01 has 5 BCU_MODULE registered; ask for 9.
	err := svc.CollectParts(wo.ID, "INSP-01", map[string]int{"BCU_MODULE": 9})
	if err == nil {
		t.Fatal("库存不足时领件应当失败")
	}
	if !errors.Is(err, ErrInsufficientParts) {
		t.Errorf("库存不足的失败没有被认成「备件不足」: %v", err)
	}
}

// TestStockShortageStraightFromTheInventory states the same thing one layer down,
// where the sentinel is produced.
func TestStockShortageStraightFromTheInventory(t *testing.T) {
	inv := store.NewPartsInventory()
	inv.Register("CAB-01", "BCU_MODULE", 5)

	err := inv.Lock("CAB-01", map[string]int{"BCU_MODULE": 9})
	if err == nil {
		t.Fatal("库存不足时锁件应当失败")
	}
	if !errors.Is(err, store.ErrInsufficientStock) {
		t.Errorf("库存不足的失败没有携带「库存不足」这个哨兵: %v", err)
	}
	if errors.Is(err, store.ErrUnknownCabin) {
		t.Errorf("库存不足被认成了「舱未登记库存」: %v", err)
	}
}

// TestStockShortageEveryTimeItHappens states that recognising it does not depend
// on which call it was: a sentinel built per call is a different value each time.
func TestStockShortageEveryTimeItHappens(t *testing.T) {
	inv := store.NewPartsInventory()
	inv.Register("CAB-01", "BCU_MODULE", 5)

	var first error
	for i := 0; i < 6; i++ {
		err := inv.Lock("CAB-01", map[string]int{"BCU_MODULE": 9})
		if err == nil {
			t.Fatalf("第 %d 次锁件本该失败", i+1)
		}
		if !errors.Is(err, store.ErrInsufficientStock) {
			t.Errorf("第 %d 次的失败没有携带「库存不足」这个哨兵: %v", i+1, err)
		}
		if first == nil {
			first = err
			continue
		}
		// Two refusals of the same kind must be recognisable as each other's kind.
		if !errors.Is(err, store.ErrInsufficientStock) || !errors.Is(first, store.ErrInsufficientStock) {
			t.Errorf("两次同类失败没有携带同一个哨兵: %v / %v", first, err)
		}
	}
}

// TestStockOfAnUnregisteredCabinIsTheOtherKind is the control that makes the
// distinction meaningful: a cabin nobody registered stock for is a missing object,
// not a shortage.
func TestStockOfAnUnregisteredCabinIsTheOtherKind(t *testing.T) {
	inv := store.NewPartsInventory()
	inv.Register("CAB-01", "BCU_MODULE", 5)

	err := inv.Lock("CAB-99", map[string]int{"BCU_MODULE": 1})
	if err == nil {
		t.Fatal("未登记库存的舱应当被拒")
	}
	if !errors.Is(err, store.ErrUnknownCabin) {
		t.Errorf("未登记的舱没有携带「舱未登记库存」这个哨兵: %v", err)
	}
	if errors.Is(err, store.ErrInsufficientStock) {
		t.Errorf("未登记的舱被认成了「库存不足」: %v", err)
	}
}

// TestStockThatIsThereStillWorks is the other control: a lock that fits succeeds
// and the order moves on.
func TestStockThatIsThereStillWorks(t *testing.T) {
	ResetIDs()
	svc := newTestService()
	wo := readyForParts(t, svc)

	if err := svc.CollectParts(wo.ID, "INSP-01", map[string]int{"BCU_MODULE": 2}); err != nil {
		t.Fatalf("库存充足时领件不该失败: %v", err)
	}
	got, err := svc.GetWorkOrder(wo.ID)
	if err != nil {
		t.Fatalf("读回工单: %v", err)
	}
	if got.State != domain.StatePartsCollected {
		t.Errorf("领件后状态是 %s，想要 parts_collected", got.State)
	}
}
