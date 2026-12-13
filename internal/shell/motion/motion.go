// Package motion is the shell's small, pure motion kernel. It owns time,
// easing, interruption and reduced-motion policy; hosts own the signals that
// drive it. Nothing here imports a feature, a window or ui.Current.
package motion

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Easing maps linear progress in [0,1] to eased progress.
type Easing func(float32) float32

var (
	// Linear is no easing.
	Linear Easing = func(t float32) float32 { return clamp01(t) }
	// EaseOutCubic decelerates into the target.
	EaseOutCubic Easing = func(t float32) float32 {
		t = clamp01(t)
		return 1 - cube(1-t)
	}
	// EaseInOutCubic accelerates then decelerates.
	EaseInOutCubic Easing = func(t float32) float32 {
		t = clamp01(t)
		if t < 0.5 {
			return 4 * t * t * t
		}
		return 1 - cube(-2*t+2)/2
	}
)

// ReducedPolicy is what a spec does when the user asks for less motion.
type ReducedPolicy uint8

const (
	// ReducedKeep plays the full motion (the default for essential feedback).
	ReducedKeep ReducedPolicy = iota
	// ReducedInstant jumps to the final value.
	ReducedInstant
	// ReducedShorten keeps the motion but caps it at ShortenCap.
	ReducedShorten
)

// ShortenCap is the longest motion played under ReducedShorten.
const ShortenCap = 60 * time.Millisecond

// Spec describes one transition.
type Spec struct {
	Duration time.Duration
	Delay    time.Duration
	Ease     Easing
	Reduced  ReducedPolicy
}

// Normalized returns a spec with a usable easing and non-negative times.
func (s Spec) Normalized() Spec {
	if s.Ease == nil {
		s.Ease = EaseOutCubic
	}
	if s.Duration < 0 {
		s.Duration = 0
	}
	if s.Delay < 0 {
		s.Delay = 0
	}
	return s
}

// Progress returns eased progress for elapsed, honoring reduced motion.
func (s Spec) Progress(elapsed time.Duration, reduced bool) float32 {
	s = s.Normalized()
	if reduced {
		switch s.Reduced {
		case ReducedInstant:
			return 1
		case ReducedShorten:
			if s.Duration > ShortenCap {
				s.Duration = ShortenCap
			}
		}
	}
	elapsed -= s.Delay
	if elapsed <= 0 {
		return 0
	}
	if s.Duration == 0 || elapsed >= s.Duration {
		return 1
	}
	return clamp01(s.Ease(float32(elapsed) / float32(s.Duration)))
}

// Track is one scalar transition. It stores the value at the interruption
// point, not the original start, so retargeting continues from where the
// previous motion stopped.
type Track struct {
	From  float32
	To    float32
	Spec  Spec
	Start time.Time
}

// NewTrack starts a track at now from -> to.
func NewTrack(from, to float32, spec Spec, now time.Time) Track {
	return Track{From: from, To: to, Spec: spec, Start: now}
}

// At returns the value at now. A zero Start means now.
func (t Track) At(now time.Time, reduced bool) float32 {
	if t.Start.IsZero() {
		t.Start = now
	}
	p := t.Spec.Progress(now.Sub(t.Start), reduced)
	return t.From + (t.To-t.From)*p
}

// Done reports whether the track has reached its target.
func (t Track) Done(now time.Time, reduced bool) bool {
	return t.Spec.Progress(now.Sub(t.Start), reduced) >= 1
}

// RectTrack is a track for a rectangle.
type RectTrack struct {
	From  ui.Rect
	To    ui.Rect
	Spec  Spec
	Start time.Time
}

// NewRectTrack starts a rectangle track at now.
func NewRectTrack(from, to ui.Rect, spec Spec, now time.Time) RectTrack {
	return RectTrack{From: from, To: to, Spec: spec, Start: now}
}

// At returns the rectangle at now.
func (t RectTrack) At(now time.Time, reduced bool) ui.Rect {
	p := t.Spec.Progress(now.Sub(t.Start), reduced)
	return ui.Rect{
		X: t.From.X + (t.To.X-t.From.X)*p,
		Y: t.From.Y + (t.To.Y-t.From.Y)*p,
		W: t.From.W + (t.To.W-t.From.W)*p,
		H: t.From.H + (t.To.H-t.From.H)*p,
	}
}

// InterpolateRects interpolates every id present in either map. Missing sides
// collapse to the other side, so an inserted item grows from its target and a
// removed item shrinks toward it.
func InterpolateRects(from, to map[string]ui.Rect, p float32) map[string]ui.Rect {
	p = clamp01(p)
	out := make(map[string]ui.Rect, len(to))
	for id, target := range to {
		start, ok := from[id]
		if !ok {
			start = target
		}
		out[id] = lerpRect(start, target, p)
	}
	for id, start := range from {
		if _, ok := to[id]; ok {
			continue
		}
		out[id] = lerpRect(start, start, p)
	}
	return out
}

func lerpRect(a, b ui.Rect, p float32) ui.Rect {
	return ui.Rect{
		X: a.X + (b.X-a.X)*p,
		Y: a.Y + (b.Y-a.Y)*p,
		W: a.W + (b.W-a.W)*p,
		H: a.H + (b.H-a.H)*p,
	}
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func cube(v float32) float32 { return v * v * v }

// Layout is a rect-map transition for list reorder and gap motion. From is
// the layout before the change, To the target; missing ids collapse to the
// side that exists.
type Layout struct {
	From  map[string]ui.Rect
	To    map[string]ui.Rect
	Spec  Spec
	Start time.Time
}

// NewLayout starts a rect-map transition at now.
func NewLayout(from, to map[string]ui.Rect, spec Spec, now time.Time) Layout {
	return Layout{From: from, To: to, Spec: spec, Start: now}
}

// At returns the interpolated rects at now.
func (l Layout) At(now time.Time, reduced bool) map[string]ui.Rect {
	p := l.Spec.Progress(now.Sub(l.Start), reduced)
	return InterpolateRects(l.From, l.To, p)
}

// Done reports whether the layout transition has finished.
func (l Layout) Done(now time.Time, reduced bool) bool {
	return l.Spec.Progress(now.Sub(l.Start), reduced) >= 1
}
