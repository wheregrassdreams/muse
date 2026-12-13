package tabpeek

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Hover is the pill the strip reports under the pointer, in window
// coordinates. It is a value the host reads from the strip and hands over; the
// card owns no pointer state of its own.
type Hover struct {
	TabID string
	Title string
	Path  string
	Rect  ui.Rect
	// Valid says the pointer rests on a pill at all.
	Valid bool
	// Image says the tab shows a picture rather than a page, so the card
	// loads the picture and never parses the file as a document.
	Image bool
}

// phase is one card's lifecycle. It is deliberately small: a visit waits for
// the dwell, the card shows, the leave grace keeps it, and the fade ends it.
type phase uint8

const (
	phaseIdle phase = iota
	// phaseWaiting is a pointer resting on a pill that has not met the dwell
	// yet. Nothing is drawn.
	phaseWaiting
	// phaseShown is the card on screen, whether the pointer is still on the
	// pill or crossing the leave grace.
	phaseShown
	// phaseClosing is the leave grace over: the card is fading out and ends at
	// leaveAt plus ExitDuration.
	phaseClosing
)

// change is what one lifecycle advance did, so the controller can move the
// card's animated values and load the page it now shows. It is an event, not
// state: a build applies it once.
type change struct {
	// Entered is a new pill under the pointer; the page and its cached sample
	// are the new tab's.
	Entered bool
	// Opened is the dwell met: the card's entrance starts now.
	Opened bool
	// Moved is a shown card whose pill changed: one card travels to the new
	// place rather than closing and opening.
	Moved bool
	// Returned is a pointer back on the card during its leave grace or fade:
	// the exit stops and the card stays.
	Returned bool
	// Fade is the grace ending: the exit starts now.
	Fade bool
	// Dismissed is the card gone (a quick pass that never opened, or a fade
	// that finished).
	Dismissed bool
	// Showing says a card is on screen this build.
	Showing bool
	// Due is when the card next has to look at the clock, exactly: the dwell
	// deadline, the grace deadline, or the fade's end. Zero means no timer.
	Due time.Time
}

// state is one window's card lifecycle and placement. It holds no pixels and
// no page: only where the card is, which pill it serves, and when it appears
// and leaves.
type state struct {
	phase phase

	tabID string
	path  string
	title string
	image bool

	// entered is when the pointer began the current pill visit; opened when
	// the card's entrance started. Both are read for diagnostics and motion.
	entered time.Time
	opened  time.Time
	// leaveAt is the end of the leave grace, and the start of the fade. Zero
	// while the pointer is still on the pill.
	leaveAt time.Time

	target ui.Rect
	// scroll is the hovered tab's own pane offset in page DIPs: the card shows
	// what switching to that tab would show, not the top of the file.
	scroll float32

	// muted is the pill a click just settled, and mutedOff when the pointer was
	// first seen off it. The visit that began with a click raises no card. The
	// mute lifts when the pointer rests on another pill, or when it has been
	// off this one long enough that coming back is a new visit — not on a
	// single frame without a hover, because switching windows produces exactly
	// one such frame.
	muted    string
	mutedOff time.Time
}

// advance applies this build's hover at now. It is the whole lifecycle: the
// dwell, the leave grace, the fade, and the mute a click leaves behind. The
// controller arms one timer for the returned deadline, so nothing polls.
func (s *state) advance(now time.Time, hover Hover, windowW float32) change {
	var ch change

	// A pill the pointer just clicked is not asking for a preview: the click
	// already did what the card would describe. The mute lifts as soon as the
	// pointer rests on another pill, or leaves this one long enough, so an
	// active pill whose title is truncated can still be previewed by coming
	// back to it.
	if s.muted != "" {
		switch {
		case hover.Valid && hover.TabID != s.muted:
			s.muted, s.mutedOff = "", time.Time{}
		case hover.Valid:
			// The pointer is back on the clicked pill. It is a new visit only
			// if it was away long enough; a retained card sees no frames while
			// the pointer is elsewhere, so the away window is measured from
			// the first frame without it, kept across builds.
			if !s.mutedOff.IsZero() && now.Sub(s.mutedOff) > UnmuteAfter {
				s.muted, s.mutedOff = "", time.Time{}
			} else {
				// Back on the pill within the window: this is still the same
				// visit, so the away time stops counting.
				s.mutedOff = time.Time{}
			}
		case s.mutedOff.IsZero():
			s.mutedOff = now
		case now.Sub(s.mutedOff) > UnmuteAfter:
			s.muted, s.mutedOff = "", time.Time{}
		}
	}
	if hover.Valid && hover.TabID == s.muted {
		hover = Hover{}
	}

	if hover.Valid {
		if hover.TabID != s.tabID {
			s.tabID, s.path, s.title, s.image = hover.TabID, hover.Path, hover.Title, hover.Image
			s.entered = now
			s.leaveAt = time.Time{}
			ch.Entered = true
			// One card travels: a shown card keeps its place in the lifecycle
			// and only retargets. A card already fading is caught mid-exit.
			switch s.phase {
			case phaseClosing:
				s.phase = phaseShown
				ch.Returned = true
			case phaseIdle:
				s.phase = phaseWaiting
			}
		}
		if !s.leaveAt.IsZero() {
			// The pointer came back before the grace ended, or during the fade:
			// the exit stops where it is.
			s.leaveAt = time.Time{}
			if s.phase == phaseClosing {
				s.phase = phaseShown
				ch.Returned = true
			}
		}
		previous := s.target
		s.target = Place(hover.Rect, windowW)
		if s.phase == phaseWaiting && now.Sub(s.entered) >= Dwell {
			s.phase = phaseShown
			s.opened = now
			ch.Opened = true
		}
		if s.phase == phaseShown && s.target != previous {
			ch.Moved = true
		}
		if s.phase == phaseWaiting {
			ch.Due = s.entered.Add(Dwell)
		}
	} else if s.phase != phaseIdle {
		switch s.phase {
		case phaseWaiting:
			// The pointer left before the dwell finished: there is nothing to
			// fade, and the state must not linger as a card that shows up
			// after the pointer is gone.
			s.resetKeepMute()
			ch.Dismissed = true
		case phaseShown:
			if s.leaveAt.IsZero() {
				s.leaveAt = now.Add(LeaveGrace)
			}
			if now.Before(s.leaveAt) {
				ch.Due = s.leaveAt
			} else {
				s.phase = phaseClosing
				ch.Fade = true
				ch.Due = s.leaveAt.Add(ExitDuration)
			}
		case phaseClosing:
			if now.Before(s.leaveAt.Add(ExitDuration)) {
				ch.Due = s.leaveAt.Add(ExitDuration)
			} else {
				s.resetKeepMute()
				ch.Dismissed = true
			}
		}
	}

	ch.Showing = s.phase == phaseShown || s.phase == phaseClosing
	return ch
}

// mute suppresses the card for the visit that starts on tabID.
func (s *state) mute(tabID string, now time.Time) {
	if tabID == "" {
		return
	}
	s.muted, s.mutedOff = tabID, time.Time{}
}

// reset ends the card's life but keeps the pill a click muted, so the reset
// that ends a cancelled dwell cannot also cancel the mute and let the card
// appear a dwell later on the same visit.
func (s *state) resetKeepMute() {
	muted, off := s.muted, s.mutedOff
	*s = state{muted: muted, mutedOff: off}
}

// clear ends the card's life entirely, mute included. It is the reset for a
// disabled card: the tooltip is the channel then and no visit is suppressed.
func (s *state) clear() { *s = state{} }
