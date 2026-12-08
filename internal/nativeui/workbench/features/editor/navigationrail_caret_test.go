package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/features/editor/navigationrail"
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

// TestRailActiveFollowsTheCaretAtTheTopOfTheDocument is the case the top-edge
// shortcut used to swallow: the page is read from its first line, the caret is
// a heading or two down, and the rail answered "first heading" for the whole of
// that region because the scroll position was near zero.
func TestRailActiveFollowsTheCaretAtTheTopOfTheDocument(t *testing.T) {
	h := newHarness(t, compactRailDoc(24))
	h.frame()
	h.scrollTo(0)
	if len(h.e.railLeaves) < 2 {
		t.Fatalf("the document has %d headings, want at least 2", len(h.e.railLeaves))
	}
	second := h.e.railLeaves[1]
	if second.y >= h.e.scroll.Y+h.e.viewH {
		t.Fatalf("the second heading is already off screen: %v..%v", h.e.scroll.Y, h.e.scroll.Y+h.e.viewH)
	}
	h.caretWithoutReveal(second.start + 1)
	if got := railActive(h); got != 1 {
		t.Fatalf("caret in the second heading at the top of the document: active = %d, want 1", got)
	}
	// Scrolling the caret away leaves the scroll position in charge again.
	h.scrollTo(h.e.docH - h.e.viewH)
	if got := railActive(h); got != len(h.e.railLeaves)-1 {
		t.Fatalf("after scrolling away from the caret: active = %d, want the last heading", got)
	}
}

// TestRailActiveHoldsTheJumpDestination pins the reported bounce: clicking a
// row far down the list used to make the wash travel back to the heading at the
// top (the scroll position still belonged to it) before coming down again.
func TestRailActiveHoldsTheJumpDestination(t *testing.T) {
	h := newHarness(t, compactRailDoc(24))
	h.frame()
	target := 18
	if target >= len(h.e.railLeaves) {
		t.Fatalf("the document has %d headings, want at least %d", len(h.e.railLeaves), target+1)
	}
	h.e.railJump(target)
	// The first frame after the request: the page has not moved yet, and the
	// caret is not where it was asked to be.
	if got := railActive(h); got != target {
		t.Fatalf("the frame after the jump reports %d, want the destination %d", got, target)
	}
	h.frame()
	if got := railActive(h); got != target {
		t.Fatalf("a frame later the rail reports %d, want %d", got, target)
	}
	// Once the page has landed, the pin gives way to the normal rule.
	for i := 0; i < 40 && (h.e.pageJump || h.e.scroll.Scrolling()); i++ {
		h.tt.Advance(16 * time.Millisecond)
		h.frame()
	}
	if h.e.railPinned {
		t.Fatal("the pin outlived the jump")
	}
	if got := railActive(h); got != target {
		t.Fatalf("after landing the rail reports %d, want %d", got, target)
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

// compactRailDoc is a document whose sections are a few lines each, so several
// headings share one viewport — the case the rail used to get wrong.
func compactRailDoc(sections int) string {
	var b strings.Builder
	for i := 0; i < sections; i++ {
		fmt.Fprintf(&b, "## Heading %d\n\nFirst line of section %d.\n\nSecond line of section %d.\n\n", i, i, i)
	}
	return b.String()
}

// TestRailActiveFollowsTheCaretAcrossThreeVisibleHeadings: with a heading
// above the viewport's centre, one on it, and one below, the caret decides in
// all three cases — including when its heading is the last of the visible ones
// and the centre still names another.
func TestRailActiveFollowsTheCaretAcrossThreeVisibleHeadings(t *testing.T) {
	h := newHarness(t, compactRailDoc(10))
	h.frame()
	leaves := h.e.railLeaves
	maxOff := h.e.docH - h.e.viewH
	centre := -1
	for i := 2; i < len(leaves)-2; i++ {
		scroll := leaves[i].y - h.e.viewH/2
		if scroll <= railEdge+80 || scroll >= maxOff-railEdge-80 {
			continue
		}
		if leaves[i-1].y < scroll || leaves[i+1].y >= scroll+h.e.viewH {
			continue
		}
		centre = i
		break
	}
	if centre < 0 {
		t.Fatal("no viewport holds three headings away from the document's edges")
	}
	h.scrollTo(leaves[centre].y - h.e.viewH/2)
	t.Logf("viewport %.1f..%.1f: headings %d at %.1f, %d at %.1f, %d at %.1f",
		h.e.scroll.Y, h.e.scroll.Y+h.e.viewH,
		centre-1, leaves[centre-1].y, centre, leaves[centre].y, centre+1, leaves[centre+1].y)
	// Without a caret the centre names the middle heading: that is the
	// fallback the three caret cases must beat.
	h.e.focused = false
	if got := railActive(h); got != centre {
		t.Fatalf("the viewport-centre heading is %d, want %d", got, centre)
	}
	h.e.focused = true
	for _, i := range []int{centre - 1, centre, centre + 1} {
		y := leaves[i].y
		if y < h.e.scroll.Y || y >= h.e.scroll.Y+h.e.viewH {
			t.Fatalf("heading %d at %.1f is not inside the viewport %.1f..%.1f",
				i, y, h.e.scroll.Y, h.e.scroll.Y+h.e.viewH)
		}
		h.caretWithoutReveal(leaves[i].start + 1)
		if got := railActive(h); got != i {
			t.Fatalf("caret in heading %d (viewport %.1f..%.1f, centre heading %d): active = %d, want %d",
				i, h.e.scroll.Y, h.e.scroll.Y+h.e.viewH, centre, got, i)
		}
	}
}
