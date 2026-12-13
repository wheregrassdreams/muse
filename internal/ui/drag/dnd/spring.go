package dnd

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// SpringDelay is how long a drag rests on a closed folder before it opens.
// Long enough not to open folders a drag only passes over, short enough to
// reach a note two levels down without waiting on purpose.
const SpringDelay = 500 * time.Millisecond

// SpringLoad is a drag's resting hover: the thing it rests on, when it got
// there, and the one timer that will open it. A surface calls Hover from its
// OnDragMove, Leave from OnDragOver(false) and on drop, and Open runs once
// per target when the delay has passed.
//
// The state lives with the host (the sidebar's DropState), not with the view:
// a rebuilt view arms nothing, and a timer armed by the previous build still
// fires. That is what makes the spring survive the frames between "the drag
// rests" and "the folder opens".
//
// A target is armed once. Repeating Hover for the same target is a no-op, so
// a still pointer does not keep restarting the wait; a different target
// cancels the old wait and starts a new one; Leave cancels without opening.
type SpringLoad struct {
	// Delay is how long the pointer must rest. Zero means SpringDelay.
	Delay time.Duration
	// Opened is the target the spring last opened, for a retained view to
	// follow. It changes once per opening.
	Opened *ui.Signal[string]
	// target is what the pointer rests on now, opened is the target the
	// spring already opened and the timer is the wait in flight.
	target string
	opened string
	armed  bool
	timer  func()
	open   func(string)
}

// NewSpringLoad returns a spring with the framework's default delay.
func NewSpringLoad() *SpringLoad {
	return &SpringLoad{Delay: SpringDelay, Opened: ui.NewSignal("")}
}

// Target is what the pointer rests on now, or "" while nothing is armed or
// after the spring has opened it.
func (s *SpringLoad) Target() string {
	if s == nil {
		return ""
	}
	return s.target
}

// OpenedTarget is the last target the spring opened, or "".
func (s *SpringLoad) OpenedTarget() string {
	if s == nil {
		return ""
	}
	return s.opened
}

// Hover reports the pointer resting on target, with open the caller's
// expansion. The timer is armed on the first report of a target and left
// alone while the same target stays under the pointer. A target that was
// already opened is not armed again until the pointer leaves it. The wait
// runs on ctx's clock, the same clock the view's frames use.
func (s *SpringLoad) Hover(ctx *ui.Context, target string, open func(string)) {
	if s == nil || ctx == nil {
		return
	}
	if target == "" {
		s.Leave()
		return
	}
	if target == s.opened {
		// It opened while the pointer stayed: the folder's next state is the
		// host's to show, and the same rest must not open it twice.
		return
	}
	if target == s.target && s.armed {
		// The target is the same rest, but the caller's callback belongs to
		// the view that reported it last: keep the one that fired's host
		// action current across a rebuild.
		s.open = open
		return
	}
	s.cancelTimer()
	s.target = target
	s.armed = true
	s.open = open
	delay := s.Delay
	if delay <= 0 {
		delay = SpringDelay
	}
	s.timer = ctx.After(delay, func() { s.fire(target) })
}

// Leave cancels a wait in flight and forgets the target, as the pointer
// leaving the row or the drag ending. A target opened by the spring is
// forgotten too, so resting on it again after leaving starts a new wait.
func (s *SpringLoad) Leave() {
	if s == nil {
		return
	}
	s.cancelTimer()
	s.target = ""
	s.armed = false
	s.open = nil
	s.opened = ""
}

// fire opens target if it is still the one the pointer rests on. The timer
// callback runs on the main thread, inside the frame after the wait, and the
// caller's open is what asks the host for a rebuilt view.
func (s *SpringLoad) fire(target string) {
	if s == nil || !s.armed || s.target != target {
		return
	}
	s.timer = nil
	s.armed = false
	s.target = ""
	s.opened = target
	open := s.open
	s.open = nil
	if s.Opened != nil {
		s.Opened.Set(target)
	}
	// The callback may replace the host state this spring lives in (the
	// sidebar clears its DropState when a folder opens), so nothing after it
	// may touch s.
	if open != nil {
		open(target)
	}
}

func (s *SpringLoad) cancelTimer() {
	if s == nil {
		return
	}
	if s.timer != nil {
		s.timer()
		s.timer = nil
	}
}
