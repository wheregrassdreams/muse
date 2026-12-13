package floattoolbar

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// target is a bar's place; a lower one is a second bar's, for a re-keyed
// selection.
var (
	target    = ui.Rect{X: 200, Y: 100, W: 180, H: 32}
	lowerKey  = "9:20"
	lowerRect = ui.Rect{X: 200, Y: 260, W: 180, H: 32}
)

// newClock makes a clock and the window its values belong to. The values are
// made by Prepare while the Tester's view is made, as the host's view does;
// the test then drives the motion by advancing the Tester's clock.
func newClock(t *testing.T) (*Clock, *ui.Tester) {
	t.Helper()
	k := &Clock{}
	tt := ui.NewTester(func() { k.Prepare() }, 400, 400)
	tt.Frame()
	return k, tt
}

func TestFirstAppearSeededBelowAndFadingIn(t *testing.T) {
	k, tt := newClock(t)
	rect, veil, moving := k.Phase("9:7", target, true, false)
	if rect.Y != target.Y+Rise {
		t.Fatalf("first frame at y=%v, want it seeded Rise below the place", rect.Y)
	}
	if veil != 0 || !moving {
		t.Fatalf("seed frame veil=%v moving=%v, want the fade begun from nothing", veil, moving)
	}

	// The fade is on its way within the open span, and the bar rises into a
	// fully veiled, still rest.
	tt.Advance(70 * time.Millisecond)
	_, veil, moving = k.Phase("9:7", target, true, false)
	if veil <= 0 || veil >= 1 {
		t.Fatalf("opening veil = %v, want it between nothing and full", veil)
	}
	if !moving {
		t.Fatalf("bar on its way reports no motion")
	}
	tt.Advance(230 * time.Millisecond)
	_, veil, moving = k.Phase("9:7", target, true, false)
	if veil != 1 {
		t.Fatalf("settled veil = %v, want 1", veil)
	}
	if moving {
		t.Fatalf("settled bar still asks for frames")
	}
	if rect, _, _ := k.Phase("9:7", target, true, false); rect != target {
		t.Fatalf("settled bar at %+v, want its place", rect)
	}
}

func TestAnOpenBarSpringsToItsNewPlace(t *testing.T) {
	k, tt := newClock(t)
	k.Phase("9:7", target, true, false)
	tt.Advance(300 * time.Millisecond)
	k.Phase("9:7", target, true, false) // settle

	// The selection moves: the bar travels, it does not replay its opening.
	rect, veil, moving := k.Phase("9:7", lowerRect, true, false)
	if veil != 1 {
		t.Fatalf("travelling veil = %v, want the open bar's 1", veil)
	}
	if !moving || rect == lowerRect {
		t.Fatalf("retargeted bar reports %+v moving=%v, want mid-travel", rect, moving)
	}
	tt.Advance(400 * time.Millisecond)
	rect, _, moving = k.Phase("9:7", lowerRect, true, false)
	if rect != lowerRect || moving {
		t.Fatalf("travelled bar at %+v moving=%v, want it landed", rect, moving)
	}
}

func TestDismissedBarFadesOutAsWhatItWas(t *testing.T) {
	k, tt := newClock(t)
	k.Phase("9:7", target, true, false)
	tt.Advance(300 * time.Millisecond)
	k.Phase("9:7", target, true, false) // settle

	// Dismissed: the ink leaves on its own curve over the box's own place,
	// and the clock stops drawing once both have settled.
	_, _, moving := k.Phase("9:7", target, false, false)
	if !moving {
		t.Fatalf("dismissed bar reports no motion, want the fade under way")
	}
	tt.Advance(400 * time.Millisecond)
	rect, veil, moving := k.Phase("9:7", target, false, false)
	if veil != 0 || moving || rect != (ui.Rect{}) {
		t.Fatalf("gone bar = %+v veil=%v moving=%v, want nothing", rect, veil, moving)
	}
}

func TestSelectionMovingTablesStartsTheBarOver(t *testing.T) {
	k, tt := newClock(t)
	k.Phase("9:7", target, true, false)
	tt.Advance(300 * time.Millisecond)
	k.Phase("9:7", target, true, false) // settle

	// Another table's selection: a new key is a new bar, seeded again, not a
	// long trip across the page.
	rect, veil, moving := k.Phase(lowerKey, lowerRect, true, false)
	if rect.Y != lowerRect.Y+Rise {
		t.Fatalf("re-keyed bar at y=%v, want it seeded at its own place", rect.Y)
	}
	if veil >= 1 || !moving {
		t.Fatalf("re-keyed veil=%v moving=%v, want the fade begun again", veil, moving)
	}
}

func TestReducedMotionLandsAtOnce(t *testing.T) {
	k, _ := newClock(t)
	rect, veil, moving := k.Phase("9:7", target, true, true)
	if rect != target || veil != 1 || moving {
		t.Fatalf("still bar = %+v veil=%v moving=%v, want it landed at once", rect, veil, moving)
	}
	rect, veil, moving = k.Phase("9:7", target, false, true)
	if rect != (ui.Rect{}) || veil != 0 || moving {
		t.Fatalf("still dismissal = %+v veil=%v moving=%v, want nothing", rect, veil, moving)
	}
}
