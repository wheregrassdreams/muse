package motion

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Tween is a fixed-duration move on a curve: duration and curve are its whole
// definition. It is the right primitive for something that appears or leaves
// once and has no interaction to track — an entrance scale or fade, a tab
// growing or shrinking. It is sampled from the clock rather than stepped per
// frame, so it is frame-rate independent by construction.
//
// A tween restarts if it is interrupted, which is exactly wrong for anything
// the pointer follows: there is no velocity to carry across a retarget, and a
// symmetric curve spends its first frames at rest. Reach for Spring there.
type Tween struct {
	From, To float32
	Start    time.Time
	Duration time.Duration
	// Curve shapes progress 0..1; nil is linear. ui.EaseOut and ui.EaseInOut
	// are the house curves.
	Curve ui.Easing
}

// Progress is how far the tween has gone, 0..1, before the curve is applied.
func (t Tween) Progress(now time.Time) float32 {
	if t.Duration <= 0 {
		return 1
	}
	return max(0, min(float32(now.Sub(t.Start))/float32(t.Duration), 1))
}

// At is the tween's value at now: From to To along its curve. A tween that has
// not started yet is at From, so a tween armed for the next frame does not leap
// to its end when sampled early.
func (t Tween) At(now time.Time) float32 {
	p := t.Progress(now)
	if t.Curve != nil {
		p = t.Curve(p)
	}
	return t.From + (t.To-t.From)*p
}

// Done reports whether the tween has reached its end.
func (t Tween) Done(now time.Time) bool {
	return !now.Before(t.Start.Add(t.Duration))
}
