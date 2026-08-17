package service

import (
	"fmt"
	"testing"

	"ejina-gridops/internal/domain"
)

// published builds a notification with a recognisable identifier.
func published(i int) domain.Notification {
	return domain.Notification{
		ID:      fmt.Sprintf("NTF-%04d", i),
		Type:    domain.NotifyEmergencyDuty,
		Message: fmt.Sprintf("第 %d 条", i),
	}
}

// TestRelayKeepsEverythingPastTheBurstSize is the point of this file.
//
// The channel inside the relay is a burst buffer, not a budget. A drill that
// suspends several orders, an escalation and a load-switch warning can all land
// between two reads, and every one of them has to still be there at the next read:
// the notification the emergency duty office never sees is the one nobody acts on.
func TestRelayKeepsEverythingPastTheBurstSize(t *testing.T) {
	r := NewNotifyRelay()
	const n = relayBurst + 3
	for i := 1; i <= n; i++ {
		r.Publish(published(i))
	}
	got := r.Handover()
	if len(got) != n {
		t.Fatalf("发布 %d 条，交出 %d 条——超出缓冲区那几条被丢了", n, len(got))
	}
	for i := 1; i <= n; i++ {
		want := fmt.Sprintf("NTF-%04d", i)
		if got[i-1].ID != want {
			t.Errorf("第 %d 条是 %s，想要 %s", i, got[i-1].ID, want)
		}
	}
}

// TestRelayOfEveryBurstSize walks the sizes either side of the buffer.
func TestRelayOfEveryBurstSize(t *testing.T) {
	for n := 0; n <= relayBurst*3; n++ {
		r := NewNotifyRelay()
		for i := 1; i <= n; i++ {
			r.Publish(published(i))
		}
		got := r.Handover()
		if len(got) != n {
			t.Errorf("发布 %d 条，交出 %d 条", n, len(got))
			continue
		}
		for i := 1; i <= n; i++ {
			if want := fmt.Sprintf("NTF-%04d", i); got[i-1].ID != want {
				t.Errorf("发布 %d 条时第 %d 条是 %s，想要 %s", n, i, got[i-1].ID, want)
			}
		}
	}
}

// TestRelayPendingCountsWhatItHolds states that the relay knows how much it is
// holding, buffer and overflow together.
func TestRelayPendingCountsWhatItHolds(t *testing.T) {
	r := NewNotifyRelay()
	const n = relayBurst + 2
	for i := 1; i <= n; i++ {
		r.Publish(published(i))
	}
	if got := r.Pending(); got != n {
		t.Errorf("待交出 %d 条，想要 %d 条", got, n)
	}
	_ = r.Handover()
	if got := r.Pending(); got != 0 {
		t.Errorf("交出之后还留着 %d 条", got)
	}
}

// TestRelayAcrossSeveralHandovers states that a second burst behaves like the
// first: nothing sticks and nothing is lost.
func TestRelayAcrossSeveralHandovers(t *testing.T) {
	r := NewNotifyRelay()
	for round := 0; round < 3; round++ {
		const n = relayBurst + 1
		for i := 1; i <= n; i++ {
			r.Publish(published(round*100 + i))
		}
		got := r.Handover()
		if len(got) != n {
			t.Fatalf("第 %d 轮发布 %d 条，交出 %d 条", round+1, n, len(got))
		}
	}
	if got := r.Handover(); len(got) != 0 {
		t.Errorf("空转一次交出了 %d 条", len(got))
	}
}

// TestRelayWithinTheBurstSizeIsUnchanged is the control: a burst that fits was
// never in question.
func TestRelayWithinTheBurstSizeIsUnchanged(t *testing.T) {
	r := NewNotifyRelay()
	for i := 1; i <= relayBurst; i++ {
		r.Publish(published(i))
	}
	if got := r.Handover(); len(got) != relayBurst {
		t.Errorf("发布 %d 条（正好装满），交出 %d 条", relayBurst, len(got))
	}
}

// TestRelayThroughTheLedger drives the real path: publishing goes through the
// service and reading the ledger has to show every notification.
func TestRelayThroughTheLedger(t *testing.T) {
	ResetIDs()
	svc := newTestService()

	// Three drills started and stopped make six notifications, past the buffer.
	for i := 0; i < 3; i++ {
		drill, err := svc.StartDrill("CAB-01")
		if err != nil {
			t.Fatalf("第 %d 次开始演练: %v", i+1, err)
		}
		if err := svc.StopDrill(drill.ID); err != nil {
			t.Fatalf("第 %d 次结束演练: %v", i+1, err)
		}
	}
	list := svc.ListNotifications()
	if len(list) != 6 {
		t.Fatalf("台账里有 %d 条通知，想要 6 条——三次演练的开始与结束各一条", len(list))
	}
	for i, n := range list {
		if n.Type != domain.NotifyBlackStart {
			t.Errorf("第 %d 条通知的类型是 %s，想要 black_start", i+1, n.Type)
		}
	}
}
