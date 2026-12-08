package editor

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// anchorProse is a document tall enough to scroll: a page of ordinary
// paragraphs, each long enough to wrap.
func anchorProse() string {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "Paragraph %d has enough words to wrap onto a second line in the editor's column and keep the page taller than the window that shows it.\n\n", i)
	}
	return b.String()
}

// TestScrollAnchorHoldsBlockThroughLayoutChange moves every block down by
// changing the page's top inset, a real layout change with no edit and no
// scroll. The settle must move the viewport with the document so the block
// the reader was looking at stays under the same pixel.
func TestScrollAnchorHoldsBlockThroughLayoutChange(t *testing.T) {
	h := newHarness(t, anchorProse())
	h.e.wantReveal = false
	h.e.scroll.Y = 400
	h.frame()
	if !h.e.anchor.valid {
		t.Fatalf("no anchor captured at scroll %v", h.e.scroll.Y)
	}
	a := h.e.anchor
	before := h.e.scroll.Y

	h.e.opts.TopInset += 48
	h.frame()

	if got, want := h.e.scroll.Y, before+48; math.Abs(float64(got-want)) > 1 {
		t.Fatalf("scroll = %v, want %v: the layout change dragged the page instead of being compensated", got, want)
	}
	r, place, ok := h.e.anchorRectAt(a.place)
	if !ok || place != a.place {
		t.Fatalf("anchored place %d resolved to %d (ok=%v) after a plain layout change", a.place, place, ok)
	}
	if screen := r.Y - h.e.scroll.Y; math.Abs(float64(screen-a.screen)) > 1 {
		t.Fatalf("block screen position = %v, was %v: the compensated page did not hold its place", screen, a.screen)
	}
}

// TestScrollAnchorStandsAsideWhenReaderScrolls makes both a layout change
// and a reader scroll between the capture and the settle. The reader's
// viewport is the authority: the settle must re-capture there, not drag the
// page back to the old anchor.
func TestScrollAnchorStandsAsideWhenReaderScrolls(t *testing.T) {
	h := newHarness(t, anchorProse())
	h.e.wantReveal = false
	h.e.scroll.Y = 300
	h.frame()
	if !h.e.anchor.valid {
		t.Fatalf("no anchor captured at scroll %v", h.e.scroll.Y)
	}

	h.e.scroll.Y = 700
	h.e.opts.TopInset += 48
	h.frame()

	if got := h.e.scroll.Y; math.Abs(float64(got-700)) > 1 {
		t.Fatalf("scroll = %v, want 700: the anchor compensated a scroll the reader made", got)
	}
}

// TestScrollAnchorStandsAsideAcrossEdit changes the document between the
// capture and the settle. The caret reveal and the insert glide answer for
// an edit, so the anchor must stand aside rather than keep a stale place.
func TestScrollAnchorStandsAsideAcrossEdit(t *testing.T) {
	h := newHarness(t, anchorProse())
	h.e.wantReveal = false
	h.e.scroll.Y = 400
	h.frame()
	if !h.e.anchor.valid {
		t.Fatalf("no anchor captured at scroll %v", h.e.scroll.Y)
	}
	scroll := h.e.scroll.Y

	h.e.Replace(0, 0, "x")
	h.e.settleScrollAnchor()

	if h.e.anchor.valid {
		t.Fatal("the anchor survived an edit; it must not cross a revision")
	}
	if h.e.scroll.Y != scroll {
		t.Fatalf("scroll = %v, was %v: the anchor moved the viewport across an edit", h.e.scroll.Y, scroll)
	}
}

// TestScrollAnchorFallsBackToBlockBeforePrunedLeaf folds away the section
// around the anchored block. The leaf is pruned from the visible layout, so
// the exact lookup misses; the engine must fall back to the nearest visible
// block at or before the place instead of dropping the anchor.
func TestScrollAnchorFallsBackToBlockBeforePrunedLeaf(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Alpha\n\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "Alpha body paragraph %d.\n\n", i)
	}
	b.WriteString("# Beta\n\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "Beta body paragraph %d.\n\n", i)
	}
	h := newHarness(t, b.String())
	h.e.wantReveal = false
	h.e.scroll.Y = 400
	h.frame()

	a := h.e.anchor
	if !a.valid {
		t.Fatalf("no anchor captured at scroll %v", h.e.scroll.Y)
	}
	heading := h.e.leafAtLineStart(0)
	if heading == nil || heading.kind != kHeading {
		t.Fatalf("fixture's first leaf is not the heading: %+v", heading)
	}
	if a.place == heading.lineStart {
		t.Fatalf("anchor landed on the heading, not inside its section: %d", a.place)
	}
	h.e.toggleFold(heading)
	if !h.e.foldHidden(h.e.leafAtLineStart(a.place)) {
		t.Fatalf("folding the section did not prune the anchored leaf at %d", a.place)
	}
	h.e.layoutIfNeeded()

	h.e.settleScrollAnchor()

	// The settle runs on the layout directly, before the frame's capture, so
	// the anchor it leaves is the one under test.
	if !h.e.anchor.valid {
		t.Fatal("the anchor was dropped when its leaf was pruned")
	}
	if h.e.anchor.place > a.place {
		t.Fatalf("resolution moved forward to %d, past the captured place %d", h.e.anchor.place, a.place)
	}
	r, place, ok := h.e.anchorRectAt(a.place)
	if !ok {
		t.Fatalf("the captured place %d no longer resolves at all", a.place)
	}
	if h.e.anchor.place != place {
		t.Fatalf("anchor settled at %d but the place resolves to %d", h.e.anchor.place, place)
	}
	// The surviving heading stood just above the viewport at the capture; the
	// fold takes away the section under it, so the page has to rise to keep
	// that block under the same pixel.
	if screen := r.Y - h.e.scroll.Y; math.Abs(float64(screen-a.screen)) > 1 {
		t.Fatalf("fallback block screen position = %v, was %v", screen, a.screen)
	}
	if h.e.scroll.Y >= a.scroll {
		t.Fatalf("scroll = %v, was %v: the folded content above the viewport did not move the page up", h.e.scroll.Y, a.scroll)
	}
}

// TestScrollAnchorCompensatesOnce settles twice in the same frame around a
// second layout change. The first settle compensates; the second must be a
// no-op even though the block moved again.
func TestScrollAnchorCompensatesOnce(t *testing.T) {
	h := newHarness(t, anchorProse())
	h.e.wantReveal = false
	h.e.scroll.Y = 400
	h.frame()
	h.e.captureScrollAnchor()
	base := h.e.scroll.Y

	// The frame's View normally derives padTop from the options; the settle
	// runs after it, so moving the page inset directly is the same layout
	// change without a second frame.
	h.e.padTop += 40
	h.e.leavesLaid = false
	h.e.layoutIfNeeded()
	h.e.settleScrollAnchor()
	once := h.e.scroll.Y
	if want := base + 40; math.Abs(float64(once-want)) > 1 {
		t.Fatalf("first settle: scroll = %v, want %v", once, want)
	}

	h.e.padTop += 40
	h.e.leavesLaid = false
	h.e.layoutIfNeeded()
	h.e.settleScrollAnchor()
	if h.e.scroll.Y != once {
		t.Fatalf("second settle in the same frame moved scroll %v -> %v", once, h.e.scroll.Y)
	}
}

// TestScrollAnchorDoesNotBrakeAnInFlightScroll moves the viewport by a
// sub-pixel step, as a reveal's glide does on its last frame, with no layout
// change. The settle must leave the step alone: shifting scroll.Y by the
// block's movement is zero here, so writing the captured offset back would
// stop the glide short of its target.
func TestScrollAnchorDoesNotBrakeAnInFlightScroll(t *testing.T) {
	h := newHarness(t, anchorProse())
	h.e.wantReveal = false
	h.e.scroll.Y = 400
	h.frame()
	a := h.e.anchor

	const step = 0.25
	h.e.scroll.Y = a.scroll - step
	h.e.settleScrollAnchor()

	if want := a.scroll - step; h.e.scroll.Y != want {
		t.Fatalf("scroll = %v, want %v: the settle wrote back over an in-flight scroll", h.e.scroll.Y, want)
	}
}

// TestScrollAnchorIndexAt covers the pure resolution rule the settle uses:
// the exact block when one starts at the place, else the nearest block at or
// before it, and -1 only when everything starts after the place.
func TestScrollAnchorIndexAt(t *testing.T) {
	leaves := []*leaf{
		{lineStart: 10},
		{lineStart: 30},
		{lineStart: 45, kind: kBlank},
		{lineStart: 90},
	}
	cases := []struct {
		place int
		want  int
		why   string
	}{
		{0, -1, "before the first block"},
		{10, 0, "exact first block"},
		{11, 0, "inside the first block"},
		{30, 1, "exact middle block"},
		{44, 1, "between blocks"},
		{45, 2, "exact blank line"},
		{90, 3, "exact last block"},
		{1000, 3, "after the last block"},
	}
	for _, c := range cases {
		if got := anchorIndexAt(leaves, c.place); got != c.want {
			t.Errorf("anchorIndexAt(place=%d) = %d, want %d (%s)", c.place, got, c.want, c.why)
		}
	}
	if got := anchorIndexAt(nil, 0); got != -1 {
		t.Errorf("anchorIndexAt(no leaves) = %d, want -1", got)
	}
}
