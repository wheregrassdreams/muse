package tabs

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// revealDuration is how long the strip takes to bring an activated tab
	// into view. It is about one wheel's own glide, so an activation answers
	// at the pace the hand already knows.
	revealDuration = 200 * time.Millisecond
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
	reveal   revealTween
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

// revealTween is one activation's scroll animation. to is the offset that
// shows the tab; it is followed while the tween runs, because a tab growing in
// widens the strip under the tween.
type revealTween struct {
	from, to float32
	start    time.Time
	running  bool
}

// exit is a tab that closed and still shrinks out, so the tabs after it slide
// left instead of jumping.
type exit struct {
	tab   Tab
	at    int
	full  float32
	start time.Time
	width float32
}

// window returns the memory of the strip that c draws.
func (m *Motion) window(c *ui.Context) *windowMotion {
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
func (m *Motion) moving(c *ui.Context) bool {
	w := m.window(c)
	return w.reveal.running || len(w.entered) > 0 || len(w.exits) > 0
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
func (m *Motion) settle(c *ui.Context, tabs []Tab, widths []float32, dragging bool) ([]acting, []exit) {
	w := m.window(c)
	now := c.Now()
	shown := make([]acting, len(tabs))
	for i := range shown {
		shown[i] = acting{width: widths[i], ink: 1}
	}
	// A strip nobody can see adopts what it finds: a restored session shows
	// its six tabs at once, nothing grows in behind a hidden window, and a
	// desktop asking for less motion gets its tabs without the growth.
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
	}
	if w.entered == nil {
		w.entered = map[string]time.Time{}
	}
	for i, tab := range tabs {
		if start, ok := w.entered[tab.ID]; ok {
			p := progress(now, start, growDuration)
			if p >= 1 {
				delete(w.entered, tab.ID)
				continue
			}
			shown[i] = acting{width: widths[i] * ui.EaseOut(p), ink: inkAt(p)}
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
		w.exits = append(w.exits, exit{
			tab: old, at: i, full: w.lastWidths[old.ID],
			start: now, width: w.lastWidths[old.ID],
		})
	}
}

// advanceExits narrows the ghosts by this frame and drops the ones that are
// gone. A strip that closed many tabs at once keeps only the last few, since
// the others would only paint over each other.
func (w *windowMotion) advanceExits(now time.Time) []exit {
	const most = 8
	kept := w.exits[:0]
	for _, e := range w.exits {
		p := progress(now, e.start, growDuration)
		if p >= 1 {
			continue
		}
		e.width = e.full * (1 - ui.EaseOut(p))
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
func (m *Motion) reveal(c *ui.Context, model ViewModel, widths []float32, homeRoom float32) {
	scroll := model.Scroll
	if scroll == nil {
		return
	}
	w := m.window(c)
	active := activeKey(model, homeRoom)
	if !w.revealed {
		// The strip's first frame has no laid-out viewport to judge yet: wait
		// for the frame that measures it, then put the tab it restored with
		// in view at once. Startup is a restore, not an activation, so the
		// strip does not scroll into place in front of the user.
		w.active = active
		if scroll.Bounds(c).H <= 0 {
			return
		}
		w.revealed = true
		if target, ok := revealTarget(c, model, widths, homeRoom, active); ok {
			scroll.X = target
		}
		return
	}
	hidden := c.WindowHidden()
	if hidden {
		// Nobody can see the strip: adopt the activation instead of
		// animating a scroll that would run out of sight.
		w.active = active
		w.reveal.running = false
		return
	}
	if active != w.active {
		w.active = active
		w.reveal.running = false
		if target, ok := revealTarget(c, model, widths, homeRoom, active); ok {
			w.reveal = revealTween{from: scroll.X, to: target, start: c.Now()}
			if c.Preferences().ReduceMotion {
				scroll.X = target
				return
			}
			w.reveal.running = true
		}
	}
	if !w.reveal.running {
		return
	}
	// The tab may still be growing in, which widens the strip: follow the
	// offset that shows it rather than the one it wanted when it was narrower.
	if target, ok := revealTarget(c, model, widths, homeRoom, active); ok {
		w.reveal.to = target
	}
	p := progress(c.Now(), w.reveal.start, revealDuration)
	if p >= 1 {
		scroll.X = max(0, min(w.reveal.to, scroll.MaxX))
		w.reveal.running = false
		return
	}
	scroll.X = max(0, min(w.reveal.from+(w.reveal.to-w.reveal.from)*ui.EaseOut(p), scroll.MaxX))
}

// stop ends the reveal tween the window c draws. The user scrolling the strip
// takes over from it, as a wheel's own glide gives way to the hand.
func (m *Motion) stop(c *ui.Context) {
	if m == nil {
		return
	}
	m.window(c).reveal.running = false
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

// revealTarget is the scroll offset that shows the active tab whole, with a
// margin at the strip's edge, and whether there is anything to scroll: a strip
// that does not overflow keeps its place.
func revealTarget(c *ui.Context, model ViewModel, widths []float32, homeRoom float32, active string) (float32, bool) {
	scroll := model.Scroll
	if scroll == nil || scroll.MaxX <= 0 || active == "" {
		return 0, false
	}
	room := scroll.Bounds(c)
	if room.W <= 0 {
		return 0, false
	}
	left, width := float32(0), float32(0)
	if active == homeKey {
		if homeRoom <= 0 {
			return 0, false
		}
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
		left = homeRoom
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

// progress is how far an animation that started at start has gone, from 0 to 1.
func progress(now, start time.Time, d time.Duration) float32 {
	if d <= 0 {
		return 1
	}
	return max(0, min(float32(now.Sub(start))/float32(d), 1))
}

// inkAt fades a growing tab's content in over the second half of its growth:
// the width arrives first, the label just behind it.
func inkAt(p float32) float32 {
	return max(0, min((p-0.5)*2, 1))
}
