package floattoolbar

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

// Clock books one toolbar's transitions: the four edges of the pill, which
// spring between places, and the ink that fades it in and out. The values are
// mygo's animated ones and the window's frame clock moves them; the host makes
// them while its view is made (Prepare) and reads them in the frame that draws
// the bar. One editor has one structural selection, so one clock serves the
// family's members.
type Clock struct {
	key  string
	open bool
	x, y *ui.Animated
	w, h *ui.Animated
	veil *ui.Animated
}

// Prepare makes the clock's values. It must run while the view is made: a
// value made inside a binding belongs to that run and is thrown away when the
// binding is made again. It is safe to call on every build, and does nothing
// once the values exist.
func (k *Clock) Prepare() {
	if k.x != nil {
		return
	}
	k.x = ui.NewAnimated(0, motion.HouseSpring)
	k.y = ui.NewAnimated(0, motion.HouseSpring)
	k.w = ui.NewAnimated(0, motion.HouseSpring)
	k.h = ui.NewAnimated(0, motion.HouseSpring)
	k.veil = ui.NewAnimated(0, motion.FadeIn)
}

// Phase points the bar at shown/not and reports where to draw it, the veil to
// draw it with, and whether the motion still moves. A bar appearing for the
// first time — or on another table, a key change — is seeded Rise below its
// place, so it rises in; a bar whose place moves while it stays open springs
// there, carrying its momentum; a bar dismissed fades in place on its own
// track, over the box's last place. Under reduced motion everything lands at
// once.
func (k *Clock) Phase(key string, target ui.Rect, shown bool, still bool) (ui.Rect, float32, bool) {
	if k.x == nil {
		// The host makes the values in its view (Prepare), never here: a
		// value made in the binding that reads it dies with that run.
		return ui.Rect{}, 0, false
	}
	switch {
	case shown && (!k.open || k.key != key):
		// A bar appearing for the first time starts just under its place and
		// rises into it, fading from nothing; a bar re-keyed by a selection
		// that moved to another table starts over the same way.
		k.key, k.open = key, true
		k.seed(target)
	case shown:
		k.head(target)
	case k.open:
		// The ink leaves on its own curve while the box stays where it is.
		k.open = false
		k.veil.Animate(0, motion.Fast)
	}
	if still {
		// Under reduced motion the box and ink land at once: the fade's own
		// clock is not what the bar is waiting on.
		k.land(target)
	}
	rect := ui.Rect{X: k.x.Get(), Y: k.y.Get(), W: k.w.Get(), H: k.h.Get()}
	veil := max(0, min(1, k.veil.Get()))
	settled := k.x.Settled() && k.y.Settled() && k.w.Settled() && k.h.Settled() && k.veil.Settled()
	// A bar that has faded away and stopped moving is nothing left to draw.
	if !k.open && veil <= 0.01 && settled {
		return ui.Rect{}, 0, false
	}
	return rect, veil, !settled
}

// seed starts a bar's first frame: Rise below its place, no ink, then heads
// for both.
func (k *Clock) seed(target ui.Rect) {
	k.x.Jump(target.X)
	k.y.Jump(target.Y + Rise)
	k.w.Jump(target.W)
	k.h.Jump(target.H)
	k.veil.Jump(0)
	k.head(target)
	k.veil.Animate(1, motion.FadeIn)
}

// head springs the box to target, leaving a value already headed there alone
// so a frame that only repaints retargets nothing.
func (k *Clock) head(target ui.Rect) {
	if k.x.Target() != target.X {
		k.x.Set(target.X)
	}
	if k.y.Target() != target.Y {
		k.y.Set(target.Y)
	}
	if k.w.Target() != target.W {
		k.w.Set(target.W)
	}
	if k.h.Target() != target.H {
		k.h.Set(target.H)
	}
}

// land puts the box and ink where they belong at once. A bar on its way out
// keeps the place it showed, so the dismissal reads as the ink leaving rather
// than the box jumping to nothing.
func (k *Clock) land(target ui.Rect) {
	if k.open {
		k.x.Jump(target.X)
		k.y.Jump(target.Y)
		k.w.Jump(target.W)
		k.h.Jump(target.H)
		k.veil.Jump(1)
		return
	}
	k.x.Jump(k.x.Peek())
	k.y.Jump(k.y.Peek())
	k.w.Jump(k.w.Peek())
	k.h.Jump(k.h.Peek())
	k.veil.Jump(0)
}
