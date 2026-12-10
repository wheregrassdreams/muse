package outline

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestTickRectKeepsDepthAnOffsetNotASize pins the two promises indentation
// makes: a deeper heading moves its tick right by a fixed, small step, and
// the mark's length and height are the state's, not the depth's.
func TestTickRectKeepsDepthAnOffsetNotASize(t *testing.T) {
	row := ui.Rect{X: 8, Y: 8, W: 296, H: RowHeight}
	var previous ui.Rect
	for level := 1; level <= 5; level++ {
		got := tickRect(row, level, TickLength, TickHeight)
		wantX := row.X + TickInset + float32(level-1)*TickDepthStep
		if got.X != wantX {
			t.Fatalf("level %d starts at %.2f DIP, want %.2f", level, got.X, wantX)
		}
		if got.W != TickLength || got.H != TickHeight {
			t.Fatalf("level %d mark is %.2f × %.2f, want the state's %.2f × %.2f",
				level, got.W, got.H, TickLength, TickHeight)
		}
		if got.Y+got.H/2 != row.Y+row.H/2 {
			t.Fatalf("level %d is not centred in its row: %.2f vs %.2f", level, got.Y+got.H/2, row.Y+row.H/2)
		}
		if level > 1 && got.X-previous.X != TickDepthStep {
			t.Fatalf("depth %d moved %.2f DIP, want %.2f", level, got.X-previous.X, TickDepthStep)
		}
		previous = got
	}
	// Even a nonsense level cannot push the mark past the column's edge.
	deep := tickRect(ui.Rect{X: 8, Y: 8, W: 60, H: RowHeight}, 40, TickLength, TickHeight)
	if deep.X+deep.W > 68 {
		t.Fatalf("deep tick ends at %.2f, past the column edge 68", deep.X+deep.W)
	}
	if deep.X < 8+TickInset {
		t.Fatalf("deep tick starts at %.2f, left of the inset %.2f", deep.X, 8+TickInset)
	}
}

// TestTickRectsForTheHoveredState shows the hover as a pair of small deltas:
// two DIP more length and half a DIP more height than rest, never a new mark.
func TestTickRectsForTheHoveredState(t *testing.T) {
	row := ui.Rect{X: 8, Y: 8, W: 296, H: RowHeight}
	rest := tickStyleFor(false, false)
	hover := tickStyleFor(false, true)
	active := tickStyleFor(true, false)
	activeHover := tickStyleFor(true, true)

	if hover.Length-rest.Length != TickHoverLength || hover.Height-rest.Height != TickHoverHeight {
		t.Fatalf("hover = %+v from rest %+v, want +%.2f length and +%.2f height",
			hover, rest, TickHoverLength, TickHoverHeight)
	}
	if got := active.Length - rest.Length; got != TickActiveLengthDelta {
		t.Fatalf("active length = %.2f from rest %.2f, want %+.2f (the one-token flip)", active.Length, rest.Length, TickActiveLengthDelta)
	}
	if TickActiveLengthDelta > 0 && active.Length <= rest.Length {
		t.Fatalf("active tick (%.2f) is not longer than the rest (%.2f) with delta %+.2f",
			active.Length, rest.Length, TickActiveLengthDelta)
	}
	if TickActiveLengthDelta < 0 && active.Length >= rest.Length {
		t.Fatalf("active tick (%.2f) is not shorter than the rest (%.2f) with delta %+.2f",
			active.Length, rest.Length, TickActiveLengthDelta)
	}
	if !(rest.Ink < hover.Ink && hover.Ink < active.Ink && active.Ink < activeHover.Ink) {
		t.Fatalf("ink ladder is not quiet→hover→active→active-hover: %+v %+v %+v %+v",
			rest, hover, active, activeHover)
	}
	for name, style := range map[string]tickStyle{"rest": rest, "hover": hover, "active": active, "active-hover": activeHover} {
		if style.Ink <= 0 || style.Ink > 1 {
			t.Fatalf("%s ink %.2f is not a non-zero fraction", name, style.Ink)
		}
		if got, want := tickRect(row, 2, style.Length, style.Height), (ui.Rect{
			X: row.X + TickInset + TickDepthStep + TickLength - style.Length,
			Y: row.Y + (row.H-style.Height)/2,
			W: style.Length, H: style.Height,
		}); got != want {
			t.Fatalf("%s rect = %+v, want %+v", name, got, want)
		}
	}
}

// TestTickInkNeverPassesThroughZero walks a tick through every state it can
// reach — hover on and off, the active section moving under it, and the active
// tick hovered — at 1 ms resolution. The ink starts and ends at non-zero
// opacities, so the mark is never absent, not even for one frame.
func TestTickInkNeverPassesThroughZero(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	motion := newTickMotion(tickStyleFor(false, false), now)
	first := motion.ink.Value
	if first <= 0 {
		t.Fatalf("a new tick's ink is %.4f; it must open as a visible whisper", first)
	}
	transitions := []tickStyle{
		tickStyleFor(false, true),  // pointer arrives
		tickStyleFor(true, false),  // the section becomes active under it
		tickStyleFor(true, true),   // the active tick is hovered
		tickStyleFor(false, false), // pointer leaves, another section is active
		tickStyleFor(false, true),  // pointer arrives again
		tickStyleFor(false, false), // and leaves
	}
	lowest := first
	for _, style := range transitions {
		for elapsed := time.Duration(0); elapsed < 400*time.Millisecond; elapsed += time.Millisecond {
			now = now.Add(time.Millisecond)
			motion.advance(style, now, false)
			if motion.ink.Value <= 0 {
				t.Fatalf("ink passed through zero (%v) heading to %+v", motion.ink.Value, style)
			}
			lowest = min(lowest, motion.ink.Value)
		}
		// It is allowed to overshoot the target by the spring's tiny amount,
		// but the field's whisper is the floor it comes back to.
		if motion.ink.Value < InactiveInk*0.9 {
			t.Fatalf("ink fell to %.4f, below the inactive token %.2f", motion.ink.Value, InactiveInk)
		}
	}
	if lowest <= 0 {
		t.Fatalf("lowest ink over the whole run was %.4f", lowest)
	}
	// The last transition left the pointer, so the tick must settle back to
	// the inactive mark and stay a visible whisper there.
	if motion.length.Value != TickLength || motion.height.Value != TickHeight || motion.ink.Value != InactiveInk {
		t.Fatalf("after the pointer left, the tick rests at %.2f × %.2f ink %.4f, want %.2f × %.2f ink %.2f",
			motion.length.Value, motion.height.Value, motion.ink.Value, TickLength, TickHeight, InactiveInk)
	}
}

// TestHoverSpringLandsOnTheHouseSpring records the settling time the hover
// actually takes: the token is the house spring, so the small trip lands
// sooner than the package comment's 200 DIP, 250 ms example.
func TestHoverSpringLandsOnTheHouseSpring(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	motion := newTickMotion(tickStyleFor(false, false), now)
	hover := tickStyleFor(false, true)
	var landedAt time.Duration
	for elapsed := time.Duration(0); elapsed < time.Second; elapsed += time.Millisecond {
		now = now.Add(time.Millisecond)
		moving := motion.advance(hover, now, false)
		if !moving {
			landedAt = elapsed + time.Millisecond
			break
		}
	}
	if landedAt == 0 || landedAt > 250*time.Millisecond {
		t.Fatalf("hover spring settled at %v, want on the house spring within 250 ms", landedAt)
	}
	t.Logf("hover spring settled at %v (length %.2f, height %.2f, ink %.2f)",
		landedAt, motion.length.Value, motion.height.Value, motion.ink.Value)
	if motion.ink.Value <= 0 {
		t.Fatalf("landed ink = %.4f, want a visible value", motion.ink.Value)
	}
}
