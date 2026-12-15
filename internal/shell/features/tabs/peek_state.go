package tabs

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/popup"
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

// phase aliases the shared hover lifecycle phases for this feature.
type phase = popup.HoverPhase

const (
	phaseIdle    = popup.HoverIdle
	phaseWaiting = popup.HoverWaiting
	phaseShown   = popup.HoverShown
	phaseClosing = popup.HoverClosing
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
	// Phase is the shared lifecycle phase after this update.
	Phase phase
}

// state is one window's card lifecycle and placement. The lifecycle itself
// (dwell, leave grace, fade, mute) lives in the shared popup.HoverMachine;
// this type keeps only the tab provider's content facts and placed rect.
type state struct {
	machine *popup.HoverMachine

	tabID string
	path  string
	title string
	image bool

	// scroll is the hovered tab's own pane offset in page DIPs: the card shows
	// what switching to that tab would show, not the top of the file.
	scroll float32
	target ui.Rect
}

func tabsHoverPolicy() popup.HoverPolicy {
	return popup.HoverPolicy{
		Dwell:        Dwell,
		LeaveGrace:   LeaveGrace,
		ExitDuration: ExitDuration,
		UnmuteAfter:  UnmuteAfter,
	}
}

func (s *state) ensureMachine() *popup.HoverMachine {
	if s.machine == nil {
		s.machine = popup.NewHoverMachine(tabsHoverPolicy())
	}
	return s.machine
}

// advance applies this build's hover at now. Placement and content stay here;
// the shared machine owns the lifecycle transitions and mute.
func (s *state) advance(now time.Time, hover Hover, windowW float32) change {
	m := s.ensureMachine()
	in := popup.HoverInput{Target: hover.TabID, Valid: hover.Valid && hover.TabID != ""}
	hc := m.Update(now, in)
	ch := change{
		Entered:   hc.Entered,
		Opened:    hc.Opened,
		Returned:  hc.Returned,
		Fade:      hc.Fade,
		Dismissed: hc.Dismissed,
		Showing:   hc.Showing,
		Due:       hc.Due,
		Phase:     hc.Phase,
	}
	if hc.Entered {
		s.tabID, s.path, s.title, s.image = hover.TabID, hover.Path, hover.Title, hover.Image
	}
	if hc.Dismissed {
		s.tabID, s.path, s.title, s.image = "", "", "", false
		s.scroll = 0
		s.target = ui.Rect{}
	}
	if hc.Input.Valid {
		previous := s.target
		s.target = Place(hover.Rect, windowW)
		if hc.Showing && s.target != previous {
			ch.Moved = true
		}
	}
	return ch
}

// mute suppresses the card for the visit that starts on tabID.
func (s *state) mute(tabID string, now time.Time) {
	s.ensureMachine().Mute(tabID, now)
}

// clear ends the card's life entirely, mute included.
func (s *state) clear() {
	s.ensureMachine().Clear()
	s.tabID, s.path, s.title, s.image = "", "", "", false
	s.scroll = 0
	s.target = ui.Rect{}
}

func (s *state) currentPhase() phase {
	if s == nil || s.machine == nil {
		return phaseIdle
	}
	return s.machine.Phase()
}

func (s *state) showing() bool {
	return s != nil && s.machine != nil && s.machine.Showing()
}

func (s *state) openedAt() time.Time {
	if s == nil || s.machine == nil {
		return time.Time{}
	}
	return s.machine.OpenedAt()
}
