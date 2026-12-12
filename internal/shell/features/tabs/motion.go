package tabs

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

const (
	// revealMargin is the room kept between a revealed tab and the strip's
	// edge, so it never comes to rest against the overflow fade.
	revealMargin float32 = 12
	// growDuration is how long a tab takes to grow in, or to shrink out after
	// a close. Browsers take about this long, short enough to ride the click.
	growDuration = 160 * time.Millisecond
	// homeKey names the Home pill in the strip's motion memory: it is not a
	// tab, but choosing it is an activation the strip has to reveal too.
	homeKey = "\x00home"
)

// Motion is the strip's memory between frames of what moves by itself: the
// tabs growing in and shrinking out, and the scroll tween that brings a newly
// activated tab into view. The host keeps one with the reorder state, which it
// already hands the strip every frame.
//
// Motion is shared by every window of one app, as the reorder state is, so its
// memory is kept per window: a torn-out window revealing its own active tab
// must not scroll the source window's strip.
type Motion struct {
	windows map[*ui.Context]*windowMotion
}

// windowMotion is one window's strip memory.
type windowMotion struct {
	// drawn is false until the strip has drawn while its window was showing.
	// A restored session, a strip appearing, and a window nobody is looking
	// at all adopt their tabs at full width instead of growing them in.
	drawn bool
	// active is the tab, or homeKey, the strip showed active last frame, so a
	// change is an activation.
	active   string
	revealed bool
	// reveal is the activation's scroll, on the house spring: it follows the
	// offset that shows the tab and an activation mid-flight only moves that
	// target, so the strip keeps its speed instead of restarting a leg.
	reveal        motion.Spring
	revealRunning bool
	// entered is when each tab started growing in.
	entered map[string]time.Time
	// last is the strip's tabs last frame and lastWidths their settled
	// widths, so a tab that leaves can shrink out from where it showed. A tab
	// that was not there last frame is a tab growing in.
	last       []Tab
	lastWidths map[string]float32
	// exits are the tabs shrinking out after a close.
	exits []exit
}

// exit is a tab that closed and still shrinks out, so the tabs after it slide
// left instead of jumping.
type exit struct {
	tab   Tab
	at    int
	full  float32
	start time.Time
	width float32
	// ink is how visible the leaving pill's content is: the entrance run
	// backwards, so the label goes before the width does. A ghost that kept
	// its ink to the end would read as a pill standing still.
	ink float32
}

// window returns the memory of the strip that c draws.
func (m *Motion) window() *windowMotion {
	c := ui.Current()
	if m.windows == nil {
		m.windows = map[*ui.Context]*windowMotion{}
	}
	w := m.windows[c]
	if w == nil {
		w = &windowMotion{}
		m.windows[c] = w
	}
	return w
}

// moving reports whether the strip is animating something in the window c
// draws, so its view asks for the frames that carry it on.
func (m *Motion) moving() bool {
	w := m.window()
	return w.revealRunning || len(w.entered) > 0 || len(w.exits) > 0
}

// acting is one tab's entrance on this frame: how much of its width it shows,
// and how visible its content is.
type acting struct {
	width float32
	ink   float32
}

// settle moves the tabs that enter and leave on by this frame. It returns how
// wide each tab shows now and how visible its content is, and the ghosts of the
// tabs still shrinking out, in the order they stood.
func (m *Motion) settle(tabs []Tab, widths []float32, dragging bool) ([]acting, []exit) {
	c := ui.Current()
	w := m.window()
	now := c.Now()
	shown := make([]acting, len(tabs))
	for i := range shown {
		shown[i] = acting{width: widths[i], ink: 1}
	}
	// A strip nobody can see adopts what it finds: a restored session shows
	// its six tabs at once, nothing grows in behind a hidden window, and a
	// desktop asking for less motion gets its tabs without the growth.
	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if !w.drawn || c.WindowHidden() || c.Preferences().ReduceMotion {
		w.adopt(tabs, widths)
		return shown, nil
	}
	// A reorder owns the pills' places while it is in flight: a closing ghost
	// would fight the gap the drag opens.
	if dragging {
		w.exits = nil
	} else {
		w.close(tabs, now)
		// A tab that comes back takes its place again: opening one after a
		// close reuses the lowest free id, so the new pill would grow in beside
		// the shrinking ghost of the pill it used to be. The ghost belongs to
		// the tab, not to the id, so it goes when the tab returns.
		w.exits = w.withoutReturned(tabs)
	}
	if w.entered == nil {
		w.entered = map[string]time.Time{}
	}
	for i, tab := range tabs {
		if start, ok := w.entered[tab.ID]; ok {
			// A tab growing in is an arrival, not a tracking: a fixed 160 ms
			// tween on the house ease, with its label behind the width.
			grow := motion.Tween{From: 0, To: widths[i], Start: start, Duration: growDuration, Curve: ui.EaseOut}
			if grow.Done(now) {
				delete(w.entered, tab.ID)
				continue
			}
			shown[i] = acting{width: grow.At(now), ink: inkAt(grow.Progress(now))}
			continue
		}
		if w.wasDrawn(tab.ID) {
			continue
		}
		// The tab is new to the strip: it grows from no width, and its label
		// comes in over the second half of the growth.
		w.entered[tab.ID] = now
		shown[i] = acting{width: 0, ink: 0}
	}
	w.exits = w.advanceExits(now)
	w.last = append(w.last[:0], tabs...)
	w.lastWidths = make(map[string]float32, len(tabs))
	for i, tab := range tabs {
		w.lastWidths[tab.ID] = widths[i]
	}
	return shown, w.exits
}

// adopt takes the tabs the strip finds as already shown: the first frame of a
// session, or one drawn where nobody could see it.
func (w *windowMotion) adopt(tabs []Tab, widths []float32) {
	w.drawn = true
	w.last = append(w.last[:0], tabs...)
	w.lastWidths = make(map[string]float32, len(tabs))
	for i, tab := range tabs {
		w.lastWidths[tab.ID] = widths[i]
	}
	w.entered = nil
	w.exits = nil
}

// wasDrawn reports whether the tabs the strip last drew held id.
func (w *windowMotion) wasDrawn(id string) bool {
	for _, tab := range w.last {
		if tab.ID == id {
			return true
		}
	}
	return false
}

// close starts the shrink of every tab the strip drew last frame and does not
// now. Its place is where it stood, so the tabs after it slide left as it
// narrows rather than jumping.
func (w *windowMotion) close(tabs []Tab, now time.Time) {
	present := make(map[string]bool, len(tabs))
	for _, tab := range tabs {
		present[tab.ID] = true
	}
	for i, old := range w.last {
		if present[old.ID] {
			continue
		}
		delete(w.entered, old.ID)
		// The chosen state belongs to the strip, not to the pill: the tab that
		// stays has already taken it this frame, and a ghost that kept it would
		// be painted as a chosen pill exactly where the closed one stood — in
		// the joined style, a second sheet of paper glued to the page. A pill
		// that leaves is an ordinary pill from the moment it leaves.
		old.Active = false
		w.exits = append(w.exits, exit{
			tab: old, at: i, full: w.lastWidths[old.ID],
			start: now, width: w.lastWidths[old.ID],
		})
	}
}

// withoutReturned drops the ghosts of tabs the strip shows again. Closing a
// tab and opening another reuses the lowest free id, so the pill that grew back
// would otherwise share the strip with the ghost of the pill it was.
func (w *windowMotion) withoutReturned(tabs []Tab) []exit {
	kept := w.exits[:0]
	for _, e := range w.exits {
		returned := false
		for i := range tabs {
			if tabs[i].ID == e.tab.ID {
				returned = true
				break
			}
		}
		if !returned {
			kept = append(kept, e)
		}
	}
	return kept
}

// advanceExits narrows the ghosts by this frame and drops the ones that are
// gone. A strip that closed many tabs at once keeps only the last few, since
// the others would only paint over each other.
func (w *windowMotion) advanceExits(now time.Time) []exit {
	const most = 8
	kept := w.exits[:0]
	for _, e := range w.exits {
		// The ghost is the same arrival run backwards: full to nothing over
		// the growth's duration, so the tabs after it close ranks.
		shrink := motion.Tween{From: e.full, To: 0, Start: e.start, Duration: growDuration, Curve: ui.EaseOut}
		if shrink.Done(now) {
			continue
		}
		e.width = shrink.At(now)
		// The label and the close go before the width does, the same way the
		// entrance brings them after it: an exit whose ink outlives its motion
		// leaves a pill standing where the tab already ended.
		e.ink = inkAt(1 - shrink.Progress(now))
		kept = append(kept, e)
	}
	if len(kept) > most {
		kept = kept[len(kept)-most:]
	}
	return kept
}

// reveal scrolls the strip to the tab, or the Home pill, that became active
// this frame. A tab that already shows whole is left where it is: the strip
// only moves for one that would otherwise be cut.
func (m *Motion) reveal(model ViewModel, widths []float32, homeRoom float32) {
	c := ui.Current()
	scroll := model.Scroll
	if scroll == nil {
		return
	}
	w := m.window()
	active := activeKey(model, homeRoom)
	if !w.revealed {
		// The strip's first frame has no laid-out viewport to judge yet: wait
		// for the frame that measures it, then put the tab it restored with
		// in view at once. Startup is a restore, not an activation, so the
		// strip does not scroll into place in front of the user.
		w.active = active
		if scroll.Bounds().H <= 0 {
			return
		}
		w.revealed = true
		if target, ok := revealTarget(model, widths, homeRoom, active); ok {
			scroll.X = target
		}
		return
	}
	// TODO(mygo 1.0): c.WindowHidden() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	hidden := c.WindowHidden()
	if hidden {
		// Nobody can see the strip: adopt the activation instead of
		// animating a scroll that would run out of sight.
		w.active = active
		w.revealRunning = false
		return
	}
	if active != w.active {
		w.active = active
		if target, ok := revealTarget(model, widths, homeRoom, active); ok {
			switch {
			case c.Preferences().ReduceMotion:
				w.revealRunning = false
				scroll.X = target
				return
			case w.revealRunning:
				// A second activation mid-flight only moves the destination:
				// the strip keeps the speed it had and turns toward the new
				// tab, instead of stopping to start a fresh leg.
				w.reveal.Target = target
			default:
				w.reveal = motion.Spring{Value: scroll.X, Target: target, At: c.Now()}
				w.revealRunning = true
			}
		} else {
			w.revealRunning = false
		}
	}
	if !w.revealRunning {
		return
	}
	// The tab may still be growing in, which widens the strip: retarget to the
	// offset that shows it now. Only the target moves — the spring keeps the
	// speed it had, so an activation during a reveal redirects the strip
	// instead of stopping it at a new leg's start.
	if target, ok := revealTarget(model, widths, homeRoom, active); ok {
		w.reveal.Target = target
	}
	w.reveal.Advance(c.Now())
	scroll.X = max(0, min(w.reveal.Value, scroll.MaxX))
	if w.reveal.Landed() {
		w.revealRunning = false
	}
}

// stop ends the reveal spring the window c draws. The user scrolling the strip
// takes over from it, as a wheel's own glide gives way to the hand.
func (m *Motion) stop() {
	if m == nil {
		return
	}
	w := m.window()
	w.revealRunning = false
	// The hand takes over: the spring may not push the strip again from the
	// speed it had when the wheel arrived.
	w.reveal.Velocity = 0
	w.reveal.Target = w.reveal.Value
}

// activeKey names what the strip shows as its location: the active tab, or the
// Home pill, which is not a tab but is an activation all the same.
func activeKey(model ViewModel, homeRoom float32) string {
	if model.HomeActive && homeRoom > 0 {
		return homeKey
	}
	for _, tab := range model.Tabs {
		if tab.Active {
			return tab.ID
		}
	}
	return ""
}

// contentLead is the air the strip's first item keeps inside the scrolling
// content: the chrome grid's inset. The bar carries none of it, so the scroll's
// clip — and the overflow fade drawn on it — is the bar's own edge. A flat bar
// with history buttons keeps that air in its fixed button cluster instead, so
// the content starts at zero there.
func contentLead(m ViewModel) float32 {
	if m.Mode == Flat && m.ShowHistory {
		return 0
	}
	return barPadding
}

// revealTarget is the scroll offset that shows the active tab whole, with a
// margin at the strip's edge, and whether there is anything to scroll: a strip
// that does not overflow keeps its place.
func revealTarget(model ViewModel, widths []float32, homeRoom float32, active string) (float32, bool) {
	scroll := model.Scroll
	if scroll == nil || scroll.MaxX <= 0 || active == "" {
		return 0, false
	}
	room := scroll.Bounds()
	if room.W <= 0 {
		return 0, false
	}
	left, width := float32(0), float32(0)
	if active == homeKey {
		if homeRoom <= 0 {
			return 0, false
		}
		left = contentLead(model)
		width = tabHeight
	} else {
		index := -1
		for i, tab := range model.Tabs {
			if tab.ID == active {
				index = i
				break
			}
		}
		if index < 0 {
			return 0, false
		}
		left = contentLead(model) + homeRoom
		for i := 0; i < index; i++ {
			left += widths[i] + tabGap
		}
		width = widths[index]
	}
	target := scrollOffset(scroll.X, room.W, left, width, revealMargin)
	target = max(0, min(target, scroll.MaxX))
	if target == scroll.X {
		return 0, false
	}
	return target, true
}

// scrollOffset is where the strip must scroll to show the item at left with
// the given width whole, margin away from either edge, when it shows from x in
// a viewport of width. An item too wide to show with both margins keeps its
// start in view instead.
func scrollOffset(x, viewport, left, width, margin float32) float32 {
	if width+2*margin >= viewport {
		return left
	}
	switch {
	case left-margin < x:
		return left - margin
	case left+width+margin > x+viewport:
		return left + width + margin - viewport
	}
	return x
}

// inkAt fades a growing tab's content in over the second half of its growth:
// the width arrives first, the label just behind it.
func inkAt(p float32) float32 {
	return max(0, min((p-0.5)*2, 1))
}
