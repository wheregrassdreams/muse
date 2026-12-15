package popup

import "time"

// HoverPhase is one hover card's lifecycle: rest, dwell wait, shown (including
// the leave grace), and the exit fade.
type HoverPhase uint8

const (
	HoverIdle HoverPhase = iota
	HoverWaiting
	HoverShown
	HoverClosing
)

// HoverPolicy configures the shared hover-card lifecycle. Providers keep their
// own timing values; the state machine is shared.
type HoverPolicy struct {
	// Dwell is how long a target must stay under the pointer before showing.
	Dwell time.Duration
	// LeaveGrace is how long a shown card survives after the pointer leaves it,
	// so the pointer can cross from the trigger to the card.
	LeaveGrace time.Duration
	// ExitDuration is the fade after the leave grace. Zero dismisses at the end
	// of the grace.
	ExitDuration time.Duration
	// UnmuteAfter is how long the pointer must stay off a clicked target before
	// it can preview again. Zero disables muting.
	UnmuteAfter time.Duration
	// WaitDwellOnRetarget requires a fresh dwell when the pointer moves to
	// another target while the card is shown. False keeps the card open and
	// lets the provider retarget/travel it.
	WaitDwellOnRetarget bool
}

// HoverInput is one build's trigger. Valid false means the pointer is not on
// any target.
type HoverInput struct {
	Target string
	Valid  bool
}

// HoverChange is what one lifecycle update did and what the provider must act
// on. It is an event, not state: the machine owns the lifecycle.
type HoverChange struct {
	Entered   bool
	Opened    bool
	Returned  bool
	Fade      bool
	Dismissed bool
	Showing   bool

	Phase HoverPhase
	// Target is the current target after this update; empty after dismissal.
	Target string
	// Input is the effective input after mute suppression.
	Input HoverInput

	EnteredAt time.Time
	OpenedAt  time.Time
	LeaveAt   time.Time
	// Due is the next lifecycle deadline, zero when none is armed.
	Due time.Time
}

// HoverMachine is the shared hover-card lifecycle state machine. Link previews
// and tab peeks provide their own content, placement and timing policy; they
// share dwell, leave grace, card-hover cancellation, quick-pass dismissal,
// mute-after-click and closing fade here.
type HoverMachine struct {
	policy HoverPolicy

	phase          HoverPhase
	target         string
	entered        time.Time
	opened         time.Time
	leaveAt        time.Time
	overlayHovered bool
	muted          string
	mutedOff       time.Time
	last           HoverInput
}

// NewHoverMachine returns a machine with policy.
func NewHoverMachine(policy HoverPolicy) *HoverMachine {
	return &HoverMachine{policy: policy}
}

// Update applies this build's trigger at now and returns the lifecycle change.
func (m *HoverMachine) Update(now time.Time, in HoverInput) HoverChange {
	if m == nil {
		return HoverChange{}
	}
	if in.Target == "" {
		in.Valid = false
	}
	m.last = in

	// A target clicked just before does not preview on that visit. The mute
	// lifts on another target, or once the pointer has been off the clicked
	// target long enough, not on one empty frame (switching windows produces
	// one).
	if m.muted != "" {
		switch {
		case in.Valid && in.Target != m.muted:
			m.muted, m.mutedOff = "", time.Time{}
		case in.Valid:
			if !m.mutedOff.IsZero() && now.Sub(m.mutedOff) > m.policy.UnmuteAfter {
				m.muted, m.mutedOff = "", time.Time{}
			} else {
				m.mutedOff = time.Time{}
			}
		case m.mutedOff.IsZero():
			m.mutedOff = now
		case now.Sub(m.mutedOff) > m.policy.UnmuteAfter:
			m.muted, m.mutedOff = "", time.Time{}
		}
	}
	if in.Valid && in.Target == m.muted {
		in = HoverInput{}
	}

	ch := HoverChange{Input: in}
	if in.Valid {
		if in.Target != m.target {
			m.target = in.Target
			m.entered = now
			m.leaveAt = time.Time{}
			m.overlayHovered = false
			ch.Entered = true
			switch m.phase {
			case HoverClosing:
				m.phase = HoverShown
				ch.Returned = true
			case HoverIdle:
				m.phase = HoverWaiting
			case HoverShown:
				if m.policy.WaitDwellOnRetarget {
					m.phase = HoverWaiting
				}
			}
		}
		if m.phase == HoverIdle {
			m.phase = HoverWaiting
		}
		if !m.leaveAt.IsZero() {
			m.leaveAt = time.Time{}
			if m.phase == HoverClosing {
				m.phase = HoverShown
				ch.Returned = true
			}
		}
		if m.phase == HoverWaiting && now.Sub(m.entered) >= m.policy.Dwell {
			m.phase = HoverShown
			m.opened = now
			ch.Opened = true
		}
		if m.phase == HoverWaiting {
			ch.Due = m.entered.Add(m.policy.Dwell)
		}
	} else if m.phase != HoverIdle {
		switch m.phase {
		case HoverWaiting:
			// Left before the dwell finished: nothing to fade.
			m.resetKeepMute()
			ch.Dismissed = true
		case HoverShown:
			if m.overlayHovered {
				m.leaveAt = time.Time{}
			} else if m.leaveAt.IsZero() {
				m.leaveAt = now.Add(m.policy.LeaveGrace)
				ch.Due = m.leaveAt
			} else if now.Before(m.leaveAt) {
				ch.Due = m.leaveAt
			} else if m.policy.ExitDuration > 0 {
				m.phase = HoverClosing
				ch.Fade = true
				ch.Due = m.leaveAt.Add(m.policy.ExitDuration)
			} else {
				m.resetKeepMute()
				ch.Dismissed = true
			}
		case HoverClosing:
			if m.overlayHovered {
				m.phase = HoverShown
				m.leaveAt = time.Time{}
				ch.Returned = true
			} else if now.Before(m.leaveAt.Add(m.policy.ExitDuration)) {
				ch.Due = m.leaveAt.Add(m.policy.ExitDuration)
			} else {
				m.resetKeepMute()
				ch.Dismissed = true
			}
		}
	}

	ch.Showing = m.phase == HoverShown || m.phase == HoverClosing
	ch.Phase = m.phase
	ch.Target = m.target
	ch.EnteredAt = m.entered
	ch.OpenedAt = m.opened
	ch.LeaveAt = m.leaveAt
	return ch
}

// Advance evaluates the machine at now with its most recent input.
func (m *HoverMachine) Advance(now time.Time) HoverChange {
	if m == nil {
		return HoverChange{}
	}
	return m.Update(now, m.last)
}

// SetOverlayHovered reports whether the pointer is over the rendered card.
// Entering cancels a pending leave; leaving starts the grace.
func (m *HoverMachine) SetOverlayHovered(hovered bool, now time.Time) {
	if m == nil {
		return
	}
	m.overlayHovered = hovered
	if hovered {
		m.leaveAt = time.Time{}
		if m.phase == HoverClosing {
			m.phase = HoverShown
		}
		return
	}
	if m.phase == HoverShown && (!m.leaveAt.IsZero() || m.target != "") {
		m.leaveAt = now.Add(m.policy.LeaveGrace)
	}
}

// Mute suppresses the visit that begins on target (a click's own target).
func (m *HoverMachine) Mute(target string, now time.Time) {
	if m == nil || target == "" {
		return
	}
	m.muted, m.mutedOff = target, time.Time{}
}

// Clear ends the card and the mute. It is used when the hover channel is
// disabled.
func (m *HoverMachine) Clear() {
	if m == nil {
		return
	}
	policy := m.policy
	*m = HoverMachine{policy: policy}
}

// Phase reports the current lifecycle phase.
func (m *HoverMachine) Phase() HoverPhase {
	if m == nil {
		return HoverIdle
	}
	return m.phase
}

// Target reports the active target, empty when idle.
func (m *HoverMachine) Target() string {
	if m == nil {
		return ""
	}
	return m.target
}

// Showing reports whether a card is on screen, including its leave grace and
// closing fade.
func (m *HoverMachine) Showing() bool {
	return m != nil && (m.phase == HoverShown || m.phase == HoverClosing)
}

// EnteredAt reports when the current target visit began.
func (m *HoverMachine) EnteredAt() time.Time {
	if m == nil {
		return time.Time{}
	}
	return m.entered
}

// OpenedAt reports when the current card opened.
func (m *HoverMachine) OpenedAt() time.Time {
	if m == nil {
		return time.Time{}
	}
	return m.opened
}

// LeaveAt reports when the leave grace ends, zero if no leave is pending.
func (m *HoverMachine) LeaveAt() time.Time {
	if m == nil {
		return time.Time{}
	}
	return m.leaveAt
}

// OverlayHovered reports whether the pointer is over the rendered card.
func (m *HoverMachine) OverlayHovered() bool {
	return m != nil && m.overlayHovered
}

func (m *HoverMachine) resetKeepMute() {
	muted, mutedOff, last := m.muted, m.mutedOff, m.last
	*m = HoverMachine{policy: m.policy, muted: muted, mutedOff: mutedOff, last: last}
}
