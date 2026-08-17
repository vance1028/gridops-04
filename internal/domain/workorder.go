package domain

import (
	"errors"
	"fmt"
	"time"
)

// Severity represents the urgency level of a work order.
type Severity string

const (
	SeverityNormal   Severity = "normal"   // 普通
	SeverityUrgent   Severity = "urgent"   // 紧急
	SeverityCritical Severity = "critical" // 特急
)

// FaultType describes the category of equipment abnormality.
type FaultType string

const (
	FaultVoltageOver     FaultType = "voltage_over"     // 电压越限
	FaultTemperatureOver FaultType = "temperature_over" // 温度超阈值
	FaultCommInterrupt   FaultType = "comm_interrupt"   // 通信中断
)

// WorkOrderState represents the current lifecycle state of a work order.
type WorkOrderState string

const (
	StateCreated        WorkOrderState = "created"
	StateDispatched     WorkOrderState = "dispatched"
	StateAccepted       WorkOrderState = "accepted"
	StatePartsCollected WorkOrderState = "parts_collected"
	StateDisposing      WorkOrderState = "disposing"
	StateDataSubmitted  WorkOrderState = "data_submitted"
	StateReviewed       WorkOrderState = "reviewed"
	StateClosed         WorkOrderState = "closed"
	StateEscalated      WorkOrderState = "escalated"
	StateFailed         WorkOrderState = "failed"
	StateSuspended      WorkOrderState = "suspended"
)

// Domain-level sentinel errors.
var (
	ErrInvalidTransition = errors.New("invalid state transition")
	ErrNotFound          = errors.New("not found")
	ErrAlreadyExists     = errors.New("already exists")
	ErrInvalidArgument   = errors.New("invalid argument")
)

// FaultReport carries the raw abnormal-condition data from field equipment.
type FaultReport struct {
	EquipmentID          string
	FaultType            FaultType
	VoltageDeviationPct  float64 // absolute percentage deviation from nominal
	TemperatureExcess    float64 // degrees Celsius above configured threshold
	CommInterruptMinutes int     // duration of communication loss
	Description          string
}

// ClassifySeverity maps a fault report to a severity level based on magnitude.
//
// Voltage:   >=15% critical, >=8% urgent, otherwise normal.
// Temperature: >=20°C excess critical, >=10°C urgent, otherwise normal.
// Communication: >=30 min critical, >=10 min urgent, otherwise normal.
func ClassifySeverity(r FaultReport) Severity {
	switch r.FaultType {
	case FaultVoltageOver:
		if r.VoltageDeviationPct >= 15.0 {
			return SeverityCritical
		}
		if r.VoltageDeviationPct >= 8.0 {
			return SeverityUrgent
		}
		return SeverityNormal
	case FaultTemperatureOver:
		if r.TemperatureExcess >= 20.0 {
			return SeverityCritical
		}
		if r.TemperatureExcess >= 10.0 {
			return SeverityUrgent
		}
		return SeverityNormal
	case FaultCommInterrupt:
		if r.CommInterruptMinutes >= 30 {
			return SeverityCritical
		}
		if r.CommInterruptMinutes >= 10 {
			return SeverityUrgent
		}
		return SeverityNormal
	default:
		return SeverityNormal
	}
}

// Notification represents an outbound system notification record.
type Notification struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Message     string    `json:"message"`
	WorkOrderID string    `json:"work_order_id,omitempty"`
	CabinNumber string    `json:"cabin_number,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

// Notification type constants.
const (
	NotifyEscalation    = "escalation"
	NotifyEmergencyDuty = "emergency_duty"
	NotifyLoadSwitch    = "load_switch"
	NotifyBlackStart    = "black_start"
)

// WorkOrder represents a single maintenance or repair work order.
type WorkOrder struct {
	ID            string         `json:"id"`
	EquipmentID   string         `json:"equipment_id"`
	EquipmentType EquipmentType  `json:"equipment_type"`
	CabinNumber   string         `json:"cabin_number,omitempty"`
	FaultType     FaultType      `json:"fault_type"`
	Severity      Severity       `json:"severity"`
	State         WorkOrderState `json:"state"`
	PreviousState WorkOrderState `json:"previous_state,omitempty"`
	TeamID        string         `json:"team_id,omitempty"`
	BackupTeamID  string         `json:"backup_team_id,omitempty"`
	Description   string         `json:"description,omitempty"`

	// Fault detail metrics.
	VoltageDeviationPct  float64 `json:"voltage_deviation_pct,omitempty"`
	TemperatureExcess    float64 `json:"temperature_excess,omitempty"`
	CommInterruptMinutes int     `json:"comm_interrupt_minutes,omitempty"`

	// Disposal data submitted by the field team.
	DetectionData      string         `json:"detection_data,omitempty"`
	DisposalConclusion string         `json:"disposal_conclusion,omitempty"`
	LockedParts        map[string]int `json:"locked_parts,omitempty"`
	ReviewApproved     bool           `json:"review_approved"`
	ReviewNotes        string         `json:"review_notes,omitempty"`

	// Lifecycle timestamps.
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	DispatchedAt *time.Time `json:"dispatched_at,omitempty"`
	AcceptedAt   *time.Time `json:"accepted_at,omitempty"`
	CompletedAt  *time.Time `json:"completed_at,omitempty"`

	// Escalation tracking.
	Escalated   bool       `json:"escalated"`
	EscalatedAt *time.Time `json:"escalated_at,omitempty"`

	// Failure-recovery tracking.
	LoadSwitched       bool       `json:"load_switched"`
	LoadSwitchedAt     *time.Time `json:"load_switched_at,omitempty"`
	LoadSwitchDeadline *time.Time `json:"load_switch_deadline,omitempty"`
	BackupUnitID       string     `json:"backup_unit_id,omitempty"`
	ReviewOrderID      string     `json:"review_order_id,omitempty"`

	// LastMilestone is the note the lifecycle recorded when the order last
	// reached a state that has a milestone of its own.
	LastMilestone string `json:"last_milestone,omitempty"`

	// Retrospective / review-order linkage.
	IsReviewOrder bool   `json:"is_review_order,omitempty"`
	ParentOrderID string `json:"parent_order_id,omitempty"`

	// Idempotency key.
	RequestID string `json:"request_id,omitempty"`
}

// validTransitions defines the allowed forward transitions for each state.
// The suspended state is handled separately via Suspend/Resume.
var validTransitions = map[WorkOrderState][]WorkOrderState{
	StateCreated:        {StateDispatched},
	StateDispatched:     {StateAccepted, StateEscalated},
	StateEscalated:      {StateAccepted},
	StateAccepted:       {StatePartsCollected},
	StatePartsCollected: {StateDisposing},
	StateDisposing:      {StateDataSubmitted, StateFailed},
	StateDataSubmitted:  {StateReviewed, StateDisposing},
	StateReviewed:       {StateClosed},
	StateFailed:         {StateClosed},
	StateClosed:         {},
	StateSuspended:      {},
}

// canTransitionTo reports whether a transition from the current state to
// target is permitted by the state machine. The suspended state is handled
// by CanResume instead.
func (w *WorkOrder) canTransitionTo(target WorkOrderState) bool {
	allowed, ok := validTransitions[w.State]
	if !ok {
		return false
	}
	for _, s := range allowed {
		if s == target {
			return true
		}
	}
	return false
}

// Transition moves the work order to the target state if allowed.
func (w *WorkOrder) Transition(target WorkOrderState) error {
	if w.State == StateSuspended {
		return fmt.Errorf("%w: order %s is suspended, resume first", ErrInvalidTransition, w.ID)
	}
	if !w.canTransitionTo(target) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, w.State, target)
	}
	w.State = target
	w.UpdatedAt = time.Now()
	return nil
}

// IsTerminal reports whether the work order has reached a final state.
func (w *WorkOrder) IsTerminal() bool {
	return w.State == StateClosed
}

// IsSuspendable reports whether the current state may be suspended.
func (w *WorkOrder) IsSuspendable() bool {
	switch w.State {
	case StateClosed, StateSuspended, StateFailed:
		return false
	default:
		return true
	}
}

// Suspend saves the current state and moves to Suspended.
func (w *WorkOrder) Suspend() error {
	if w.State == StateSuspended {
		return nil
	}
	if !w.IsSuspendable() {
		return fmt.Errorf("%w: cannot suspend from %s", ErrInvalidTransition, w.State)
	}
	w.PreviousState = w.State
	w.State = StateSuspended
	w.UpdatedAt = time.Now()
	return nil
}

// Resume restores the work order to the state it held before suspension.
func (w *WorkOrder) Resume() error {
	if w.State != StateSuspended {
		return fmt.Errorf("%w: order %s is not suspended", ErrInvalidTransition, w.ID)
	}
	if w.PreviousState == "" {
		return fmt.Errorf("%w: no previous state recorded for %s", ErrInvalidTransition, w.ID)
	}
	w.State = w.PreviousState
	w.PreviousState = ""
	w.UpdatedAt = time.Now()
	return nil
}

// RequiresAutoDispatch reports whether the severity mandates automatic
// dispatch to the nearest inspection team (urgent and above).
func (s Severity) RequiresAutoDispatch() bool {
	return s == SeverityUrgent || s == SeverityCritical
}
