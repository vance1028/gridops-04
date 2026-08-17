package service

import (
	"testing"
	"time"

	"ejina-gridops/internal/domain"
)

// TestMilestoneOnAStateWithNoMilestoneOfItsOwn is the point of this file.
//
// The milestone table is deliberately partial: parts_collected, disposing and
// suspended are steps the dispatch office does not report on. Reaching one of them
// has to be a quiet no-op, not a crash - a lookup in a map of functions always
// answers, and when the key is absent the answer is a nil func.
func TestMilestoneOnAStateWithNoMilestoneOfItsOwn(t *testing.T) {
	for _, state := range []domain.WorkOrderState{
		domain.StatePartsCollected,
		domain.StateDisposing,
		domain.StateSuspended,
		domain.StateCreated,
	} {
		w := &domain.WorkOrder{ID: "WO-0001", State: state}
		runStateHook(w, time.Now())
		if w.LastMilestone != "" {
			t.Errorf("%s 没有自己的里程碑，却记下了 %q", state, w.LastMilestone)
		}
	}
}

// TestMilestoneOnEveryStateTheMachineHas walks every state the state machine can
// hold and requires that recording a milestone is safe for all of them.
func TestMilestoneOnEveryStateTheMachineHas(t *testing.T) {
	all := []domain.WorkOrderState{
		domain.StateCreated, domain.StateDispatched, domain.StateAccepted,
		domain.StatePartsCollected, domain.StateDisposing, domain.StateDataSubmitted,
		domain.StateReviewed, domain.StateClosed, domain.StateEscalated,
		domain.StateFailed, domain.StateSuspended,
	}
	for _, state := range all {
		w := &domain.WorkOrder{ID: "WO-0002", State: state, TeamID: "INSP-01", BackupTeamID: "REP-01"}
		runStateHook(w, time.Now())
	}
}

// TestMilestoneOnAStateNobodyDefined covers a state value that is not in the
// machine at all - a value read back from an older snapshot, say.
func TestMilestoneOnAStateNobodyDefined(t *testing.T) {
	w := &domain.WorkOrder{ID: "WO-0003", State: domain.WorkOrderState("archived")}
	runStateHook(w, time.Now())
	if w.LastMilestone != "" {
		t.Errorf("未知状态不该记下里程碑，得到 %q", w.LastMilestone)
	}
}

// TestMilestoneOnTheStatesThatHaveOne is the control: the states that do have a
// milestone still record it.
func TestMilestoneOnTheStatesThatHaveOne(t *testing.T) {
	cases := []struct {
		state domain.WorkOrderState
		want  string
	}{
		{domain.StateDispatched, "已派单给班组 INSP-01"},
		{domain.StateAccepted, "班组已接单"},
		{domain.StateEscalated, "特急工单已转派备用班组 REP-01"},
		{domain.StateDataSubmitted, "检测数据与处置结论已回传"},
		{domain.StateReviewed, "调度复核通过"},
		{domain.StateFailed, "抢修失败，等待负荷切换"},
		{domain.StateClosed, "已关单"},
	}
	for _, c := range cases {
		w := &domain.WorkOrder{ID: "WO-0004", State: c.state, TeamID: "INSP-01", BackupTeamID: "REP-01"}
		runStateHook(w, time.Now())
		if w.LastMilestone != c.want {
			t.Errorf("%s 记下的里程碑是 %q，想要 %q", c.state, w.LastMilestone, c.want)
		}
	}
}

// TestMilestoneThroughTheWholeLifecycle drives the real lifecycle over the
// service, which is where the partial table is actually reached.
func TestMilestoneThroughTheWholeLifecycle(t *testing.T) {
	ResetIDs()
	svc := newTestService()

	wo, err := svc.CreateWorkOrder(CreateWorkOrderInput{
		EquipmentID: "EQ-CAB-01", FaultType: domain.FaultVoltageOver, VoltageDeviationPct: 10.0,
	})
	if err != nil {
		t.Fatalf("创建工单: %v", err)
	}
	if err := svc.AcceptWorkOrder(wo.ID, "INSP-01"); err != nil {
		t.Fatalf("接单: %v", err)
	}
	// parts_collected has no milestone of its own: this step must not crash.
	if err := svc.CollectParts(wo.ID, "INSP-01", map[string]int{"BCU_MODULE": 1}); err != nil {
		t.Fatalf("领件: %v", err)
	}
	// disposing has no milestone of its own either.
	if err := svc.StartDisposal(wo.ID, "INSP-01"); err != nil {
		t.Fatalf("开始处置: %v", err)
	}
	if err := svc.SubmitData(wo.ID, "INSP-01", "d", "c"); err != nil {
		t.Fatalf("回传: %v", err)
	}
	// A rejected review goes back to disposing - the same milestone-less state,
	// reached a second time.
	if err := svc.ReviewWorkOrder(wo.ID, false, "返工"); err != nil {
		t.Fatalf("复核驳回: %v", err)
	}
	if err := svc.SubmitData(wo.ID, "INSP-01", "d2", "c2"); err != nil {
		t.Fatalf("再次回传: %v", err)
	}
	if err := svc.ReviewWorkOrder(wo.ID, true, "通过"); err != nil {
		t.Fatalf("复核通过: %v", err)
	}
	if err := svc.CloseWorkOrder(wo.ID); err != nil {
		t.Fatalf("关单: %v", err)
	}
	got, err := svc.GetWorkOrder(wo.ID)
	if err != nil {
		t.Fatalf("读回工单: %v", err)
	}
	if got.State != domain.StateClosed {
		t.Fatalf("最终状态是 %s，想要 closed", got.State)
	}
	if got.LastMilestone != "已关单" {
		t.Errorf("最终里程碑是 %q，想要 %q", got.LastMilestone, "已关单")
	}
}
