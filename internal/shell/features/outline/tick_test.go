package outline

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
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

// tickHarness renders count headings with active as the caret's section and
// returns the handle and a tester whose window shows the rows. The animated
// values live in the handle's state, as they do in the sidebar, so the test
// reads what the window is moving.
func tickHarness(t *testing.T, count, active int) (*Handle, *ui.Tester, []Heading) {
	t.Helper()
	headings := make([]Heading, count)
	for i := range headings {
		headings[i] = Heading{Level: i%3 + 1, Text: fmt.Sprintf("Heading %d", i), Offset: i * 10}
	}
	handle := NewHandle()
	handle.SyncActiveHeading(headings, active*10)
	tester := ui.NewTester(func() { handle.Render(ViewModel{Headings: headings}, nil) }, 360, 240)
	tester.Frame()
	return handle, tester, headings
}

// tickRowY is the pointer's row centre: the list's 8 DIP top padding plus one
// 26 DIP row per heading.
func tickRowY(i int) float32 { return 8 + float32(i)*RowHeight + RowHeight/2 }

// outlineOutside is a point inside the window but below every row.
const outlineOutside = float32(232)

// TestTickInkNeverPassesThroughZero walks a tick through every state it can
// reach — hover on and off, the active section moving under it, and the active
// tick hovered — and checks the ink on every frame. Every target is a non-zero
// opacity, so the mark is never absent, not even for one frame, and the house
// spring's small overshoot never takes it through zero.
func TestTickInkNeverPassesThroughZero(t *testing.T) {
	handle, tester, headings := tickHarness(t, 5, 0)
	first := handle.state.ticks[0].ink.Peek()
	if first <= 0 {
		t.Fatalf("a new tick's ink is %.4f; it must open as a visible whisper", first)
	}
	lowest := first
	sample := func() {
		for i := 0; i < len(headings); i++ {
			ink := handle.state.ticks[i].ink.Peek()
			if ink <= 0 {
				t.Fatalf("tick %d's ink passed through zero (%.4f)", i, ink)
			}
			lowest = min(lowest, ink)
		}
	}
	steps := []struct {
		name    string
		hover   int
		caret   int
		comment string
	}{
		{"pointer arrives", 0, 0, "the pointer's tick"},
		{"section becomes active", 0, 0, "active under the pointer"},
		{"pointer leaves", -1, 0, "the active tick"},
		{"pointer arrives again", 1, 1, "another tick"},
		{"pointer leaves again", -1, 1, "the active tick"},
	}
	for _, step := range steps {
		if step.hover >= 0 {
			tester.MoveTo(ui.Point{X: 320, Y: tickRowY(step.hover)})
		} else {
			tester.MoveTo(ui.Point{X: 320, Y: outlineOutside})
		}
		handle.SyncActiveHeading(headings, step.caret*10)
		for elapsed := 0; elapsed < 400; elapsed += 16 {
			tester.Frame()
			sample()
		}
		if got := handle.state.ticks[0].ink.Peek(); got < InactiveInk*0.9 {
			t.Fatalf("%s: ink fell to %.4f, below the inactive token %.2f", step.name, got, InactiveInk)
		}
	}
	if lowest <= 0 {
		t.Fatalf("lowest ink over the whole run was %.4f", lowest)
	}
	// The last step left the pointer, so tick 0 must settle back to the
	// inactive mark and stay a visible whisper there.
	tester.Advance(500 * time.Millisecond)
	rest := tickStyleFor(false, false)
	got := handle.state.ticks[0].shown()
	if got.Length != rest.Length || got.Height != rest.Height || got.Ink != rest.Ink {
		t.Fatalf("after the pointer left, the tick rests at %.2f × %.2f ink %.4f, want %.2f × %.2f ink %.2f",
			got.Length, got.Height, got.Ink, rest.Length, rest.Height, rest.Ink)
	}
}

// TestHoverSpringLandsOnTheHouseSpring records the settling time the hover
// actually takes: the token is the house spring, so the small trip lands
// sooner than the package comment's 200 DIP, 250 ms example and on the token's
// own settle time.
func TestHoverSpringLandsOnTheHouseSpring(t *testing.T) {
	handle, tester, _ := tickHarness(t, 3, 0)
	// Hover a tick that is not the active one, so the trip is the plain hover:
	// rest to the hover's two DIP of length and half DIP of height.
	tester.MoveTo(ui.Point{X: 320, Y: tickRowY(1)})
	tester.Frame()
	hover := tickStyleFor(false, true)
	tick := &handle.state.ticks[1]
	var landedAt time.Duration
	for frame := 1; frame <= 40; frame++ {
		tester.Frame()
		if got := tick.shown(); got.Length == hover.Length && got.Height == hover.Height && got.Ink == hover.Ink {
			landedAt = time.Duration(frame) * 16 * time.Millisecond
			break
		}
	}
	// The token's physics settle a two-DIP trip in about a quarter second;
	// one frame past that is the sampling error of a 16 ms clock.
	budget := motion.HouseSpringOptions.SettleTime() + 16*time.Millisecond
	if landedAt == 0 || landedAt > budget {
		t.Fatalf("hover spring settled at %v, want on the house spring within %v", landedAt, budget)
	}
	t.Logf("hover spring settled at %v (length %.2f, height %.2f, ink %.2f)",
		landedAt, tick.length.Peek(), tick.height.Peek(), tick.ink.Peek())
}
