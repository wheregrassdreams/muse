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
	// homeKey names the Home pill in the strip's motion memory: it is not a
	// tab, but choosing it is an activation the strip has to reveal too.
	homeKey = "\x00home"
)

// Motion is the strip's memory between frames of what moves by itself: the
// scroll tween that brings a newly activated tab into view. The host keeps one
// with the reorder state, which it already hands the strip every frame.
//
// Motion is shared by every window of one app, as the reorder state is, so its
// memory is kept per window: a torn-out window revealing its own active tab
// must not scroll the source window's strip.
type Motion struct {
	windows map[*ui.Context]*windowMotion
}

// windowMotion is one window's strip memory.
type windowMotion struct {
	// active is the tab, or homeKey, the strip showed active last frame, so a
	// change is an activation.
	active   string
	revealed bool
	reveal   revealTween
}

// revealTween is one activation's scroll animation. to is the offset that
// shows the tab; it is followed while the tween runs, because the strip can
// grow wider under it.
type revealTween struct {
	from, to float32
	start    time.Time
	running  bool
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
	return m.window(c).reveal.running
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
