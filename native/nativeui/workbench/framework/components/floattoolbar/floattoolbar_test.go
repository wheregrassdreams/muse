package floattoolbar

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestBarSizeIsTheButtonsAndTheirAir checks the pill the family draws: the
// buttons' rank, the gap between their boxes, and the pad at both ends.
func TestBarSizeIsTheButtonsAndTheirAir(t *testing.T) {
	w, h := measure(t, make([]Button, 5))
	if want := 5*ChipSize + 6*ButtonGap; w != want {
		t.Fatalf("five marks = %v wide, want %v", w, want)
	}
	if want := ChipSize + 2*ButtonGap; h != want {
		t.Fatalf("bar = %v tall, want %v", h, want)
	}
	if w, h := measure(t, nil); w != 0 || h != 0 {
		t.Fatalf("no buttons = %vx%v, want nothing", w, h)
	}
}

// measure runs BarSize inside a live frame. A text chip's width comes from
// the font, so the bar cannot be sized from the number of buttons alone; the
// old count-only signature is exactly the design flaw this API removes.
func measure(t *testing.T, buttons []Button) (float32, float32) {
	t.Helper()
	var w, h float32
	tt := ui.NewTester(func(c *ui.Context) {
		w, h = BarSize(c, buttons)
	}, 10, 10)
	tt.Frame()
	return w, h
}

// TestPlaceStandsAboveAndFlipsBelow checks the bar's place: a gap above the
// anchor, below it when the page has no room there, and the shared float
// inset on every edge the clamp touches.
func TestPlaceStandsAboveAndFlipsBelow(t *testing.T) {
	bounds := ui.Rect{X: 0, Y: 0, W: 600, H: 400}
	anchor := ui.Rect{X: 200, Y: 100, W: 100, H: 40}
	barW, barH := measure(t, make([]Button, 5))

	// Room above: the bar stands a gap over the anchor, left-aligned to it.
	got := Place(anchor, barW, barH, bounds)
	if got.X != anchor.X || got.Y != anchor.Y-Gap-barH {
		t.Fatalf("bar at %+v, want it above the anchor at x=%v y=%v", got, anchor.X, anchor.Y-Gap-barH)
	}

	// No room above: the bar flips below the anchor's bottom edge.
	high := anchor
	high.Y = 8
	got = Place(high, barW, barH, bounds)
	if want := high.Y + high.H + Gap; got.Y != want {
		t.Fatalf("bar at y=%v, want it below the anchor at y=%v", got.Y, want)
	}

	// A selection at the page's left edge keeps the shared float inset: the
	// same margin a floating panel keeps anywhere in the app.
	edge := anchor
	edge.X = 1
	got = Place(edge, barW, barH, bounds)
	if got.X != floatPanelInset {
		t.Fatalf("bar at x=%v, want the float inset %v", got.X, floatPanelInset)
	}

	// One at the right edge clamps inside by the same inset.
	edge.X = bounds.W - barW - 1
	got = Place(edge, barW, barH, bounds)
	if want := bounds.X + bounds.W - floatPanelInset - barW; got.X != want {
		t.Fatalf("bar at x=%v, want the right clamp %v", got.X, want)
	}
	if got.X+got.W+floatPanelInset > bounds.X+bounds.W {
		t.Fatalf("bar %+v leaves less than the inset off the page's right edge", got)
	}
}

// floatPanelInset restates the shared token the place clamps with.
const floatPanelInset float32 = 4
