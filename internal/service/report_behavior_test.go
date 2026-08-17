package service

import (
	"strings"
	"testing"
	"time"

	"ejina-gridops/internal/domain"
)

// threeOrders puts three work orders on the ledger, each recognisable by its own
// equipment.
func threeOrders(t *testing.T, svc *Service) []domain.WorkOrder {
	t.Helper()
	made := make([]domain.WorkOrder, 0, 3)
	specs := []struct {
		equipment string
		deviation float64
	}{
		{"EQ-CAB-01", 16.0}, // critical
		{"EQ-CAB-02", 10.0}, // urgent
		{"EQ-CAB-01", 3.0},  // normal
	}
	for _, s := range specs {
		wo, err := svc.CreateWorkOrder(CreateWorkOrderInput{
			EquipmentID: s.equipment, FaultType: domain.FaultVoltageOver, VoltageDeviationPct: s.deviation,
		})
		if err != nil {
			t.Fatalf("创建工单 %s: %v", s.equipment, err)
		}
		made = append(made, wo)
	}
	return made
}

// TestReportLineBelongsToItsOwnOrder is the point of this file.
//
// Every line of the report is formatted through one shared buffer. A line has to be
// taken out of that buffer before the next line is written into it: what the buffer
// hands back is a window onto its own storage, not a line of its own, so a report
// built out of retained windows reads like the last line repeated all the way down.
func TestReportLineBelongsToItsOwnOrder(t *testing.T) {
	ResetIDs()
	svc := newTestService()
	orders := threeOrders(t, svc)

	lines := svc.DailyReport(time.Now())
	if len(lines) != len(orders) {
		t.Fatalf("日报有 %d 行，想要 %d 行", len(lines), len(orders))
	}
	for _, line := range lines {
		if !strings.HasPrefix(line.Text, line.OrderID+"|") {
			t.Errorf("工单 %s 那一行写的是 %q——每一行必须是它自己那张工单的内容",
				line.OrderID, line.Text)
		}
	}
}

// TestReportOfEveryOrderCount walks the report over ledgers of several sizes.
func TestReportOfEveryOrderCount(t *testing.T) {
	for n := 1; n <= 5; n++ {
		ResetIDs()
		svc := newTestService()
		for i := 0; i < n; i++ {
			if _, err := svc.CreateWorkOrder(CreateWorkOrderInput{
				EquipmentID: "EQ-CAB-01", FaultType: domain.FaultVoltageOver, VoltageDeviationPct: 3.0,
			}); err != nil {
				t.Fatalf("%d 张工单时创建第 %d 张: %v", n, i+1, err)
			}
		}
		lines := svc.DailyReport(time.Now())
		if len(lines) != n {
			t.Errorf("%d 张工单的日报有 %d 行", n, len(lines))
			continue
		}
		for _, line := range lines {
			if !strings.HasPrefix(line.Text, line.OrderID+"|") {
				t.Errorf("%d 张工单时，工单 %s 那一行写的是 %q", n, line.OrderID, line.Text)
			}
		}
	}
}

// TestReportLinesAreAllDifferent states the same rule from the other side: three
// different orders cannot produce three identical lines.
func TestReportLinesAreAllDifferent(t *testing.T) {
	ResetIDs()
	svc := newTestService()
	threeOrders(t, svc)

	lines := svc.DailyReport(time.Now())
	seen := make(map[string]int, len(lines))
	for _, line := range lines {
		seen[line.Text]++
	}
	for text, n := range seen {
		if n > 1 {
			t.Errorf("有 %d 行的内容完全相同: %q——不同的工单不该写出同一行", n, text)
		}
	}
}

// TestReportCarriesEachOrdersOwnFields states what a line has to say.
func TestReportCarriesEachOrdersOwnFields(t *testing.T) {
	ResetIDs()
	svc := newTestService()
	orders := threeOrders(t, svc)

	byID := make(map[string]domain.WorkOrder, len(orders))
	for _, wo := range orders {
		byID[wo.ID] = wo
	}
	for _, line := range svc.DailyReport(time.Now()) {
		wo, ok := byID[line.OrderID]
		if !ok {
			t.Errorf("日报里出现了不存在的工单 %s", line.OrderID)
			continue
		}
		if !strings.Contains(line.Text, string(wo.Severity)) {
			t.Errorf("工单 %s 那一行 %q 里没有它自己的严重度 %s", wo.ID, line.Text, wo.Severity)
		}
		if !strings.Contains(line.Text, wo.EquipmentID) {
			t.Errorf("工单 %s 那一行 %q 里没有它自己的设备 %s", wo.ID, line.Text, wo.EquipmentID)
		}
	}
}

// TestReportOfAnEmptyLedger is the edge.
func TestReportOfAnEmptyLedger(t *testing.T) {
	ResetIDs()
	svc := newTestService()
	if lines := svc.DailyReport(time.Now()); len(lines) != 0 {
		t.Errorf("空台账的日报有 %d 行，想要 0 行", len(lines))
	}
}

// TestReportOfASingleOrder is the control: with one line there is nothing later to
// overwrite it, so this one is expected to read correctly either way.
func TestReportOfASingleOrder(t *testing.T) {
	ResetIDs()
	svc := newTestService()
	wo, err := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID: "EQ-CAB-01", FaultType: domain.FaultVoltageOver, VoltageDeviationPct: 3.0,
	})
	if err != nil {
		t.Fatalf("创建工单: %v", err)
	}
	lines := svc.DailyReport(time.Now())
	if len(lines) != 1 {
		t.Fatalf("日报有 %d 行，想要 1 行", len(lines))
	}
	if !strings.HasPrefix(lines[0].Text, wo.ID+"|") {
		t.Errorf("唯一一行写的是 %q，想要以 %s| 开头", lines[0].Text, wo.ID)
	}
}
