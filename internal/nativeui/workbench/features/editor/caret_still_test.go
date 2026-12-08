package editor

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/feedback"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/render"
)

// caretPaintAlphaAt paints a frame and returns the opacity the caret was
// drawn at, and whether it was drawn at all. It finds the caret's own fill by
// the accent it is painted in and the box the caret reports, so it reads the
// paint, not a second copy of the policy.
func (h *harness) caretPaintAlphaAt(off int) (float32, bool) {
	h.t.Helper()
	h.frame()
	r, ok := h.e.caretRect(off)
	if !ok {
		return 0, false
	}
	w, height := float32(1.75), r.H
	if h.e.blockCaret() {
		block := h.e.blockCaretRect(r)
		w, height = block.W, block.H
	}
	for i := len(h.e.renderScratch.inFront) - 1; i >= 0; i-- {
		ov := h.e.renderScratch.inFront[i]
		if ov.Kind != render.FillOverlay {
			continue
		}
		if ov.Color.R != h.e.lk.caret.R || ov.Color.G != h.e.lk.caret.G || ov.Color.B != h.e.lk.caret.B {
			continue
		}
		if math.Abs(float64(ov.Bounds.H-height)) > .01 {
			continue
		}
		// A block caret's width is the glyph's, and a travelling one
		// interpolates it; the bar caret's width is always the same.
		if !h.e.blockCaret() && math.Abs(float64(ov.Bounds.W-w)) > .01 {
			continue
		}
		return float32(ov.Color.A) / 255, true
	}
	return 0, false
}

func TestCaretStaysSolidWhileTyping(t *testing.T) {
	h := newHarness(t, "")
	const step = 16 * time.Millisecond
	samples := int(3*feedback.CaretBlinkPeriod) / int(step)
	for i := 0; i < samples; i++ {
		h.tt.Type("a")
		h.tt.Advance(step)
		if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
			t.Fatalf("typing sample %d at %s: caret alpha=%v drawn=%v, want solid",
				i, time.Duration(i)*step, alpha, drawn)
		}
	}
}

func TestCaretIsSolidForAPeriodAfterAKeyThenBlinks(t *testing.T) {
	h := newHarness(t, "hello world")
	h.e.SetKeymap("default")
	opts := h.e.Options()
	opts.CursorFade = true
	h.e.SetOptions(opts)
	h.caretAt(0)
	h.key(0, ui.KeyRight)
	if h.e.Caret() == 0 {
		t.Fatal("the key did not move the caret")
	}
	// The whole period after the move is solid.
	for elapsed := time.Duration(0); elapsed+16*time.Millisecond < feedback.CaretBlinkPeriod; elapsed += 16 * time.Millisecond {
		h.tt.Advance(16 * time.Millisecond)
		if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
			t.Fatalf("at %s after the move: caret alpha=%v drawn=%v, want solid", elapsed+16*time.Millisecond, alpha, drawn)
		}
	}
	// The first blink edge then hides it.
	h.tt.Advance(140 * time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("past the first blink edge: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
	// The next cycle fades it back in: a partial opacity, not a jump.
	h.tt.Advance(450 * time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha <= 0 || alpha >= 1 {
		t.Fatalf("mid fade-in: caret alpha=%v drawn=%v, want a partial fade", alpha, drawn)
	}
	// Away from the edges it is fully visible again.
	h.tt.Advance(82 * time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
		t.Fatalf("next visible half: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
}

func TestAPressOnTheCaretsOwnSpotRestartsTheSolidPeriod(t *testing.T) {
	h := newHarness(t, "hello world")
	h.e.SetKeymap("default")
	off := 5
	h.caretAt(off)
	// Let the blink hide it first.
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(off); drawn || alpha != 0 {
		t.Fatalf("before the press: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
	before, ok := h.e.caretRect(off - 1)
	if !ok {
		t.Fatal("no glyph before the caret")
	}
	after, ok := h.e.caretRect(off)
	if !ok {
		t.Fatal("the caret has no geometry")
	}
	// The right half of the glyph before the caret is the boundary after it,
	// so the press lands on the offset the caret already has.
	x, y := (before.X+after.X)/2+.25, after.Y+after.H/2
	if got := h.e.hitTest(x, y); got != off {
		t.Fatalf("press point maps to offset %d, want %d", got, off)
	}
	h.e.input(ui.InputEvent{Kind: ui.InputPointerDown, Button: 0, Clicks: 1, X: x, Y: y})
	h.e.input(ui.InputEvent{Kind: ui.InputPointerUp, Button: 0, X: x, Y: y})
	h.frame()
	if got := h.e.Caret(); got != off {
		t.Fatalf("the press moved the caret to %d, want %d", got, off)
	}
	if alpha, drawn := h.caretPaintAlphaAt(off); !drawn || alpha != 1 {
		t.Fatalf("after a press on its own spot: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	// It is still solid a period later, and only then starts to blink.
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(off); drawn || alpha != 0 {
		t.Fatalf("a period after the press: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

func TestVimBlockSlideIsSolidDuringAndAfterThenBlinks(t *testing.T) {
	h, imageAt := pictureBlockHarness(t, 120, 1000, VimWalkOneStop)
	moveVimIntoPicture(t, h, imageAt, VimWalkOneStop)
	// Put the frame clock ahead of wall time, so the slide's timeline is the
	// tester's and every sample lands at a known progress.
	h.tt.Advance(time.Second)
	h.frame()
	sendVim(h, "j")
	destination := h.e.Caret()
	if destination == imageAt {
		t.Fatal("j did not leave the single stop")
	}
	if !h.e.vimSlideActive(h.tt.Now()) {
		t.Fatal("leaving the single stop did not start a slide")
	}
	for h.e.vimSlideActive(h.tt.Now()) {
		if alpha, drawn := h.caretPaintAlphaAt(destination); !drawn || alpha != 1 {
			t.Fatalf("mid-slide: caret alpha=%v drawn=%v, want solid", alpha, drawn)
		}
		h.tt.Advance(8 * time.Millisecond)
	}
	// The frame that lands it is still solid, as is the rest of the period.
	if alpha, drawn := h.caretPaintAlphaAt(destination); !drawn || alpha != 1 {
		t.Fatalf("just landed: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod / 2)
	if alpha, drawn := h.caretPaintAlphaAt(destination); !drawn || alpha != 1 {
		t.Fatalf("half a period after landing: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod/2 + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(destination); drawn || alpha != 0 {
		t.Fatalf("a period after landing: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

func TestUnfocusedCaretIsNotPaintedAndReturnsSolid(t *testing.T) {
	h := newHarness(t, "hello")
	h.caretAt(2)
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if _, drawn := h.caretPaintAlphaAt(2); drawn {
		t.Fatal("a focused, blinking caret should be hidden here")
	}
	h.tt.SetFocused(false)
	if h.e.focused {
		t.Fatal("the editor kept the keyboard focus")
	}
	if _, drawn := h.caretPaintAlphaAt(2); drawn {
		t.Fatal("an unfocused editor painted a caret")
	}
	h.tt.SetFocused(true)
	h.e.Focus()
	if alpha, drawn := h.caretPaintAlphaAt(2); !drawn || alpha != 1 {
		t.Fatalf("on regaining focus: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
}

func TestSmoothCursorTravelIsSolidThenBlinks(t *testing.T) {
	h := newHarness(t, "alpha\nbeta\ngamma")
	opts := h.e.Options()
	opts.SmoothCursor = true
	h.e.SetOptions(opts)
	h.e.SetKeymap("vim")
	h.caretAt(0)
	h.frame()
	from := h.e.Caret()
	sendVim(h, "j")
	if !h.e.feedbackState.CursorState().Active {
		t.Fatal("the motion did not start a smooth-cursor travel")
	}
	for i := 0; i < 30 && h.e.feedbackState.CursorState().Active; i++ {
		if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
			t.Fatalf("smooth-cursor travel sample %d: caret alpha=%v drawn=%v, want solid", i, alpha, drawn)
		}
		h.tt.Advance(8 * time.Millisecond)
	}
	if h.e.Caret() == from {
		t.Fatal("the travel did not land")
	}
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
		t.Fatalf("just landed: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("a period after the travel: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

func TestReduceMotionStillKeepsTheCaretSolidWhileTyping(t *testing.T) {
	h := newHarness(t, "")
	h.tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for i := 0; i < 20; i++ {
		h.tt.Type("a")
		h.tt.Advance(16 * time.Millisecond)
		if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
			t.Fatalf("typing sample %d with reduced motion: caret alpha=%v drawn=%v, want solid", i, alpha, drawn)
		}
	}
	// Blinking is the state of rest, and reduced motion does not remove it.
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("at rest with reduced motion: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}

func TestScrollKeepsTheCaretSolid(t *testing.T) {
	h := newHarness(t, strings.Repeat("line\n", 60))
	h.e.SetKeymap("default")
	h.caretAt(len("line\n") * 20)
	// Let the caret blink away first, so the scroll is the only thing that
	// can make it solid again.
	h.tt.Advance(feedback.CaretBlinkPeriod + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("before the scroll: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
	before := h.e.scroll.Y
	h.tt.Scroll(200, 200, 0, 100)
	h.frame()
	if h.e.scroll.Y == before {
		t.Fatal("the scroll did not move the page")
	}
	// The content box did not move; only the viewport did. The caret is still
	// moving across the screen, so it is solid.
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
		t.Fatalf("after the scroll: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod / 2)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); !drawn || alpha != 1 {
		t.Fatalf("half a period after the scroll: caret alpha=%v drawn=%v, want solid", alpha, drawn)
	}
	h.tt.Advance(feedback.CaretBlinkPeriod/2 + feedback.CaretFadeDuration + 32*time.Millisecond)
	if alpha, drawn := h.caretPaintAlphaAt(h.e.Caret()); drawn || alpha != 0 {
		t.Fatalf("a period after the scroll: caret alpha=%v drawn=%v, want hidden", alpha, drawn)
	}
}
