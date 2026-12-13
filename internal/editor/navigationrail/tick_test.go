package navigationrail

import (
	"image/color"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
)

// testFrame is the dark editor's real ink ladder: Markdown's marker, the
// heading ink now supplied as ActiveColor, and the editor's muted ink.
func testFrame() Frame {
	return Frame{
		MarkerColor: color.RGBA{R: 0x6f, G: 0x6f, B: 0x6c, A: 255},
		ActiveColor: color.RGBA{R: 0xf2, G: 0xf2, B: 0xf0, A: 255},
		HoverColor:  color.RGBA{R: 0x9c, G: 0x9c, B: 0x9c, A: 255},
	}
}

func testStrip() ui.Rect { return ui.Rect{X: 40, Y: 12, W: Width, H: 192} }

// TestTheQuietRhythmMatchesTheReference pins the three numbers the crop
// establishes: 10 DIP pitch, 2 DIP height, 8 DIP inactive length.
func TestTheQuietRhythmMatchesTheReference(t *testing.T) {
	if TickLength != 8 || TickHeight != 2 || Pitch != 10 {
		t.Fatalf("resting rhythm = %.1f × %.1f on %.1f pitch, want 8 × 2 on 10", TickLength, TickHeight, Pitch)
	}
	rest := tickStyleFor(false, false, testFrame())
	if rest.Length != 8 || rest.Height != 2 {
		t.Fatalf("rest tick = %.1f × %.1f, want 8 × 2", rest.Length, rest.Height)
	}
	if rest.Ink.A == 0 {
		t.Fatal("the resting tick has no ink")
	}
	active := tickStyleFor(true, false, testFrame())
	t.Logf("tokens: length=%.1f DIP height=%.1f DIP pitch=%.1f DIP active-length=%.1f DIP",
		TickLength, TickHeight, Pitch, active.Length)
	t.Logf("tokens: ink inactive=%.2f hover=%.2f active=%.2f active-hover=%.2f (fractions of host ink)",
		InactiveInk, HoverInk, ActiveInk, ActiveHoverInk)
	t.Logf("tokens: hover length=+%.1f DIP height=+%.1f DIP", TickHoverLength, TickHoverHeight)
	t.Logf("spring: duration=%v bounce=%.2f settle=%v",
		motion.HouseSpringOptions.Duration, motion.HouseSpringOptions.Bounce, motion.HouseSpringOptions.SettleTime())
}

// TestTheActiveToothStretchesAndHoverGrowsBack: the active tooth is two DIP
// longer than the field, and the hover adds two DIP of length and half a DIP of
// height to whichever tooth owns it, so the active-hover tooth is the longest.
func TestTheActiveToothStretchesAndHoverGrowsBack(t *testing.T) {
	frame := testFrame()
	rest := tickStyleFor(false, false, frame)
	hover := tickStyleFor(false, true, frame)
	active := tickStyleFor(true, false, frame)
	activeHover := tickStyleFor(true, true, frame)

	if active.Length <= rest.Length {
		t.Fatalf("active tooth is %.1f DIP, not longer than the resting %.1f", active.Length, rest.Length)
	}
	if active.Length != rest.Length+ActiveTickStretch {
		t.Fatalf("active tooth = %.1f, want rest %.1f + %.1f", active.Length, rest.Length, ActiveTickStretch)
	}
	if hover.Length-rest.Length != TickHoverLength || hover.Height-rest.Height != TickHoverHeight {
		t.Fatalf("hover = %+v from rest %+v, want +%.1f length and +%.1f height",
			hover, rest, TickHoverLength, TickHoverHeight)
	}
	if activeHover.Length-active.Length != TickHoverLength || activeHover.Height-active.Height != TickHoverHeight {
		t.Fatalf("active hover = %+v from active %+v, want +%.1f length and +%.1f height",
			activeHover, active, TickHoverLength, TickHoverHeight)
	}
	if activeHover.Length <= hover.Length {
		t.Fatalf("the active-hover tooth (%.1f) is no longer than the hover (%.1f)", activeHover.Length, hover.Length)
	}
}

// TestTickRectsAreRightAlignedAndCentred: every state keeps the same right
// edge, so length is a growth toward the page, and every state is centred on
// the row's pitch line.
func TestTickRectsAreRightAlignedAndCentred(t *testing.T) {
	frame, strip := testFrame(), testStrip()
	var pitch float32
	ys := Positions(nil, 3, strip.H, &pitch)
	if pitch != Pitch {
		t.Fatalf("three headings on %.1f DIP of rail gave pitch %.1f, want %.1f", strip.H, pitch, Pitch)
	}
	for i := 0; i < 3; i++ {
		for name, style := range map[string]tickStyle{
			"rest":         tickStyleFor(false, false, frame),
			"hover":        tickStyleFor(false, true, frame),
			"active":       tickStyleFor(true, false, frame),
			"active-hover": tickStyleFor(true, true, frame),
		} {
			got := tickRect(strip, pitch, strip.Y+ys[i], style.Length, style.Height)
			if got.X+got.W != strip.X+strip.W {
				t.Fatalf("%s tooth %d right edge %.2f, want %.2f", name, i, got.X+got.W, strip.X+strip.W)
			}
			if got.Y+got.H/2 != strip.Y+ys[i] {
				t.Fatalf("%s tooth %d centre %.2f, want %.2f", name, i, got.Y+got.H/2, strip.Y+ys[i])
			}
			if got.X < strip.X || got.Y < strip.Y || got.Y+got.H > strip.Y+strip.H {
				t.Fatalf("%s tooth %d escapes its column: %+v in %+v", name, i, got, strip)
			}
		}
	}
}

// TestHoveringOneToothMovesNoNeighbour: the hover is local geometry. Every
// other tooth's rect is byte-identical to its resting rect, so the comb does
// not shuffle while the hand travels.
func TestHoveringOneToothMovesNoNeighbour(t *testing.T) {
	frame, strip := testFrame(), testStrip()
	var pitch float32
	ys := Positions(nil, 5, strip.H, &pitch)
	rest := tickStyleFor(false, false, frame)
	hover := tickStyleFor(false, true, frame)

	rects := func(styles []tickStyle) []ui.Rect {
		out := make([]ui.Rect, len(styles))
		for i, style := range styles {
			out[i] = tickRect(strip, pitch, strip.Y+ys[i], style.Length, style.Height)
		}
		return out
	}
	before := rects([]tickStyle{rest, rest, rest, rest, rest})
	after := rects([]tickStyle{rest, rest, hover, rest, rest})
	for i := range before {
		if i == 2 {
			if after[i].W != before[i].W+TickHoverLength {
				t.Fatalf("hovered tooth width %.1f, want %.1f", after[i].W, before[i].W+TickHoverLength)
			}
			if after[i].X != before[i].X-TickHoverLength {
				t.Fatalf("hovered tooth starts at %.1f, want %.1f (growth goes left)",
					after[i].X, before[i].X-TickHoverLength)
			}
			continue
		}
		if after[i] != before[i] {
			t.Fatalf("tooth %d moved from %+v to %+v while its neighbour was hovered", i, before[i], after[i])
		}
	}
}

// TestManyHeadingsTightenInsteadOfOverflowing: a long outline has less than
// 10 DIP per row, so the pitch shrinks and the height is capped by the pitch.
// Every tooth stays inside the column and the rows never overlap.
func TestManyHeadingsTightenInsteadOfOverflowing(t *testing.T) {
	frame, strip := testFrame(), testStrip()
	var pitch float32
	ys := Positions(nil, 500, strip.H, &pitch)
	if pitch >= Pitch {
		t.Fatalf("500 headings on %.1f DIP kept pitch %.2f, want tighter than %.1f", strip.H, pitch, Pitch)
	}
	style := tickStyleFor(false, false, frame)
	previousBottom := float32(-1)
	for i := range ys {
		got := tickRect(strip, pitch, strip.Y+ys[i], style.Length, style.Height)
		if got.W <= 0 || got.H <= 0 {
			t.Fatalf("tooth %d collapsed to %+v", i, got)
		}
		if got.X < strip.X-0.01 || got.X+got.W > strip.X+strip.W+0.01 ||
			got.Y < strip.Y-0.01 || got.Y+got.H > strip.Y+strip.H+0.01 {
			t.Fatalf("tooth %d escapes its column: %+v in %+v", i, got, strip)
		}
		if got.Y < previousBottom-0.001 {
			t.Fatalf("tooth %d overlaps the one above: %.3f < %.3f", i, got.Y, previousBottom)
		}
		previousBottom = got.Y + got.H
	}
}

// TestTheClickRowIsTallerThanTheMark: a two-DIP tooth still owns a full pitch
// row, so the pointer can arrive a few DIP above or below the ink. This is
// what keeps the small mark hittable.
func TestTheClickRowIsTallerThanTheMark(t *testing.T) {
	frame, strip := testFrame(), testStrip()
	var pitch float32
	ys := Positions(nil, 3, strip.H, &pitch)
	style := tickStyleFor(false, false, frame)
	mark := tickRect(strip, pitch, strip.Y+ys[0], style.Length, style.Height)
	if pitch != Pitch || pitch <= mark.H {
		t.Fatalf("click row %.1f DIP is not a full %.1f DIP row over a %.1f DIP mark", pitch, Pitch, mark.H)
	}
	for i := range ys {
		top := ys[i] - pitch/2
		for _, y := range []float32{top + 0.25, ys[i], top + pitch - 0.25} {
			if got := IndexAt(ys, pitch, y); got != i {
				t.Fatalf("y=%.2f in row %d resolved to %d", y, i, got)
			}
		}
	}
	if got := IndexAt(ys, pitch, ys[0]-pitch); got != -1 {
		t.Fatalf("a point %.1f DIP above the first row resolved to %d, want outside", pitch, got)
	}
}

// TestInkLadderIsNonZeroAndQuiet: four token fractions, each applied to the
// host colour for that state. Nothing is raw, nothing is transparent.
func TestInkLadderIsNonZeroAndQuiet(t *testing.T) {
	frame := testFrame()
	rest := tickStyleFor(false, false, frame).Ink
	hover := tickStyleFor(false, true, frame).Ink
	active := tickStyleFor(true, false, frame).Ink
	activeHover := tickStyleFor(true, true, frame).Ink

	if !(rest.A > 0 && rest.A < hover.A && hover.A < active.A && active.A < activeHover.A) {
		t.Fatalf("ink ladder is not rest<hover<active<active-hover: %d %d %d %d", rest.A, hover.A, active.A, activeHover.A)
	}
	for name, ink := range map[string]s.Color{"rest": rest, "hover": hover, "active": active, "active-hover": activeHover} {
		t.Logf("ink %-12s rgba=(%d,%d,%d,%d) alpha=%.3f", name, ink.R, ink.G, ink.B, ink.A, float32(ink.A)/255)
	}
}

// TestInkNeverPassesThroughZero walks a tooth through every state it can
// reach at the tester's frame pace. Both endpoint opacities are non-zero and
// the spring never crosses the floor, even when the host colour changes with
// the state.
func TestInkNeverPassesThroughZero(t *testing.T) {
	h := newPanelHarness(t, 6, 0, panelWindowW, panelWindowH)
	tooth := func(i int) { h.tt.MoveTo(ui.Point{X: h.toothX(), Y: h.toothY(i)}) }
	active := func(i int) {
		h.frame.Active = i
		h.refreshNow()
	}
	first := h.handle.state.Ticks[0].ink.color()
	if first.A == 0 {
		t.Fatal("a new tooth opens with no ink")
	}
	lowest := h.handle.state.Ticks[0].ink.a.Peek()
	sample := func() {
		for i := range h.handle.state.Ticks {
			ink := h.handle.state.Ticks[i].ink
			if ink.a.Peek() <= 0 || ink.color().A == 0 {
				t.Fatalf("tick %d's ink passed through zero (%.4f)", i, ink.a.Peek())
			}
			lowest = min(lowest, ink.a.Peek())
		}
	}
	steps := []struct {
		name          string
		hover, active int
	}{
		{"pointer arrives", 1, 0},        // a non-active tooth
		{"section becomes active", 1, 1}, // active under the pointer
		{"pointer leaves", -1, 1},        // the active tooth alone
		{"pointer arrives again", 2, 1},  // another non-active tooth
		{"pointer leaves again", -1, 1},  // back to rest
	}
	for _, step := range steps {
		if step.hover >= 0 {
			tooth(step.hover)
		} else {
			h.tt.MoveTo(ui.Point{X: 4, Y: 4})
		}
		active(step.active)
		for elapsed := 0; elapsed < 400; elapsed += 16 {
			h.tt.Frame()
			sample()
		}
	}
	if lowest <= 0 {
		t.Fatalf("lowest ink alpha over the whole run was %.4f", lowest)
	}
	rest := tickStyleFor(false, false, h.frame)
	if got := h.handle.state.Ticks[0].ink.color(); got != rest.Ink {
		t.Fatalf("after the pointer left, the walked tooth rests at %+v, want %+v", got, rest.Ink)
	}
}

// TestHoverSpringSettlesOnTheHouseSpring records the small trip's settle time.
// The house spring (180 ms period, bounce 0.10) is short enough that a two-DIP
// growth lands inside the token's own settle time, sampled on a 16 ms clock.
func TestHoverSpringSettlesOnTheHouseSpring(t *testing.T) {
	h := newPanelHarness(t, 6, 0, panelWindowW, panelWindowH)
	h.tt.MoveTo(ui.Point{X: h.toothX(), Y: h.toothY(1)}) // a non-active tooth
	h.tt.Frame()
	hover := tickStyleFor(false, true, h.frame)
	tick := &h.handle.state.Ticks[1]
	// The tooth is visually home when its geometry is inside a twentieth of a
	// DIP of the target and the painted ink is the target's colour: the
	// spring's own rest is finer than the eye or the printer can tell.
	arrived := func() bool {
		return abs32(tick.length.Peek()-hover.Length) < 0.05 &&
			abs32(tick.height.Peek()-hover.Height) < 0.05 &&
			tick.ink.color() == hover.Ink
	}
	var landedAt time.Duration
	for frame := 1; frame <= 40; frame++ {
		h.tt.Frame()
		if arrived() {
			landedAt = time.Duration(frame) * 16 * time.Millisecond
			break
		}
	}
	if landedAt == 0 || landedAt > 250*time.Millisecond {
		t.Fatalf("hover spring settled at %v, want on the house spring within 250 ms", landedAt)
	}
	t.Logf("hover settled at %v (length %.2f, height %.2f, ink a %.2f)",
		landedAt, tick.length.Peek(), tick.height.Peek(), tick.ink.a.Peek())
}

// TestReduceMotionSnapsOntoNonZeroInk: when the desktop asks for less motion
// the tooth lands on its new style at once, and it is still a visible mark,
// never an entrance from transparent.
func TestReduceMotionSnapsOntoNonZeroInk(t *testing.T) {
	h := newPanelHarness(t, 6, 0, panelWindowW, panelWindowH)
	h.tt.SetReduceMotion(true)
	h.tt.MoveTo(ui.Point{X: h.toothX(), Y: h.toothY(1)})
	h.tt.Frame()
	hover := tickStyleFor(false, true, h.frame)
	tick := &h.handle.state.Ticks[1]
	if tick.length.Peek() != hover.Length || tick.height.Peek() != hover.Height || tick.ink.color() != hover.Ink {
		t.Fatalf("reduced motion landed at %.2f × %.2f ink %+v, want %+v",
			tick.length.Peek(), tick.height.Peek(), tick.ink.color(), hover)
	}
	if tick.ink.color().A == 0 {
		t.Fatal("reduced motion landed on transparent ink")
	}
}
