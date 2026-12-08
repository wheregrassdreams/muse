package floattoolbar

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/motion"
)

// The bar's ink leaves on its own track, over the box's own travel: in fast,
// out a touch quicker, on the house ease. They are the trail panel's own
// times, so every floating surface in the app opens and leaves alike.
const (
	FadeIn  = 140 * time.Millisecond
	FadeOut = 120 * time.Millisecond
)

// Clock books one toolbar's transitions: the rect spring that carries the
// bar between its places and the ink tween that fades it in and out. The
// family keeps no state between frames, so the host owns the clock and hands
// it back with its own time in — the same contract the table handle clock
// follows. One editor has one structural selection, so one clock serves the
// family's members.
type Clock struct {
	key    string
	open   bool
	spring motion.RectSpring
	fade   motion.Tween
}

// Phase points the bar at shown/not and reports where to draw it, the veil
// to draw it with, and whether the motion asks for another frame. A bar
// appearing for the first time — or on another table, a key change — is
// seeded Rise below its place, so it rises in; a bar whose place moves while
// it stays open springs there, carrying its momentum; a bar dismissed fades
// in place and is forgotten once both have settled. Under reduced motion
// everything lands at once.
func (k *Clock) Phase(key string, target ui.Rect, shown bool, now time.Time, still bool) (ui.Rect, float32, bool) {
	switch {
	case shown && (!k.open || k.key != key):
		// A bar appearing for the first time starts just under its place and
		// rises into it, fading from nothing; a bar re-keyed by a selection
		// that moved to another table starts over the same way.
		k.key, k.open = key, true
		k.spring = motion.RectSpring{Value: seed(target), Target: target, At: now}
		k.fade = motion.Tween{From: 0, To: 1, Start: now, Duration: FadeIn, Curve: ui.EaseOut}
	case shown:
		// A resting spring's clock is as old as its rest: anchoring the
		// retarget is what keeps the move starting now instead of
		// integrating the whole idle gap at once.
		if k.spring.Target != target {
			k.spring.Target = target
			k.spring.At = now
		}
	case k.open:
		// The ink leaves on its own curve while the box stays where it is.
		k.open = false
		k.fade = motion.Tween{From: k.veil(now), To: 0, Start: now, Duration: FadeOut, Curve: ui.EaseOut}
	}
	if still {
		k.spring.Value, k.spring.Velocity = k.spring.Target, ui.Rect{}
	} else {
		k.spring.Advance(now)
	}
	veil := k.veil(now)
	if still {
		if k.open {
			veil = 1
		} else {
			veil = 0
		}
	}
	// Under reduced motion the box and ink land at once: the fade's own
	// clock is not what the bar is waiting on.
	settled := k.spring.Landed() && (still || k.fade.Done(now))
	// A bar that has faded away and stopped moving is nothing left to time.
	if !k.open && veil <= 0.01 && settled {
		*k = Clock{}
		return ui.Rect{}, 0, false
	}
	return k.spring.Value, veil, !settled
}

// veil is the ink on the bar this frame.
func (k *Clock) veil(now time.Time) float32 {
	if k.fade.Duration == 0 {
		return 0
	}
	return max(0, min(1, k.fade.At(now)))
}

// seed is where a bar's first frame stands: Rise below its place.
func seed(target ui.Rect) ui.Rect {
	target.Y += Rise
	return target
}
