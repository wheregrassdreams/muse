// Package paperflight is the timeline and geometry of one home card unfolding
// into the note page: the clicked sheet's rect travels to the editor's paper,
// the note is carried with it, and the overview recedes behind both.
//
// It is pure arithmetic over two rects, one progress and a clock. The
// application owns the decision to fly, the drawing, and the state around it;
// this package only answers what one frame of the flight shows, so the
// choreography can be asserted without a window.
package paperflight

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"muse/nativeui/workbench/framework/motion"
)

// The flight's timing. It is short on purpose: the click should leave at once,
// and the page should be there almost as soon as the hand is. The progress is
// one scalar that the paper, its corners and the note's place all read, so no
// edge arrives on its own.
const (
	// FlightDuration is the longest the sheet travels. The spring is usually
	// within a pixel by then; the cap is what snaps it exactly onto the page,
	// so the total never drifts with a spring's tail.
	FlightDuration = 150 * time.Millisecond
	// LandingDuration is the hand-off kept after the snap. The note's ink has
	// been on the paper all along, so this is a short guard, not a fade.
	LandingDuration = 12 * time.Millisecond
	// HomeFadeDuration is how long the overview takes to recede behind the
	// sheet. It is shorter than the flight so the sheet is seen growing, not
	// dissolving.
	HomeFadeDuration = 75 * time.Millisecond
	// SheetFadeDuration is how long the paper and its ink take to appear. It
	// starts under the overview's own card, so it only has to cover the
	// moment the sheet is wider than that card.
	SheetFadeDuration = 32 * time.Millisecond
	// HomeScale is how much the overview shrinks as it recedes.
	HomeScale float32 = 0.985
	// DefaultRadius is the corner of a sheet whose anchor did not say one:
	// the grid card's radius.
	DefaultRadius float32 = 14
)

// The progress spring. It is critically damped, so it cannot visibly pass the
// page's edge, and it starts with the click's momentum instead of easing in
// from rest. The response is short and the whole move is capped by
// FlightDuration, so the settle tail is seen but never lengthens the total.
const (
	// SpringResponse is the progress spring's period.
	SpringResponse = 115 * time.Millisecond
	// SpringDamping is 1.0: no overshoot at all.
	SpringDamping float32 = 1.0
	// SpringPush is the initial velocity as a share of the spring's angular
	// frequency. Without it a critically damped spring from rest spends its
	// first frames barely moving, which is what makes a click feel late. It
	// was 0.6 at the 145 ms period; the shorter spring needs less of a shove
	// to leave at once, and the smaller push keeps the start from snapping.
	SpringPush float32 = 0.5
	// The progress settles within this of 1, or at FlightDuration, whichever
	// comes first.
	progressSettleDistance float32 = 0.0005
	progressSettleVelocity float32 = 0.02
)

// Curve is how the progress is carried: the spring (the default) or the fixed
// ease-out the transition falls back to. Curves are here together so the two
// can be compared on the same geometry.
type Curve uint8

const (
	// SpringCurve is a critically damped spring with the click's push.
	SpringCurve Curve = iota
	// EaseOutCurve is the house ease-out over FlightDuration, with no spring
	// tail and no initial momentum.
	EaseOutCurve
)

// Anchor is where the flight starts: the clicked card's rect in window DIPs
// and the corner radius it showed.
type Anchor struct {
	Rect   ui.Rect
	Radius float32
}

// Target is where the sheet lands: the editor's paper below the tab band, in
// window DIPs, the corner radii it must wear there (top-left, top-right,
// bottom-right, bottom-left), and the page the note's content occupies. The
// page is the shell's canvas rect: the note is laid out there, so mapping the
// page to the content rect and reaching it exactly is what makes the landing
// frame identical to the plain note page.
type Target struct {
	Rect   ui.Rect
	Radius [4]float32
	Page   ui.Rect
}

// Flight is one card's journey. The zero value is no flight at all; Start is
// when the card was clicked.
type Flight struct {
	Anchor Anchor
	Start  time.Time
	// Curve is how the progress moves; the zero value is the spring.
	Curve Curve
	// progress is the spring's state, advanced by At.
	progress motion.Progress
}

// Begin starts a flight from anchor at start, on the spring.
func Begin(start time.Time, anchor Anchor) Flight {
	f := Flight{Anchor: anchor, Start: start, Curve: SpringCurve}
	if f.Anchor.Radius <= 0 {
		f.Anchor.Radius = DefaultRadius
	}
	omega := float32(2*math.Pi) / float32(SpringResponse.Seconds())
	f.progress = motion.Progress{
		Target: 1, Velocity: SpringPush * omega, At: start,
		Response: SpringResponse, Damping: SpringDamping,
		SettleDistance: progressSettleDistance, SettleVelocity: progressSettleVelocity,
	}
	return f
}

// BeginEaseOut starts the same flight on the fixed ease-out curve, for the
// comparison the design note records. The geometry and the clock are the same,
// so only how the progress moves differs.
func BeginEaseOut(start time.Time, anchor Anchor) Flight {
	f := Begin(start, anchor)
	f.Curve = EaseOutCurve
	return f
}

// At is what the flight shows at now, and whether it still has anything to
// show. A flight that has not started, has nowhere to land, or has run past
// its landing is not live, and the caller draws the plain note page.
func (f *Flight) At(now time.Time, target Target) (Frame, bool) {
	if f.Start.IsZero() || f.Anchor.Rect.W <= 1 || f.Anchor.Rect.H <= 1 ||
		target.Rect.W <= 1 || target.Rect.H <= 1 || target.Page.W <= 1 || target.Page.H <= 1 {
		return Frame{}, false
	}
	elapsed := now.Sub(f.Start)
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed >= FlightDuration+LandingDuration {
		return Frame{}, false
	}
	flying := elapsed < FlightDuration
	var progress float32
	switch f.Curve {
	case EaseOutCurve:
		progress = ui.EaseOut(clamp01(float32(elapsed) / float32(FlightDuration)))
	default:
		if flying {
			// The cap below wins over the spring's tail: the frame at
			// FlightDuration is exactly the page, whatever the spring had left.
			f.progress.Advance(now)
			progress = clamp01(f.progress.Value)
		}
	}
	if !flying {
		progress = 1
	}
	frame := Frame{Live: true, Bare: flying, Landing: !flying, Progress: progress}
	frame.Sheet, frame.Radius = SheetAt(f.Anchor, target, progress)
	frame.Content = ContentAt(f.Anchor, target.Page, progress)
	if flying {
		fade := ui.EaseOut(clamp01(float32(elapsed) / float32(SheetFadeDuration)))
		frame.SheetAlpha = fade
		frame.ContentAlpha = fade
	} else {
		frame.SheetAlpha = 1
		frame.ContentAlpha = 1
	}
	home := ui.EaseOut(clamp01(float32(elapsed) / float32(HomeFadeDuration)))
	frame.HomeAlpha = 1 - home
	frame.HomeScale = 1 - (1-HomeScale)*ui.EaseInOut(home)
	return frame, true
}

// SheetAt is where the paper is at progress p between the anchor and the
// target, and the radii it wears there.
func SheetAt(anchor Anchor, target Target, progress float32) (ui.Rect, [4]float32) {
	p := clamp01(progress)
	rect := lerpRect(anchor.Rect, target.Rect, p)
	radius := [4]float32{}
	r := anchor.Radius
	if r <= 0 {
		r = DefaultRadius
	}
	for i := range radius {
		radius[i] = r + (target.Radius[i]-r)*p
	}
	return rect, radius
}

// ContentAt is where the note's page is at progress p: its rect travels from
// the clicked card to the canvas page, so at p=1 it is exactly the page and
// the note's own layout is untransformed.
func ContentAt(anchor Anchor, page ui.Rect, progress float32) ui.Rect {
	return lerpRect(anchor.Rect, page, clamp01(progress))
}

// Frame is one frame of the flight: where the paper and the note are, how
// opaque they are, and how the overview is leaving.
type Frame struct {
	// Live is true for a frame the flight owns.
	Live bool
	// Bare is true while the canvas must paint no paper of its own: the sheet
	// in the canvas is the page, and the shell's band takes the paper's colour
	// with Progress.
	Bare bool
	// Landing is true once the sheet has snapped onto the page.
	Landing bool
	// Progress is the eased travel, 0 at the card and 1 on the page.
	Progress float32
	// Sheet is the paper's rect this frame, in window DIPs.
	Sheet ui.Rect
	// Radius is the paper's four corner radii this frame.
	Radius [4]float32
	// SheetAlpha is how opaque the paper is.
	SheetAlpha float32
	// Content is where the note's page is mapped this frame, in window DIPs.
	Content ui.Rect
	// ContentAlpha is how opaque the note's ink is; it appears with the paper.
	ContentAlpha float32
	// HomeAlpha and HomeScale are how the overview recedes.
	HomeAlpha float32
	HomeScale float32
}

// lerpRect moves each edge of from toward to by t.
func lerpRect(from, to ui.Rect, t float32) ui.Rect {
	return ui.Rect{
		X: from.X + (to.X-from.X)*t,
		Y: from.Y + (to.Y-from.Y)*t,
		W: from.W + (to.W-from.W)*t,
		H: from.H + (to.H-from.H)*t,
	}
}

func clamp01(v float32) float32 { return max(0, min(v, 1)) }
