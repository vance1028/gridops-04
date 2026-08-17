package service

import (
	"sync"
	"time"

	"ejina-gridops/internal/domain"
)

// relayBurst is how many notifications the relay can hold without help.
const relayBurst = 4

// NotifyRelay is the queue every outbound notification passes through on its way
// to the ledger the duty office reads.
//
// The channel is a burst buffer, not a budget. A drill that suspends several
// orders, an escalation and a load-switch warning can all land between two reads,
// and a notification the emergency duty office never sees is the one thing this
// relay must not produce. So when the buffer has no room the notification is put
// on the overflow list instead - a send that cannot be made right now is a
// notification to keep, never a notification to drop.
type NotifyRelay struct {
	mu       sync.Mutex
	ch       chan domain.Notification
	overflow []domain.Notification
}

// NewNotifyRelay creates an empty relay.
func NewNotifyRelay() *NotifyRelay {
	return &NotifyRelay{ch: make(chan domain.Notification, relayBurst)}
}

// Publish hands a notification to the relay. It never blocks and never loses
// anything.
func (r *NotifyRelay) Publish(n domain.Notification) {
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	select {
	case r.ch <- n:
	default:
		r.mu.Lock()
		r.overflow = append(r.overflow, n)
		r.mu.Unlock()
	}
}

// Handover empties the relay and returns everything it was holding, in the order
// it was published.
func (r *NotifyRelay) Handover() []domain.Notification {
	out := make([]domain.Notification, 0, relayBurst)
	for {
		select {
		case n := <-r.ch:
			out = append(out, n)
			continue
		default:
		}
		break
	}
	r.mu.Lock()
	if len(r.overflow) > 0 {
		out = append(out, r.overflow...)
		r.overflow = nil
	}
	r.mu.Unlock()
	return out
}

// Pending reports how many notifications the relay is currently holding.
func (r *NotifyRelay) Pending() int {
	r.mu.Lock()
	n := len(r.overflow)
	r.mu.Unlock()
	return n + len(r.ch)
}
