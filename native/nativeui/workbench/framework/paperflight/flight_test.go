package paperflight

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// cardAt is a small sheet near the top of the overview, the size a grid card
// takes, and paperAt the editor page it opens into below the tab band: the
// paper, its radii, and the canvas page the note itself occupies.
func cardAt() Anchor {
	return Anchor{Rect: ui.Rect{X: 120, Y: 94, W: 190, H: 269}, Radius: 14}
}

func paperAt() Target {
	return Target{
		Rect:   ui.Rect{X: 24, Y: 53, W: 700, H: 640},
		Radius: [4]float32{0, 0, 10, 10},
		Page:   ui.Rect{X: 25, Y: 53, W: 698, H: 639},
	}
}

func start() time.Time { return time.Unix(1_000, 0) }

// TestTheFlightIsShortAndTheSpringIsEager: the whole move is a fifth of a
// second, and the progress is already most of the way there before a cubic
// ease-out would be halfway. That is what "the click leaves at once" means.
func TestTheFlightIsShortAndTheSpringIsEager(t *testing.T) {
	if total := FlightDuration + LandingDuration; total > 180*time.Millisecond {
		t.Fatalf("flight + landing = %v, want at most 180ms", total)
	}
	if SpringResponse > 120*time.Millisecond || SpringResponse < 110*time.Millisecond {
		t.Fatalf("spring response = %v, want the 110–120ms the design doc asks for", SpringResponse)
	}
	if SpringDamping < 0.95 || SpringDamping > 1 {
		t.Fatalf("spring damping = %v, want 0.95–1: no visible bounce past the page", SpringDamping)
	}
	at := start().Add(45 * time.Millisecond)
	spring := Begin(start(), cardAt())
	springFrame, ok := spring.At(at, paperAt())
	if !ok {
		t.Fatal("the spring flight is not live at 45ms")
	}
	ease := BeginEaseOut(start(), cardAt())
	easeFrame, ok := ease.At(at, paperAt())
	if !ok {
		t.Fatal("the ease-out flight is not live at 45ms")
	}
	if springFrame.Progress <= easeFrame.Progress+0.1 {
		t.Fatalf("spring at 45ms is %.3f, ease-out %.3f: the spring is not the eager one", springFrame.Progress, easeFrame.Progress)
	}
	if springFrame.Progress > 0.95 {
		t.Fatalf("spring at 45ms is already %.3f: the travel is gone", springFrame.Progress)
	}
}

// TestTheSheetTravelsFromTheCardToThePaper checks the first frame, the middle
// and the snap: the paper starts as the clicked card, every edge is strictly
// between the two rects midway, and the frame at FlightDuration is exactly the
// page, with the note mapped onto its own layout.
func TestTheSheetTravelsFromTheCardToThePaper(t *testing.T) {
	flight := Begin(start(), cardAt())
	target := paperAt()
	anchor := flight.Anchor.Rect

	frame, ok := flight.At(start(), target)
	if !ok {
		t.Fatal("the flight is not live on its first frame")
	}
	if frame.Sheet != anchor || frame.Content != anchor {
		t.Fatalf("first sheet/content = %+v/%+v, want the card %+v", frame.Sheet, frame.Content, anchor)
	}
	if !frame.Bare || frame.Landing {
		t.Fatalf("first frame bare=%v landing=%v", frame.Bare, frame.Landing)
	}
	if frame.HomeAlpha != 1 || frame.SheetAlpha != 0 || frame.ContentAlpha != 0 {
		t.Fatalf("first alphas home=%v sheet=%v content=%v, want 1/0/0", frame.HomeAlpha, frame.SheetAlpha, frame.ContentAlpha)
	}
	if frame.Progress != 0 {
		t.Fatalf("first progress = %v, want 0", frame.Progress)
	}
	for i, r := range frame.Radius {
		if r != 14 {
			t.Fatalf("first corner %d = %v, want the card's 14", i, r)
		}
	}

	mid, ok := flight.At(start().Add(60*time.Millisecond), target)
	if !ok {
		t.Fatal("the flight ended before 60ms")
	}
	if mid.Progress <= 0 || mid.Progress >= 1 {
		t.Fatalf("mid progress = %v, want a value between 0 and 1", mid.Progress)
	}
	if mid.Sheet.X >= anchor.X || mid.Sheet.Y >= anchor.Y {
		t.Fatalf("mid sheet %+v, want it moving toward the page from %+v", mid.Sheet, anchor)
	}
	if !(mid.Sheet.W > anchor.W && mid.Sheet.W < target.Rect.W) {
		t.Fatalf("mid sheet w = %v, want between %v and %v", mid.Sheet.W, anchor.W, target.Rect.W)
	}
	if !(mid.Sheet.H > anchor.H && mid.Sheet.H < target.Rect.H) {
		t.Fatalf("mid sheet h = %v, want between %v and %v", mid.Sheet.H, anchor.H, target.Rect.H)
	}
	// The note's page is mapped inside the sheet, and its ink is up.
	if !(mid.Content.W > anchor.W && mid.Content.W < target.Page.W && mid.Content.H > anchor.H && mid.Content.H < target.Page.H) {
		t.Fatalf("mid content = %+v, want between the card and the page", mid.Content)
	}
	if mid.ContentAlpha < 0.5 {
		t.Fatalf("mid content alpha = %v, want the note's ink on the paper", mid.ContentAlpha)
	}
	if mid.HomeAlpha > 0.5 {
		t.Fatalf("mid home alpha = %v, want the overview mostly gone", mid.HomeAlpha)
	}
	if mid.Radius[0] >= 14 || mid.Radius[0] <= 0 {
		t.Fatalf("mid top-left radius = %v, want between the card's and the page's", mid.Radius[0])
	}

	// Exactly at the cap the sheet is the page and the note is untransformed:
	// the next frame is the plain note page, with nothing left to move.
	end, ok := flight.At(start().Add(FlightDuration), target)
	if !ok {
		t.Fatal("the flight is not live on the frame it snaps")
	}
	if end.Bare || !end.Landing {
		t.Fatalf("snapped frame bare=%v landing=%v", end.Bare, end.Landing)
	}
	if end.Progress != 1 || end.Sheet != target.Rect {
		t.Fatalf("snapped sheet = %+v progress %v, want the page %+v", end.Sheet, end.Progress, target.Rect)
	}
	if end.Content != target.Page {
		t.Fatalf("snapped content = %+v, want the page %+v", end.Content, target.Page)
	}
	if end.Radius != target.Radius {
		t.Fatalf("snapped radii = %v, want %v", end.Radius, target.Radius)
	}
	if end.HomeAlpha != 0 || end.SheetAlpha != 1 || end.ContentAlpha != 1 {
		t.Fatalf("snapped alphas home=%v sheet=%v content=%v, want 0/1/1", end.HomeAlpha, end.SheetAlpha, end.ContentAlpha)
	}

	if _, ok := flight.At(start().Add(FlightDuration+LandingDuration), target); ok {
		t.Fatal("the flight is live after its landing")
	}
}

// TestTheSpringNeverPassesThePage: no overshoot, no back-tracking, and the cap
// puts it exactly on the target however much tail the spring had left.
func TestTheSpringNeverPassesThePage(t *testing.T) {
	flight := Begin(start(), cardAt())
	target := paperAt()
	last := float32(0)
	for elapsed := time.Duration(0); elapsed <= FlightDuration; elapsed += 4 * time.Millisecond {
		frame, ok := flight.At(start().Add(elapsed), target)
		if !ok {
			t.Fatalf("the flight ended at %v", elapsed)
		}
		if frame.Progress < last-1e-5 {
			t.Fatalf("progress fell at %v: %v after %v", elapsed, frame.Progress, last)
		}
		if frame.Progress > 1+1e-5 {
			t.Fatalf("progress passed the page at %v: %v", elapsed, frame.Progress)
		}
		if frame.Sheet.X < target.Rect.X-0.01 || frame.Sheet.Y < target.Rect.Y-0.01 ||
			frame.Sheet.W > target.Rect.W+0.01 || frame.Sheet.H > target.Rect.H+0.01 {
			t.Fatalf("sheet %+v passed the page %+v at %v", frame.Sheet, target.Rect, elapsed)
		}
		last = frame.Progress
	}
	end, ok := flight.At(start().Add(FlightDuration), target)
	if !ok || end.Progress != 1 || end.Sheet != target.Rect {
		t.Fatalf("the cap did not snap exactly onto the page: %+v", end.Sheet)
	}
}

// TestARetargetMidFlightCarriesTheSpring: a resize or a sidebar slide while
// the sheet is flying only moves the page it is aimed at. The progress keeps
// going from where it was (no restart), and the snap lands on the new page.
func TestARetargetMidFlightCarriesTheSpring(t *testing.T) {
	flight := Begin(start(), cardAt())
	first := paperAt()
	second := Target{
		Rect:   ui.Rect{X: 200, Y: 53, W: 420, H: 500},
		Radius: [4]float32{0, 0, 10, 10},
		Page:   ui.Rect{X: 201, Y: 53, W: 418, H: 499},
	}
	before, ok := flight.At(start().Add(50*time.Millisecond), first)
	if !ok {
		t.Fatal("the flight ended before its retarget")
	}
	after, ok := flight.At(start().Add(90*time.Millisecond), second)
	if !ok {
		t.Fatal("the flight ended on its retarget")
	}
	if after.Progress <= before.Progress {
		t.Fatalf("progress after the retarget = %v, want it carried past %v", after.Progress, before.Progress)
	}
	if after.Content.W >= before.Content.W {
		// The new page is narrower, so the mapped content must already be
		// heading for the narrower rect instead of keeping the old one.
		t.Fatalf("content after the retarget = %+v, still the old width %v", after.Content, before.Content.W)
	}
	end, ok := flight.At(start().Add(FlightDuration), second)
	if !ok {
		t.Fatal("the flight ended before the snap")
	}
	if end.Sheet != second.Rect || end.Content != second.Page {
		t.Fatalf("snapped sheet/content = %+v/%+v, want the retargeted page %+v/%+v", end.Sheet, end.Content, second.Rect, second.Page)
	}
}

// TestAFlightWithoutAGeometryNeverStarts: a card with no committed rect, a
// page with no area, or no start at all is the instant switch.
func TestAFlightWithoutAGeometryNeverStarts(t *testing.T) {
	target := paperAt()
	if _, ok := (&Flight{}).At(start(), target); ok {
		t.Fatal("a flight that never started is live")
	}
	noCard := Begin(start(), Anchor{})
	if _, ok := noCard.At(start(), target); ok {
		t.Fatal("a flight from no card is live")
	}
	flight := Begin(start(), cardAt())
	if _, ok := flight.At(start(), Target{}); ok {
		t.Fatal("a flight to no page is live")
	}
	if _, ok := flight.At(start(), Target{Rect: ui.Rect{W: 1, H: 1}}); ok {
		t.Fatal("a flight to a one-DIP page is live")
	}
	if _, ok := flight.At(start(), Target{Rect: target.Rect, Page: ui.Rect{W: 1, H: 1}}); ok {
		t.Fatal("a flight with no note page is live")
	}
	earlyFlight := Begin(start(), cardAt())
	early, ok := earlyFlight.At(start().Add(-time.Second), target)
	if !ok || early.Sheet != cardAt().Rect {
		t.Fatalf("a clock before the start shows %+v live=%v, want the card", early.Sheet, ok)
	}
}

// TestBothCurvesLandOnThePage: the ease-out fallback reads the same geometry
// and lands on the same page at the same time, so swapping the curve cannot
// move the landing frame.
func TestBothCurvesLandOnThePage(t *testing.T) {
	target := paperAt()
	spring := Begin(start(), cardAt())
	ease := BeginEaseOut(start(), cardAt())
	for _, c := range []struct {
		name string
		f    *Flight
	}{{"spring", &spring}, {"ease-out", &ease}} {
		frame, ok := c.f.At(start().Add(FlightDuration), target)
		if !ok {
			t.Fatalf("%s is not live at the cap", c.name)
		}
		if frame.Sheet != target.Rect || frame.Content != target.Page || frame.Progress != 1 {
			t.Fatalf("%s landed on %+v/%+v, want the page", c.name, frame.Sheet, frame.Content)
		}
	}
}
