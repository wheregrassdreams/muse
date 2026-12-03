// Package paperflight is the timeline and geometry of one home card unfolding
// into the note page: the clicked sheet's rect travels to the editor's paper,
// the overview recedes, and the note settles into the finished page.
//
// It is pure arithmetic over two rects and a clock. The application owns the
// decision to fly, the drawing, and the state around it; this package only
// answers what one frame of the flight shows, so the choreography can be
// asserted without a window.
package paperflight

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The flight's choreography. The whole move is 300 ms: long enough for the
// sheet to read as paper unfolding rather than a cut, short enough to ride the
// click. The rect carries most of it, and the note's ink arrives after the
// sheet has landed, so the end state is the plain note page and nothing of the
// transition survives it.
const (
	// FlightDuration is how long the sheet takes to travel from the card's
	// rect to the editor's paper.
	FlightDuration = 210 * time.Millisecond
	// LandingDuration is how long the note's content takes to fade and settle
	// onto the paper once the sheet has arrived.
	LandingDuration = 90 * time.Millisecond
	// SheetFadeDuration is how long the paper takes to become opaque. The
	// clicked card's preview is not carried into the sheet, so it dissolves
	// under the growing paper instead of vanishing on the click.
	SheetFadeDuration = 70 * time.Millisecond
	// HomeFadeDuration is how long the overview takes to recede. It clears
	// before the sheet lands, so the last third of the travel is paper over
	// the canvas.
	HomeFadeDuration = 150 * time.Millisecond
	// HomeScale is how much the overview shrinks as it recedes.
	HomeScale float32 = 0.985
	// ContentScale is where the note's content starts on the paper: a
	// thousandth smaller, so the page settles by an amount that reads as
	// weight rather than as a zoom.
	ContentScale float32 = 0.994
	// DefaultRadius is the corner of a sheet whose anchor did not say one:
	// the grid card's radius.
	DefaultRadius float32 = 14
)

// Anchor is where the flight starts: the clicked card's rect in window DIPs
// and the corner radius it showed.
type Anchor struct {
	Rect   ui.Rect
	Radius float32
}

// Target is where the sheet lands: the editor's paper below the tab band, in
// window DIPs, and the corner radii it must wear there (top-left, top-right,
// bottom-right, bottom-left).
type Target struct {
	Rect   ui.Rect
	Radius [4]float32
}

// Flight is one card's journey. The zero value is no flight at all; Start is
// when the card was clicked.
type Flight struct {
	Anchor Anchor
	Start  time.Time
}

// Begin starts a flight from anchor at start.
func Begin(start time.Time, anchor Anchor) Flight {
	if anchor.Radius <= 0 {
		anchor.Radius = DefaultRadius
	}
	return Flight{Anchor: anchor, Start: start}
}

// Live reports whether the flight has been started and can still show.
func (f Flight) Live(now time.Time, target Target) bool {
	_, ok := f.At(now, target)
	return ok
}

// At is what the flight shows at now, and whether it still has anything to
// show. A flight that has not started, has nowhere to land, or has run past
// its landing is not live, and the caller draws the plain note page.
func (f Flight) At(now time.Time, target Target) (Frame, bool) {
	if f.Start.IsZero() || f.Anchor.Rect.W <= 1 || f.Anchor.Rect.H <= 1 ||
		target.Rect.W <= 1 || target.Rect.H <= 1 {
		return Frame{}, false
	}
	elapsed := now.Sub(f.Start)
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed >= FlightDuration+LandingDuration {
		return Frame{}, false
	}
	travel := clamp01(float32(elapsed) / float32(FlightDuration))
	landing := clamp01(float32(elapsed-FlightDuration) / float32(LandingDuration))
	frame := Frame{Live: true}
	frame.Bare = elapsed < FlightDuration
	frame.Landing = !frame.Bare
	frame.Progress = ui.EaseInOut(travel)
	frame.Sheet, frame.Radius = SheetAt(f.Anchor, target, frame.Progress)
	if frame.Bare {
		// The card dissolves under the sheet before it has travelled far; the
		// sheet itself is opaque for the rest of the move.
		frame.SheetAlpha = ui.EaseOut(clamp01(float32(elapsed) / float32(SheetFadeDuration)))
		frame.ContentAlpha = 0
		frame.ContentScale = ContentScale
	} else {
		frame.SheetAlpha = 1
		frame.ContentAlpha = ui.EaseOut(landing)
		frame.ContentScale = ContentScale + (1-ContentScale)*ui.EaseInOut(landing)
	}
	home := ui.EaseOut(clamp01(float32(elapsed) / float32(HomeFadeDuration)))
	frame.HomeAlpha = 1 - home
	frame.HomeScale = 1 - (1-HomeScale)*ui.EaseInOut(home)
	return frame, true
}

// SheetAt is where the sheet is at progress p between the anchor and the
// target, and the radii it wears there. At() samples both together; a caller
// that learns the page after it sampled the flight — the overlay, whose pass
// runs after the shell has settled the sidebar's width — recomputes the
// geometry with it instead of landing on the page the frame started with.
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

// Frame is one frame of the flight: where the sheet is, how opaque it and the
// overview are, and what the note's content shows.
type Frame struct {
	// Live is true for a frame the flight owns.
	Live bool
	// Bare is true while the canvas must paint no paper of its own: the sheet
	// in the overlay is the only page, and the canvas' tab band takes the
	// paper's colour with Progress.
	Bare bool
	// Landing is true once the sheet has landed and the note is settling.
	Landing bool
	// Progress is the eased travel, 0 at the card and 1 on the paper.
	Progress float32
	// Sheet is the sheet's rect this frame, in window DIPs.
	Sheet ui.Rect
	// Radius is the sheet's four corner radii this frame.
	Radius [4]float32
	// SheetAlpha is how opaque the sheet is: the clicked card's ink is
	// replaced by plain paper over the first 70 ms.
	SheetAlpha float32
	// HomeAlpha and HomeScale are how the overview recedes.
	HomeAlpha float32
	HomeScale float32
	// ContentAlpha and ContentScale are how the note's content lands.
	ContentAlpha float32
	ContentScale float32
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
