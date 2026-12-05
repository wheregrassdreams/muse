package editor

import (
	"testing"

	"muse/nativeui/workbench/features/editor/navigationrail"
)

// scrollTo sets the document's scroll position and lets the editor settle on
// it without moving the caret. Heading positions are document coordinates, so
// a test can name the section a viewport is looking at.
func (h *harness) scrollTo(y float32) {
	h.e.scroll.Y = y
	h.e.wantReveal = false
	h.frame()
	h.frame()
	if h.e.scroll.Y != y {
		h.t.Fatalf("scroll settled at %v, want %v", h.e.scroll.Y, y)
	}
}

// caretWithoutReveal places the caret without scrolling it into view, which
// is what a click inside the viewport does.
func (h *harness) caretWithoutReveal(off int) {
	h.e.dropPhantom()
	h.e.setSessionSelection(off, off)
	h.e.wantReveal = false
	h.frame()
}

func railActive(h *harness) int {
	return h.e.HeadingRailSnapshot(navigationrail.ViewportSize{Width: 400, Height: 400}).Active
}

// centreHeading is the independent expectation for the scroll fallback: the
// last heading whose top is at or above the viewport's centre.
func centreHeading(h *harness) int {
	centre := h.e.scroll.Y + h.e.viewH/2
	active := 0
	for i, leaf := range h.e.railLeaves {
		if leaf.y <= centre {
			active = i
		}
	}
	return active
}

// TestRailActiveFollowsTheVisibleCaret pins the reported case: the caret sits
// inside the H2's section while the H1 above it is still in the same view. The
// viewport's centre says H1; the caret says H2, and the caret wins.
func TestRailActiveFollowsTheVisibleCaret(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	first, second := h.e.railLeaves[0], h.e.railLeaves[1]
	h.scrollTo(first.y + 100)
	if second.y >= h.e.scroll.Y+h.e.viewH {
		t.Fatalf("the test needs both headings in view: h2.y=%v viewport=%v..%v", second.y, h.e.scroll.Y, h.e.scroll.Y+h.e.viewH)
	}
	centre := h.e.scroll.Y + h.e.viewH/2
	if centre >= second.y {
		t.Fatalf("the viewport centre %v must still be inside the H1's section (before %v)", centre, second.y)
	}
	h.caretWithoutReveal(second.start + 1)
	if got := railActive(h); got != 1 {
		t.Fatalf("caret inside the H2's section: active = %d, want the H2 (1)", got)
	}
}

// TestRailActiveFallsBackWhenTheCaretLeavesTheViewport: scrolling without
// touching the caret must walk the rail by section, and must not snap back to
// the section the (now offscreen) caret still sits in.
func TestRailActiveFallsBackWhenTheCaretLeavesTheViewport(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	h.caretWithoutReveal(h.e.railLeaves[1].start + 1)
	h.scrollTo(2000)
	if caret := h.e.Caret(); caret < 0 || h.e.railLeaves[1].y >= h.e.scroll.Y {
		t.Fatalf("the caret must be above the viewport for this case: caret=%d leafY=%v scroll=%v", caret, h.e.railLeaves[1].y, h.e.scroll.Y)
	}
	// The viewport centre is inside heading 3's section (y 1872..2484).
	if got := railActive(h); got != 3 {
		t.Fatalf("caret offscreen: active = %d, want the viewport-centre heading (3)", got)
	}
	h.scrollTo(2200)
	if want, got := centreHeading(h), railActive(h); got != want {
		t.Fatalf("scrolling alone jumped the rail to %d, want the centre heading (%d)", got, want)
	}
}

// TestRailActiveReturnsToTheCaretWhenItComesBack: scrolling back until the
// caret is on screen hands the rail back to the caret's section.
func TestRailActiveReturnsToTheCaretWhenItComesBack(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	h.caretWithoutReveal(h.e.railLeaves[1].start + 1)
	h.scrollTo(2000)
	if got := railActive(h); got != 3 {
		t.Fatalf("caret offscreen: active = %d, want 3", got)
	}
	// 600..1300 holds the caret's line (~640) and its section's start.
	h.scrollTo(600)
	if y := h.e.railLeaves[1].y; y < h.e.scroll.Y || y >= h.e.scroll.Y+h.e.viewH {
		t.Fatalf("the caret's line %v must be back in view %v..%v", y, h.e.scroll.Y, h.e.scroll.Y+h.e.viewH)
	}
	if got := railActive(h); got != 1 {
		t.Fatalf("caret back on screen: active = %d, want the caret's heading (1)", got)
	}
}

// TestRailActiveUsesTheViewportWithoutACaret: no keyboard focus means no
// caret to trust, even though the session still holds a selection; the
// viewport's centre decides.
func TestRailActiveUsesTheViewportWithoutACaret(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	h.caretWithoutReveal(h.e.railLeaves[1].start + 1)
	h.scrollTo(2000)
	h.e.focused = false
	if got := railActive(h); got != 3 {
		t.Fatalf("unfocused editor: active = %d, want the viewport-centre heading (3)", got)
	}
}

// TestRailActiveKeepsTheDocumentEdges: the two edge cases stay ahead of the
// caret rule — the very top is the first heading, the very bottom the last.
func TestRailActiveKeepsTheDocumentEdges(t *testing.T) {
	h := newHarness(t, railDoc(6))
	h.frame()
	h.caretWithoutReveal(h.e.railLeaves[3].start + 1)
	h.scrollTo(0)
	if got := railActive(h); got != 0 {
		t.Fatalf("document top: active = %d, want the first heading (0)", got)
	}
	h.caretWithoutReveal(h.e.railLeaves[0].start + 1)
	h.scrollTo(h.e.docH - h.e.viewH)
	if got := railActive(h); got != len(h.e.railLeaves)-1 {
		t.Fatalf("document bottom: active = %d, want the last heading (%d)", got, len(h.e.railLeaves)-1)
	}
}
