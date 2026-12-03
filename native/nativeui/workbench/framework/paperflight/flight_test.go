package paperflight

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// cardAt is a small sheet near the top of the overview, the size a grid card
// takes, and paperAt the editor page it opens into below the tab band.
func cardAt() Anchor {
	return Anchor{Rect: ui.Rect{X: 120, Y: 94, W: 190, H: 269}, Radius: 14}
}

func paperAt() Target {
	return Target{Rect: ui.Rect{X: 24, Y: 53, W: 700, H: 640}, Radius: [4]float32{0, 0, 10, 10}}
}

func start() time.Time { return time.Unix(1_000, 0) }

// TestTheSheetTravelsFromTheCardToThePaper checks the timeline: it starts as
// the clicked card, is strictly inside both rects halfway through, and lands
// on the editor's page exactly.
func TestTheSheetTravelsFromTheCardToThePaper(t *testing.T) {
	flight := Begin(start(), cardAt())
	target := paperAt()
	anchor := flight.Anchor.Rect

	frame, ok := flight.At(start(), target)
	if !ok {
		t.Fatal("the flight is not live on its first frame")
	}
	if frame.Sheet != anchor {
		t.Fatalf("first sheet = %+v, want the card %+v", frame.Sheet, anchor)
	}
	if frame.Bare != true || frame.Landing {
		t.Fatalf("first frame bare=%v landing=%v, want the paper still flying", frame.Bare, frame.Landing)
	}
	if frame.HomeAlpha != 1 || frame.SheetAlpha != 0 || frame.ContentAlpha != 0 {
		t.Fatalf("first frame alphas home=%v sheet=%v content=%v, want 1/0/0",
			frame.HomeAlpha, frame.SheetAlpha, frame.ContentAlpha)
	}
	if frame.Progress != 0 {
		t.Fatalf("first progress = %v, want 0", frame.Progress)
	}
	for i, r := range frame.Radius {
		if r != 14 {
			t.Fatalf("first corner %d = %v, want the card's 14", i, r)
		}
	}

	// Halfway: every edge is strictly between the card's and the page's, so the
	// sheet is visibly growing rather than having jumped or landed.
	mid, ok := flight.At(start().Add(FlightDuration/2), target)
	if !ok {
		t.Fatal("the flight ended before its midpoint")
	}
	if mid.Progress <= 0 || mid.Progress >= 1 {
		t.Fatalf("mid progress = %v, want a value between 0 and 1", mid.Progress)
	}
	if !(mid.Sheet.X < anchor.X && mid.Sheet.X > target.Rect.X) {
		t.Fatalf("mid sheet x = %v, want between %v and %v", mid.Sheet.X, target.Rect.X, anchor.X)
	}
	if !(mid.Sheet.Y < anchor.Y && mid.Sheet.Y > target.Rect.Y) {
		t.Fatalf("mid sheet y = %v, want between %v and %v", mid.Sheet.Y, target.Rect.Y, anchor.Y)
	}
	if !(mid.Sheet.W > anchor.W && mid.Sheet.W < target.Rect.W) {
		t.Fatalf("mid sheet w = %v, want between %v and %v", mid.Sheet.W, anchor.W, target.Rect.W)
	}
	if !(mid.Sheet.H > anchor.H && mid.Sheet.H < target.Rect.H) {
		t.Fatalf("mid sheet h = %v, want between %v and %v", mid.Sheet.H, anchor.H, target.Rect.H)
	}
	if mid.SheetAlpha != 1 {
		t.Fatalf("mid sheet alpha = %v, want opaque once the fade has run", mid.SheetAlpha)
	}
	if mid.HomeAlpha <= 0 || mid.HomeAlpha >= 0.5 {
		t.Fatalf("mid home alpha = %v, want the overview mostly gone", mid.HomeAlpha)
	}
	if mid.Radius[0] >= 14 || mid.Radius[0] <= 0 {
		t.Fatalf("mid top-left radius = %v, want between the card's and the page's", mid.Radius[0])
	}

	// Exactly at the end of the travel the sheet is the page: the hand-off to
	// the shell's own paper shows no seam.
	end, ok := flight.At(start().Add(FlightDuration), target)
	if !ok {
		t.Fatal("the flight is not live on the frame it lands")
	}
	if end.Bare {
		t.Fatal("the flight still asks for a bare canvas once it has landed")
	}
	if !end.Landing {
		t.Fatal("the flight is not landing once it has landed")
	}
	if end.Sheet != target.Rect {
		t.Fatalf("landed sheet = %+v, want the page %+v", end.Sheet, target.Rect)
	}
	if end.Progress != 1 {
		t.Fatalf("landed progress = %v, want 1", end.Progress)
	}
	if end.HomeAlpha != 0 {
		t.Fatalf("landed home alpha = %v, want 0", end.HomeAlpha)
	}
	if end.ContentAlpha != 0 || math.Abs(float64(end.ContentScale-ContentScale)) > 1e-6 {
		t.Fatalf("landed content = %v/%v, want the note still hidden at 0/%v", end.ContentAlpha, end.ContentScale, ContentScale)
	}
	if end.Radius != target.Radius {
		t.Fatalf("landed radii = %v, want %v", end.Radius, target.Radius)
	}

	// And past the landing there is nothing left to draw: the plain note page.
	if _, ok := flight.At(start().Add(FlightDuration+LandingDuration), target); ok {
		t.Fatal("the flight is live after its landing")
	}
}

// TestTheNoteLandsAfterThePaper checks that the ink arrives only once the sheet
// is the page, and that it is whole at the end of the landing.
func TestTheNoteLandsAfterThePaper(t *testing.T) {
	flight := Begin(start(), cardAt())
	target := paperAt()
	late, ok := flight.At(start().Add(FlightDuration+LandingDuration/2), target)
	if !ok {
		t.Fatal("the flight is not live halfway through the landing")
	}
	if late.ContentAlpha <= 0 || late.ContentAlpha >= 1 {
		t.Fatalf("landing content alpha = %v, want it arriving", late.ContentAlpha)
	}
	if late.ContentScale <= ContentScale || late.ContentScale >= 1 {
		t.Fatalf("landing content scale = %v, want it settling", late.ContentScale)
	}
	if late.HomeAlpha != 0 || late.SheetAlpha != 1 {
		t.Fatalf("landing alphas home=%v sheet=%v, want the overview gone", late.HomeAlpha, late.SheetAlpha)
	}
	just, ok := flight.At(start().Add(FlightDuration+LandingDuration-time.Millisecond), target)
	if !ok {
		t.Fatal("the flight ended before its last millisecond")
	}
	if just.ContentAlpha < 0.9 || just.ContentScale > 1 {
		t.Fatalf("late content = %v/%v, want the note nearly whole", just.ContentAlpha, just.ContentScale)
	}
}

// TestARetargetMidFlightFinishesOnTheNewPage: a window resize during the flight
// moves the page the sheet is heading for, and the sheet still lands exactly on
// whatever the page is at the end. It never lands on a rect computed when the
// card was clicked.
func TestARetargetMidFlightFinishesOnTheNewPage(t *testing.T) {
	flight := Begin(start(), cardAt())
	first := paperAt()
	second := Target{Rect: ui.Rect{X: 200, Y: 53, W: 420, H: 500}, Radius: [4]float32{0, 0, 10, 10}}

	_, _ = flight.At(start().Add(FlightDuration/2), first)
	moved, ok := flight.At(start().Add(FlightDuration/2), second)
	if !ok {
		t.Fatal("the flight ended before its midpoint")
	}
	if moved.Sheet.X < first.Rect.X && moved.Sheet.X < second.Rect.X {
		t.Fatalf("mid sheet x = %v, not on its way to either page", moved.Sheet.X)
	}
	end, ok := flight.At(start().Add(FlightDuration), second)
	if !ok {
		t.Fatal("the flight ended before landing")
	}
	if end.Sheet != second.Rect {
		t.Fatalf("landed sheet = %+v, want the retargeted page %+v", end.Sheet, second.Rect)
	}
}

// TestAFlightWithoutAGeometryNeverStarts: a card with no committed rect, a
// page with no area, or no start at all is the instant switch.
func TestAFlightWithoutAGeometryNeverStarts(t *testing.T) {
	target := paperAt()
	if _, ok := (Flight{}).At(start(), target); ok {
		t.Fatal("a flight that never started is live")
	}
	if _, ok := Begin(start(), Anchor{}).At(start(), target); ok {
		t.Fatal("a flight from no card is live")
	}
	flight := Begin(start(), cardAt())
	if _, ok := flight.At(start(), Target{}); ok {
		t.Fatal("a flight to no page is live")
	}
	if _, ok := flight.At(start(), Target{Rect: ui.Rect{W: 1, H: 1}}); ok {
		t.Fatal("a flight to a one-DIP page is live")
	}
	// A clock that went backwards only holds the sheet at the card; it never
	// lands early or draws a negative travel.
	early, ok := flight.At(start().Add(-time.Second), target)
	if !ok || early.Sheet != flight.Anchor.Rect {
		t.Fatalf("a clock before the start shows %+v live=%v, want the card", early.Sheet, ok)
	}
}
