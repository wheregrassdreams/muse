package editor

import (
	"fmt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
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
	h.e.scroll.ScrollTo(h.e.scroll.X(), 400)
	h.frame()
	if !h.e.anchor.valid {
		t.Fatalf("no anchor captured at scroll %v", h.e.scroll.Y())
	}
	a := h.e.anchor
	before := h.e.scroll.Y()

	h.e.opts.TopInset += 48
	h.frame()

	if got, want := h.e.scroll.Y(), before+48; math.Abs(float64(got-want)) > 1 {
		t.Fatalf("scroll = %v, want %v: the layout change dragged the page instead of being compensated", got, want)
	}
	r, place, ok := h.e.anchorRectAt(a.place)
	if !ok || place != a.place {
		t.Fatalf("anchored place %d resolved to %d (ok=%v) after a plain layout change", a.place, place, ok)
	}
	if screen := r.Y - h.e.scroll.Y(); math.Abs(float64(screen-a.screen)) > 1 {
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
	h.e.scroll.ScrollTo(h.e.scroll.X(), 300)
	h.frame()
	if !h.e.anchor.valid {
		t.Fatalf("no anchor captured at scroll %v", h.e.scroll.Y())
	}

	h.e.scroll.ScrollTo(h.e.scroll.X(), 700)
	h.e.opts.TopInset += 48
	h.frame()

	if got := h.e.scroll.Y(); math.Abs(float64(got-700)) > 1 {
		t.Fatalf("scroll = %v, want 700: the anchor compensated a scroll the reader made", got)
	}
}

// TestScrollAnchorStandsAsideAcrossEdit changes the document between the
// capture and the settle. The caret reveal and the insert glide answer for
// an edit, so the anchor must stand aside rather than keep a stale place.
func TestScrollAnchorStandsAsideAcrossEdit(t *testing.T) {
	h := newHarness(t, anchorProse())
	h.e.wantReveal = false
	h.e.scroll.ScrollTo(h.e.scroll.X(), 400)
	h.frame()
	if !h.e.anchor.valid {
		t.Fatalf("no anchor captured at scroll %v", h.e.scroll.Y())
	}
	scroll := h.e.scroll.Y()

	h.e.Replace(0, 0, "x")
	h.e.settleScrollAnchor()

	if h.e.anchor.valid {
		t.Fatal("the anchor survived an edit; it must not cross a revision")
	}
	if h.e.scroll.Y() != scroll {
		t.Fatalf("scroll = %v, was %v: the anchor moved the viewport across an edit", h.e.scroll.Y(), scroll)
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
	h.e.scroll.ScrollTo(h.e.scroll.X(), 400)
	h.frame()

	a := h.e.anchor
	if !a.valid {
		t.Fatalf("no anchor captured at scroll %v", h.e.scroll.Y())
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
	if screen := r.Y - h.e.scroll.Y(); math.Abs(float64(screen-a.screen)) > 1 {
		t.Fatalf("fallback block screen position = %v, was %v", screen, a.screen)
	}
	if h.e.scroll.Y() >= a.scroll {
		t.Fatalf("scroll = %v, was %v: the folded content above the viewport did not move the page up", h.e.scroll.Y(), a.scroll)
	}
}

// TestScrollAnchorCompensatesOnce settles twice in the same frame around a
// second layout change. The first settle compensates; the second must be a
// no-op even though the block moved again.
func TestScrollAnchorCompensatesOnce(t *testing.T) {
	h := newHarness(t, anchorProse())
	h.e.wantReveal = false
	h.e.scroll.ScrollTo(h.e.scroll.X(), 400)
	h.frame()
	h.e.captureScrollAnchor()
	base := h.e.scroll.Y()

	// The frame's View normally derives padTop from the options; the settle
	// runs after it, so moving the page inset directly is the same layout
	// change without a second frame.
	h.e.padTop += 40
	h.e.leavesLaid = false
	h.e.layoutIfNeeded()
	h.e.settleScrollAnchor()
	once := h.e.scroll.Y()
	if want := base + 40; math.Abs(float64(once-want)) > 1 {
		t.Fatalf("first settle: scroll = %v, want %v", once, want)
	}

	h.e.padTop += 40
	h.e.leavesLaid = false
	h.e.layoutIfNeeded()
	h.e.settleScrollAnchor()
	if h.e.scroll.Y() != once {
		t.Fatalf("second settle in the same frame moved scroll %v -> %v", once, h.e.scroll.Y())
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
	h.e.scroll.ScrollTo(h.e.scroll.X(), 400)
	h.frame()
	a := h.e.anchor

	const step = 0.25
	h.e.scroll.ScrollTo(h.e.scroll.X(), a.scroll-step)
	h.e.settleScrollAnchor()

	if want := a.scroll - step; h.e.scroll.Y() != want {
		t.Fatalf("scroll = %v, want %v: the settle wrote back over an in-flight scroll", h.e.scroll.Y(), want)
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

// TestScrollCausePriority pins the frame's order: the reader outranks a
// reveal, and a reveal outranks the anchor's compensation. A cause may only
// claim the frame when nothing more important already has.
func TestScrollCausePriority(t *testing.T) {
	e := &Editor{editorView: editorView{frame: 1, scroll: ui.NewScrollState()}}
	e.beginScrollFrame()

	if !e.claimScrollCause(scrollCompensate) {
		t.Fatal("the anchor could not claim an empty frame")
	}
	if !e.claimScrollCause(scrollReveal) {
		t.Fatal("a reveal could not outrank the anchor's compensation")
	}
	if e.claimScrollCause(scrollCompensate) {
		t.Fatal("the anchor ran after a reveal had claimed the frame")
	}
	if !e.claimScrollCause(scrollReader) {
		t.Fatal("the reader could not outrank a reveal")
	}
	if e.claimScrollCause(scrollReveal) {
		t.Fatal("a reveal ran after the reader had claimed the frame")
	}
	if e.claimScrollCause(scrollCompensate) {
		t.Fatal("the anchor ran after the reader had claimed the frame")
	}
}

// TestScrollCauseReaderClaimCrossesTheInputGap: input arrives between frames,
// so a reader claim is made for the frame that is about to be built and must
// survive beginScrollFrame. The frame after it starts clean, so the claim can
// never suppress a later reveal.
func TestScrollCauseReaderClaimCrossesTheInputGap(t *testing.T) {
	e := &Editor{editorView: editorView{frame: 5, scroll: ui.NewScrollState()}}
	e.claimReaderScroll()

	e.frame = 6
	e.beginScrollFrame()
	if got := e.scrollCauseNow(); got != scrollReader {
		t.Fatalf("the coming frame's cause = %d, want scrollReader", got)
	}
	if e.claimScrollCause(scrollReveal) {
		t.Fatal("a reveal claimed the reader's frame")
	}

	e.frame = 7
	e.beginScrollFrame()
	if got := e.scrollCauseNow(); got != scrollNone {
		t.Fatalf("the next frame inherited the stale cause %d", got)
	}
	if !e.claimScrollCause(scrollReveal) {
		t.Fatal("a stale reader claim suppressed the next frame's reveal")
	}
}

// TestScrollCompensationSurvivesReveal: the anchor applies its correction
// first, the reveal then writes an absolute position, and the correction is
// added back on top exactly once.
func TestScrollCompensationSurvivesReveal(t *testing.T) {
	// A document taller than the viewport, so revealTarget's clamp to the
	// scroll range does not swallow the correction under test.
	e := &Editor{editorView: editorView{frame: 1, scroll: ui.NewScrollState(), docH: 1000, viewH: 500}}
	e.beginScrollFrame()

	const correction = float32(37)
	e.scroll.ScrollTo(e.scroll.X(), 200) // where the anchor left the view
	if !e.claimScrollCompensation(correction) {
		t.Fatal("the anchor could not claim the frame")
	}
	if !e.claimScrollCause(scrollReveal) {
		t.Fatal("the reveal could not outrank the anchor's compensation")
	}

	const reveal = float32(150)
	if got, want := e.revealTarget(reveal), reveal+correction; got != want {
		t.Fatalf("revealed to %.1f, want %.1f (the reveal's target plus the anchor's correction)", got, want)
	}
	if got := e.takeScrollCompensation(); got != 0 {
		t.Fatalf("the correction was applied twice: %.1f left over", got)
	}
}

// TestScrollInputClaimsTheComingFrame: a wheel can be left to the scroll
// container, which moves the view after this hook returns false. The input
// path therefore claims the reader even when scroll.Y did not move here, for
// the frame that the event is about to build.
func TestScrollInputClaimsTheComingFrame(t *testing.T) {
	e := &Editor{editorView: editorView{frame: 3, scroll: ui.NewScrollState()}}
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	e.scrollInput(ui.ScrollEvent{DY: 12})

	if got := e.scrollCauseNow(); got != scrollReader {
		t.Fatalf("cause after a wheel = %d, want scrollReader", got)
	}
	e.frame = 4
	e.beginScrollFrame()
	if got := e.scrollCauseNow(); got != scrollReader {
		t.Fatalf("the coming frame's cause = %d, want scrollReader", got)
	}
	if e.claimScrollCause(scrollReveal) {
		t.Fatal("the reveal overruled the wheel's frame")
	}
}

// TestScrollCompensationClampsAtTheTop: a correction that would put the view
// above the document's start stops at zero, as the anchor's own write does.
func TestScrollCompensationClampsAtTheTop(t *testing.T) {
	e := &Editor{editorView: editorView{frame: 1, scroll: ui.NewScrollState()}}
	e.beginScrollFrame()
	if !e.claimScrollCompensation(-50) {
		t.Fatal("the anchor could not claim the frame")
	}
	if got := e.revealTarget(10); got != 0 {
		t.Fatalf("revealed to %.1f, want 0 above the document's start", got)
	}
}

// TestScrollbarThumbHoldsPlaceWhileContentIsMeasured is the regression for
// the jittering thumb: an offscreen block that measures itself during a
// scroll grows the content height, and a thumb placed as a fraction of the
// live extent moved backwards on frames where the scroll offset did not
// change. The bar therefore keeps one frozen (view, content) pair for the
// whole gesture: Y may only move with the offset, and the length stays put.
func TestScrollbarThumbHoldsPlaceWhileContentIsMeasured(t *testing.T) {
	var s scrollbarThumbState
	now := time.Unix(1, 0)
	const (
		view   = float32(700)
		offset = float32(240)
	)
	content := float32(12000)
	s.update(now, 0, view, content, true)
	if show, _ := s.update(now.Add(16*time.Millisecond), offset, view, content, true); !show {
		t.Fatal("the bar did not show after the offset moved")
	}

	bar := func() (float32, float32) {
		v, c := s.extents(view, content)
		b := ui.Scrollbar{Box: ui.Rect{H: view}, View: v, Content: c, Offset: offset}
		return b.Thumb()
	}
	wantY, wantH := bar()
	if wantH <= 0 {
		t.Fatalf("the bar has no thumb at view=%.0f content=%.0f", view, content)
	}

	// Each frame measures one more image block, exactly as the 120-image
	// note did. The offset never moves.
	for i := 1; i <= 20; i++ {
		content += 24
		at := now.Add(time.Duration(16*(i+1)) * time.Millisecond)
		s.update(at, offset, view, content, true)
		y, h := bar()
		if y < wantY-0.5 {
			t.Fatalf("thumb reversed on frame %d: y=%.2f, was %.2f, while the offset stayed %.0f and the content grew to %.0f", i, y, wantY, offset, content)
		}
		if math.Abs(float64(h-wantH)) > 0.5 {
			t.Fatalf("thumb length changed on frame %d: h=%.2f, was %.2f, while the offset stayed %.0f", i, h, wantH, offset)
		}
	}

	// Once the gesture settles, the frozen pair eases to the latest
	// measurement, so the bar is not permanently stale.
	at := now.Add(scrollbar.VisibleFor + 40*time.Millisecond)
	for i := 0; i < 40; i++ {
		s.update(at.Add(time.Duration(i)*16*time.Millisecond), offset, view, content, true)
	}
	if got := s.content; math.Abs(float64(got-content)) > 0.5 {
		t.Fatalf("settled content extent = %.2f, want %.2f", got, content)
	}
	if got := s.view; math.Abs(float64(got-view)) > 0.5 {
		t.Fatalf("settled view extent = %.2f, want %.2f", got, view)
	}
}

func TestEditorScrollbarOnlyAfterScrolling(t *testing.T) {
	e := New(strings.Repeat("paragraph content\n\n", 100), Options{})
	var now time.Time
	tt := ui.NewTester(func() {
		c := ui.Current()
		now = c.Now()
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() { e.View().Style(style.Grow(1)) })
	}, 1000, 700)
	tt.Frame()
	tt.Frame()
	tt.MoveTo(ui.Point{X: 990, Y: 100})
	tt.Frame()
	if e.scrollIndicator.Visible(now, e.scroll.X(), e.scroll.Y()) {
		t.Fatal("hover showed scrollbar")
	}
	tt.Scroll(ui.Point{X: 500, Y: 200}, 0, 120)
	tt.Frame()
	tt.Frame()
	if e.scroll.Y() == 0 || !e.scrollIndicator.Visible(now, e.scroll.X(), e.scroll.Y()) {
		t.Fatal("actual scrolling did not show scrollbar")
	}
	tt.MoveTo(ui.Point{X: 990, Y: 200})
	tt.Advance(scrollbar.VisibleFor + time.Second)
	tt.Frame()
	if e.scrollIndicator.Visible(now, e.scroll.X(), e.scroll.Y()) {
		t.Fatal("hover kept scrollbar alive")
	}
}

func scrollControlHarness(t *testing.T, wide bool) (*harness, *leaf) {
	t.Helper()
	var src string
	if wide {
		cells := make([]string, 6)
		for i := range cells {
			cells[i] = strings.Repeat("wide-content-", 5) + string(rune('A'+i))
		}
		src = "| " + strings.Join(cells, " | ") + " |\n|" + strings.Repeat(" --- |", len(cells)) + "\n| " + strings.Join(cells, " | ") + " |"
	} else {
		src = "| A | B |\n| --- | --- |\n| one | two |"
	}
	src += "\n\n```go\npackage sample\n```\n\nafter marker\n\n" + strings.Repeat("scrollable document content\n\n", 50)
	h := newHarness(t, src)
	if wide {
		opts := h.e.Options()
		opts.MaxWidth = 420
		h.e.SetOptions(opts)
		h.frame()
	}
	return h, documentTestTable(t, h.e)
}

func tableOverlayControlRects(t *testing.T, h *harness, table *leaf) map[string]ui.Rect {
	t.Helper()
	viewport := ui.Rect{X: 0, Y: 0, W: h.e.elemW, H: h.e.viewH}
	rowY0, rowY1 := table.geom.rowY[0], table.geom.rowY[1]
	colRight := tableContentX(table) + table.geom.colX[1]
	addColumnX := tableContentX(table) + table.geom.w + 4
	return map[string]ui.Rect{
		"cell menu":     {X: colRight - 6, Y: table.y + (rowY0+rowY1)/2 - 12 - h.e.scroll.Y(), W: 12, H: 24},
		"row handle":    {X: table.x - 18, Y: table.y + (rowY0+rowY1)/2 - h.e.lk.size*1.15/2 - h.e.scroll.Y(), W: 14, H: h.e.lk.size * 1.15},
		"column handle": {X: (max(table.x, tableContentX(table)+table.geom.colX[0])+min(table.x+tableViewportWidth(table), tableContentX(table)+table.geom.colX[1]))/2 - 10, Y: table.y - 18 - h.e.scroll.Y(), W: 20, H: 14},
		"add row":       {X: table.x + 2, Y: table.y + table.geom.rowY[len(table.geom.rowY)-1] + 10 - h.e.scroll.Y(), W: min(table.geom.w, tableViewportWidth(table)), H: 14},
		"add column":    {X: addColumnX, Y: table.y + 2, W: 14, H: table.geom.rowY[len(table.geom.rowY)-1]},
		"viewport":      viewport,
	}
}

func TestTableOverlayControlsRouteActualMixedScroll(t *testing.T) {
	for _, name := range []string{"cell menu", "row handle", "column handle", "add row", "add column"} {
		t.Run(name, func(t *testing.T) {
			h, table := scrollControlHarness(t, true)
			if blockContentWidth(table) <= blockViewport(table).W {
				t.Fatalf("fixture table does not overflow: content=%v viewport=%v", blockContentWidth(table), blockViewport(table).W)
			}
			if name == "add column" {
				contentW := blockContentWidth(table)
				h.e.setBlockHorizontal(table, contentW-blockViewport(table).W)
				h.frame()
			}
			r := tableOverlayControlRects(t, h, table)[name]
			if r.W <= 0 || r.H <= 0 {
				t.Fatalf("invalid %s hit rect: %+v", name, r)
			}
			x, y := r.X+r.W/2, r.Y+r.H/2
			beforeX, beforeY := table.horizontal.Offset, h.e.scroll.Y()
			dx := float32(24)
			if name == "add column" {
				dx = -24 // its external capsule is exposed at the rightmost edge
			}
			h.tt.Scroll(ui.Point{X: x, Y: y}, dx, 12)
			h.frame()
			if (table.horizontal.Offset-beforeX)*dx <= 0 || h.e.scroll.Y() <= beforeY {
				t.Fatalf("%s did not route mixed touchpad scroll: horizontal %v -> %v, document %v -> %v", name, beforeX, table.horizontal.Offset, beforeY, h.e.scroll.Y())
			}
		})
	}
}

func TestTableOverlayControlsRouteActualVerticalScroll(t *testing.T) {
	for _, name := range []string{"cell menu", "row handle", "column handle", "add row", "add column"} {
		t.Run(name, func(t *testing.T) {
			h, table := scrollControlHarness(t, false)
			r := tableOverlayControlRects(t, h, table)[name]
			if r.W <= 0 || r.H <= 0 {
				t.Fatalf("invalid %s hit rect: %+v", name, r)
			}
			before := h.e.scroll.Y()
			h.tt.Scroll(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 24)
			h.frame()
			if h.e.scroll.Y() <= before {
				t.Fatalf("%s blocked vertical touchpad scroll: %v -> %v", name, before, h.e.scroll.Y())
			}
		})
	}
}

func TestHorizontalBarHoverDoesNotShowOrExtendIt(t *testing.T) {
	h, table := scrollControlHarness(t, true)
	box := blockViewport(table)
	barY := box.Y + box.H - 4 - h.e.scroll.Y()
	h.tt.MoveTo(ui.Point{X: box.X + box.W/2, Y: barY})
	h.frame()
	if table.horizontal.Shown || table.horizontal.Indicator.Visible(time.Now(), table.horizontal.Offset, 0) {
		t.Fatal("hover showed the horizontal scrollbar without scrolling")
	}
	h.tt.Scroll(ui.Point{X: box.X + box.W/2, Y: box.Y + 30 - h.e.scroll.Y()}, 40, 0)
	h.frame()
	if !table.horizontal.Shown {
		t.Fatal("actual horizontal scrolling did not show the scrollbar")
	}
	until := table.horizontal.Indicator.Remaining(time.Now())
	track, _ := horizontalBarRects(box, blockContentWidth(table), table.horizontal.Offset)
	h.tt.MoveTo(ui.Point{X: track.X + track.W/2, Y: track.Y + 1 - h.e.scroll.Y()})
	h.tt.Advance(scrollbar.VisibleFor + time.Second)
	h.frame()
	if table.horizontal.Shown {
		t.Fatal("hover kept the horizontal scrollbar visible")
	}
	if until <= 0 {
		t.Fatal("actual scroll did not start the indicator lifetime")
	}
}

func TestHorizontalThumbDragPreservesSelectionsAndSourceMode(t *testing.T) {
	for _, mode := range []string{"text", "rectangle", "structure"} {
		t.Run(mode, func(t *testing.T) {
			h, table := scrollControlHarness(t, true)
			e := h.e
			code := -1
			for _, l := range e.leaves {
				if l.kind == kCode {
					code = l.lineStart
					break
				}
			}
			if code < 0 {
				t.Fatal("fixture has no source-toggleable code block")
			}
			e.sourceOK, e.sourceAt = true, code
			switch mode {
			case "text":
				a := strings.Index(e.Source(), "wide-content")
				e.Select(a, a+5)
			case "rectangle":
				a := strings.Index(e.Source(), "wide-content")
				e.setSessionSelection(a, a+5)
				e.block = &blockSelection{x0: 10, y0: 20, left: 10, right: 20, top: 20, bottom: 30, ranges: []Range{{Start: a, End: a + 5}}}
			case "structure":
				e.selectTableAxis(table, tableRows, 1, 1, false)
			}
			h.frame()
			table = documentTestTable(t, e)
			e.scroll.ScrollTo(e.scroll.X(), max(table.y-20, 0))
			h.frame()
			beforeText := e.SelectedText()
			beforeAnchor, beforeCaret, beforeMode := e.Session.Selection().Anchor, e.Caret(), e.vimController().Mode()
			var beforeBlock *blockSelection
			if e.block != nil {
				b := *e.block
				b.ranges = append([]Range(nil), e.block.ranges...)
				beforeBlock = &b
			}
			var beforeTable *tableSelection
			if e.tableSelection != nil {
				s := *e.tableSelection
				beforeTable = &s
			}
			beforeSource, beforeSourceAt, beforeMarkdown := e.sourceOK, e.sourceAt, e.Source()

			box := blockViewport(table)
			h.tt.Scroll(ui.Point{X: box.X + box.W/2, Y: box.Y + 30 - e.scroll.Y()}, 40, 0)
			h.frame()
			track, thumb := horizontalBarRects(box, blockContentWidth(table), table.horizontal.Offset)
			if !table.horizontal.Shown || thumb.W <= 0 {
				t.Fatalf("scroll did not expose a usable horizontal thumb: shown=%v x=%v content=%v viewport=%+v scrollY=%v", table.horizontal.Shown, table.horizontal.Offset, blockContentWidth(table), box, e.scroll.Y())
			}
			x, y := thumb.X+thumb.W/2, thumb.Y+1-e.scroll.Y()
			h.tt.Press(ui.Point{X: x, Y: y}, 0)
			h.frame()
			if e.horizontalDrag == nil {
				t.Fatal("pressing the visible horizontal thumb did not start its drag")
			}
			h.tt.MoveTo(ui.Point{X: track.X + track.W - 1, Y: y})
			h.frame()
			h.tt.Release(ui.Point{X: track.X + track.W - 1, Y: y})
			h.frame()
			if e.SelectedText() != beforeText || e.Session.Selection().Anchor != beforeAnchor || e.Caret() != beforeCaret || e.vimController().Mode() != beforeMode || !reflect.DeepEqual(e.block, beforeBlock) || !reflect.DeepEqual(e.tableSelection, beforeTable) {
				t.Fatalf("thumb drag changed %s selection: text=%q anchor=%d caret=%d mode=%q block=%+v table=%+v", mode, e.SelectedText(), e.Session.Selection().Anchor, e.Caret(), e.vimController().Mode(), e.block, e.tableSelection)
			}
			if e.sourceOK != beforeSource || e.sourceAt != beforeSourceAt || e.Source() != beforeMarkdown {
				t.Fatal("thumb drag changed source mode or Markdown")
			}
		})
	}
}

func dragScrollHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, strings.Repeat("普通正文，用于检查滚动中按下鼠标以及正常拖选。\n\n", 120))
	h.e.scroll.ScrollTo(h.e.scroll.X(), 1000)
	h.frame()
	return h
}

func TestStationaryPressDuringScrollDoesNotStartEdgeAutoscroll(t *testing.T) {
	for _, down := range []bool{true, false} {
		name, y, delta := "down", float32(120), float32(240)
		if !down {
			name, y, delta = "up", 580, -240
		}
		t.Run(name, func(t *testing.T) {
			h := dragScrollHarness(t)
			x := h.e.colX + 100
			h.tt.MoveTo(ui.Point{X: x, Y: y})
			h.frame()
			h.tt.Scroll(ui.Point{X: x, Y: y}, 0, delta)
			h.frame()
			before := h.e.scroll.Y()
			h.tt.Press(ui.Point{X: x, Y: y}, 0) // no intervening mouse movement
			h.frame()
			if got := h.e.scroll.Y(); math.Abs(float64(got-before)) > .01 {
				t.Fatalf("stationary press started phantom autoscroll: before=%v after=%v pointerY=%v", before, got, h.e.pointerY)
			}
			caret := h.e.Caret()
			// The touchpad's residual deltas keep arriving under a stationary
			// held mouse. Only those deltas may move the document.
			for _, tail := range []float32{160, 80, 40, 20, 10} {
				if !down {
					tail = -tail
				}
				want := h.e.scroll.Y() + tail
				h.tt.Scroll(ui.Point{X: x, Y: y}, 0, tail)
				h.frame()
				if got := h.e.scroll.Y(); math.Abs(float64(got-want)) > .01 {
					t.Fatalf("residual scroll fed edge autoscroll: got=%v want=%v pointerY=%v", got, want, h.e.pointerY)
				}
			}
			settled := h.e.scroll.Y()
			for range 8 {
				h.tt.Advance(32 * time.Millisecond)
				h.frame()
			}
			if h.e.scroll.Y() != settled || h.e.Caret() != caret || h.e.Session.Selection().Anchor != caret {
				t.Fatalf("holding after scroll settled moved page or selection: scroll=%v want=%v anchor=%d caret=%d wantCaret=%d", h.e.scroll.Y(), settled, h.e.Session.Selection().Anchor, h.e.Caret(), caret)
			}
			h.tt.Release(ui.Point{X: x, Y: y})
			h.frame()
		})
	}
}

func TestRealSelectionDragStillAutoscrollsOutsideViewport(t *testing.T) {
	for _, down := range []bool{true, false} {
		name, edge := "bottom", float32(730)
		if !down {
			name, edge = "top", -30
		}
		t.Run(name, func(t *testing.T) {
			h := dragScrollHarness(t)
			x := h.e.colX + 100
			h.tt.Press(ui.Point{X: x, Y: 350}, 0)
			h.frame()
			anchor, before := h.e.Session.Selection().Anchor, h.e.scroll.Y()
			h.tt.MoveTo(ui.Point{X: x, Y: edge})
			h.frame()
			for range 4 {
				h.tt.Advance(16 * time.Millisecond)
				h.frame()
			}
			if (down && h.e.scroll.Y() <= before) || (!down && h.e.scroll.Y() >= before) || h.e.Session.Selection().Anchor != anchor || h.e.Caret() == anchor {
				t.Fatalf("real edge drag no longer scrolls and extends selection: scroll=%v before=%v anchor=%d caret=%d", h.e.scroll.Y(), before, h.e.Session.Selection().Anchor, h.e.Caret())
			}
			h.tt.Release(ui.Point{X: x, Y: edge})
			h.frame()
			settled := h.e.scroll.Y()
			h.tt.Advance(80 * time.Millisecond)
			h.frame()
			if h.e.pointerDrag.active || h.e.scroll.Y() != settled {
				t.Fatal("releasing a real drag left autoscroll running")
			}
		})
	}
}

func TestPressDuringWheelGlideDoesNotFeedSelectionAutoscroll(t *testing.T) {
	for _, down := range []bool{true, false} {
		name, y, delta := "down", float32(120), float32(240)
		if !down {
			name, y, delta = "up", 580, -240
		}
		t.Run(name, func(t *testing.T) {
			h := dragScrollHarness(t)
			x, start := h.e.colX+100, h.e.scroll.Y()
			h.tt.MoveTo(ui.Point{X: x, Y: y})
			h.tt.Wheel(ui.Point{X: x, Y: y}, 0, delta, false, 0)
			h.tt.Advance(30 * time.Millisecond)
			h.frame()
			travel := (h.e.scroll.Y() - start) / delta
			if travel <= 0 || travel >= 1 {
				t.Fatalf("fixture must press while wheel glide is unfinished: fraction=%v", travel)
			}
			h.tt.Press(ui.Point{X: x, Y: y}, 0)
			h.frame()
			caret := h.e.Caret()
			for range 30 {
				h.tt.Advance(16 * time.Millisecond)
				h.frame()
				travel = (h.e.scroll.Y() - start) / delta
				if travel < 0 || travel > 1.01 || h.e.Caret() != caret || h.e.Session.Selection().Anchor != caret {
					t.Fatalf("held mouse fed wheel glide into selection autoscroll: fraction=%v anchor=%d caret=%d wantCaret=%d", travel, h.e.Session.Selection().Anchor, h.e.Caret(), caret)
				}
			}
			h.tt.Release(ui.Point{X: x, Y: y})
			h.frame()
		})
	}
}

func TestHorizontalAcceptanceTableMovesAsOneClippedObject(t *testing.T) {
	const src = "before\n\n| C0 | C1 | C2 | C3 | C4 | C5 |\n| --- | --- | --- | --- | --- | --- |\n| a | b | c | d | e | f |\n\nafter"
	h := newHarness(t, src)
	opts := h.e.Options()
	opts.MaxWidth = 260
	h.e.SetOptions(opts)
	h.frame()
	h.frame()
	table := documentTestTable(t, h.e)
	box := blockViewport(table)
	if table.geom.w <= box.W+100 {
		t.Fatal("fixture must have a genuinely wider table than its viewport")
	}
	cell := table.tab.rows[0][2]
	beforeCaret, ok := h.e.caretRect(cell.start)
	if !ok {
		t.Fatal("table cell has no native caret geometry")
	}
	lineY := int(table.y + table.geom.rowY[1] - 3)
	beforeGrid := h.tt.Image().RGBAAt(int(table.x+table.geom.colX[1]), lineY)
	bg := h.tt.Image().RGBAAt(5, 5)
	if beforeGrid == bg {
		t.Fatal("grid probe does not exercise a rendered column border")
	}
	beforeY, beforeSource := h.e.scroll.Y(), h.e.Source()
	h.tt.Scroll(ui.Point{X: box.X + 24, Y: box.Y + 20}, 90, 0)
	h.frame()
	if table.horizontal.Offset != 90 || h.e.scroll.Y() != beforeY || h.e.Source() != beforeSource {
		t.Fatalf("horizontal scroll changed source/vertical page position: x=%v y=%v", table.horizontal.Offset, h.e.scroll.Y())
	}
	afterCaret, _ := h.e.caretRect(cell.start)
	if math.Abs(float64(afterCaret.X-(beforeCaret.X-90))) > .1 {
		t.Fatalf("table text did not use its grid's transform: before=%+v after=%+v", beforeCaret, afterCaret)
	}
	gridX := int(table.x + table.geom.colX[2] - 90)
	if got := h.tt.Image().RGBAAt(gridX, lineY); got != beforeGrid {
		t.Fatalf("grid stayed fixed while text moved: grid pixel=%v want=%v", got, beforeGrid)
	}
	if got := h.e.hitTest(afterCaret.X+.1, afterCaret.Y+afterCaret.H/2); got != cell.start {
		t.Fatalf("scrolled cell hit changed source column: got=%d want=%d", got, cell.start)
	}
	for y := int(box.Y + 4); y < int(box.Y+box.H-4); y++ {
		for _, x := range []int{int(box.X - 12), int(box.X+box.W) + 12} {
			if got := h.tt.Image().RGBAAt(x, y); got != bg {
				t.Fatalf("table content escaped its shared viewport at %d,%d: %v", x, y, got)
			}
		}
	}
	h.shot("horizontal-table-as-one-object")
	if !table.horizontal.Shown {
		t.Fatal("actual horizontal movement did not reveal the scrollbar")
	}
	h.tt.Advance(scrollbar.VisibleFor + time.Second)
	h.frame()
	if table.horizontal.Shown {
		t.Fatal("hover kept the block's scrollbar visible after scrolling stopped")
	}
}

func TestHorizontalAcceptanceCodeAndMathShareClippedBlockPolicy(t *testing.T) {
	src := "before\n\n```go\nvar text = \"" + strings.Repeat("long_content_", 30) + "\"\n```\n\n\\[\n" + strings.Repeat("x^2 + ", 30) + "y^2\n\\]\n\nafter"
	for _, dark := range []bool{false, true} {
		name, theme := "light", ui.LightTheme()
		if dark {
			name, theme = "dark", ui.DarkTheme()
		}
		t.Run(name, func(t *testing.T) {
			h := &harness{t: t, e: New(src, Options{FontSize: 16, MaxWidth: 420, PadX: 24})}
			h.tt = h.tester(func() {
				// TODO(mygo 1.0): .Background(theme.Background) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Themed(theme).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Background)).Children(func() { h.e.View().Style(style.Grow(1)) })
			}, 620, 520)
			h.frame()
			h.frame()
			h.e.Select(len(src), len(src))
			h.frame()
			for _, l := range h.e.leaves {
				if l.kind != kCode && l.kind != kMath {
					continue
				}
				box := blockViewport(l)
				if blockContentWidth(l) <= box.W+100 {
					t.Fatalf("long block was shrunk/wrapped instead of overflowing: kind=%v content=%v viewport=%v", l.kind, blockContentWidth(l), box.W)
				}
				h.tt.Scroll(ui.Point{X: box.X + 20, Y: box.Y + box.H/2}, 120, 0)
				h.frame()
				if l.horizontal.Offset != 120 || !l.horizontal.Shown {
					t.Fatalf("block did not scroll independently: kind=%v offset=%v shown=%v", l.kind, l.horizontal.Offset, l.horizontal.Shown)
				}
				bg := h.tt.Image().RGBAAt(2, 2)
				for y := int(box.Y + 4); y < int(box.Y+box.H-4); y++ {
					for _, x := range []int{int(box.X - 8), int(box.X+box.W) + 8} {
						if pixel := h.tt.Image().RGBAAt(x, y); pixel != bg {
							t.Fatalf("block escaped viewport: kind=%v pixel=(%d,%d) color=%v", l.kind, x, y, pixel)
						}
					}
				}
			}
			if h.e.Source() != src || h.e.scroll.Y() != 0 {
				t.Fatal("block scrolling changed source or moved the page vertically")
			}
			saveTableScrollShot(t, h, "horizontal-code-math-"+name)
		})
	}
}

func TestHorizontalScrollCoreKeepsIndependentBlockState(t *testing.T) {
	code := "```text\n" + strings.Repeat("0123456789abcdef", 60) + "\n```"
	tex := "\\[\n" + strings.Repeat("x+", 100) + "x\n\\]"
	table := "| A | B | C |\n| --- | --- | --- |\n| " + strings.Repeat("wide", 80) + " | middle | end |"
	src := code + "\n\n" + tex + "\n\n" + table + "\n\nend"
	h := newHarness(t, src)
	e := h.e
	e.layoutIfNeeded()

	var codeLeaf, mathLeaf, tableLeaf *leaf
	for _, l := range e.leaves {
		switch l.kind {
		case kCode:
			codeLeaf = l
		case kMath:
			mathLeaf = l
		case kTable:
			tableLeaf = l
		}
	}
	if codeLeaf == nil || mathLeaf == nil || tableLeaf == nil {
		t.Fatal("fixture did not produce code, math, and table blocks")
	}
	for name, l := range map[string]*leaf{"code": codeLeaf, "math": mathLeaf, "table": tableLeaf} {
		if w, vw := blockContentWidth(l), blockViewport(l).W; w <= vw {
			t.Fatalf("%s fixture does not overflow: content=%v viewport=%v", name, w, vw)
		}
		if !e.setBlockHorizontal(l, 24) || l.horizontal.Offset != 24 {
			t.Fatalf("%s block did not retain an independent horizontal offset", name)
		}
	}
	e.setBlockHorizontal(mathLeaf, 0)
	e.setBlockHorizontal(tableLeaf, 0)

	codeOffset := codeLeaf.codeLines()[0].off + 40
	codeCaret, ok := e.caretRect(codeOffset)
	if !ok {
		t.Fatal("long code caret has no geometry")
	}
	beforeScroll, beforeSource := e.scroll.Y(), e.Source()
	if !e.setBlockHorizontal(codeLeaf, 120) {
		t.Fatal("long code did not accept a horizontal offset")
	}
	e.revealHorizontalCaret(codeOffset)
	if codeLeaf.horizontal.Offset == 0 {
		t.Fatal("caret reveal reset the horizontal offset")
	}
	if got := e.hitTest(codeCaret.X-codeLeaf.horizontal.Offset+120, codeCaret.Y+codeCaret.H/2); got == codeOffset {
		t.Fatal("hit test unexpectedly used pre-scroll code coordinates")
	}
	codeCaret, _ = e.caretRect(codeOffset)
	if got := e.hitTest(codeCaret.X+0.1, codeCaret.Y+codeCaret.H/2); got != codeOffset {
		t.Fatalf("code caret/hit round trip = %d, want %d", got, codeOffset)
	}

	cell := tableLeaf.tab.rows[1][0]
	cellOffset := cell.start + 12
	e.setBlockHorizontal(tableLeaf, 80)
	cellCaret, ok := e.caretRect(cellOffset)
	if !ok {
		t.Fatal("scrolled table cell caret has no geometry")
	}
	if got := e.hitTest(cellCaret.X+0.1, cellCaret.Y+cellCaret.H/2); got != cellOffset {
		t.Fatalf("table cell caret/hit round trip = %d, want %d", got, cellOffset)
	}
	if e.scroll.Y() != beforeScroll || e.Source() != beforeSource {
		t.Fatalf("horizontal movement changed source or vertical scroll: scroll=%v sourceChanged=%v", e.scroll.Y(), e.Source() != beforeSource)
	}
	e.scroll.ScrollTo(500, 30)
	beforeX := codeLeaf.horizontal.Offset
	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	e.scrollBlock(ui.ScrollEvent{X: codeLeaf.x + 10, Y: codeLeaf.y + 10, DX: 20})
	if e.scroll.Y() != 30 || codeLeaf.horizontal.Offset == beforeX {
		t.Fatalf("horizontal-only input changed vertical state or failed horizontally: y=%v x=%v", e.scroll.Y(), codeLeaf.horizontal.Offset)
	}
	e.scrollBlock(ui.ScrollEvent{X: codeLeaf.x + 10, Y: codeLeaf.y + 10, DX: 10, DY: 8})
	if e.scroll.Y() != 38 {
		t.Fatalf("mixed-axis input swallowed vertical movement: y=%v, want 38", e.scroll.Y())
	}

	// Editing the existing table keeps its presentation offset, clamped to
	// the new range if its geometry changes.
	e.setBlockHorizontal(tableLeaf, 80)
	e.replace(cell.start, cell.start+1, "W")
	e.layoutIfNeeded()
	var editedTable *leaf
	for _, l := range e.leaves {
		if l.kind == kTable {
			editedTable = l
		}
	}
	if editedTable == nil {
		t.Fatal("editing an existing cell removed its table")
	}
	if editedTable.horizontal.Offset != 80 {
		t.Fatalf("editing the existing table discarded its horizontal viewport: got=%v want=80", editedTable.horizontal.Offset)
	}

	// Reopening/replacing the whole source resets presentation state, even
	// when the replacement has identical source text and block positions.
	e.setBlockHorizontal(codeLeaf, 100)
	e.SetSource(src)
	e.layoutIfNeeded()
	for _, l := range e.leaves {
		if l.horizontal.Offset != 0 {
			t.Fatalf("source replacement carried a stale horizontal offset on %v: %v", l.kind, l.horizontal.Offset)
		}
	}
}

func TestHorizontalScrollIndicatorTracksActualMovementOnly(t *testing.T) {
	src := "```text\n" + strings.Repeat("wide-line-", 80) + "\n```\n\nend"
	h := newHarness(t, src)
	e := h.e
	e.layoutIfNeeded()
	l := e.leaves[0]
	if blockContentWidth(l) <= blockViewport(l).W {
		t.Fatal("fixture must overflow horizontally")
	}
	track, _ := horizontalBarRects(blockViewport(l), blockContentWidth(l), l.horizontal.Offset)

	// Painting and hovering alone do not create a scroll indicator.
	h.tt.MoveTo(ui.Point{X: track.X + 10, Y: track.Y + 1})
	h.frame()
	if l.horizontal.Shown {
		t.Fatal("hover showed the horizontal bar")
	}

	// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
	if !e.scrollBlock(ui.ScrollEvent{X: l.x + 10, Y: l.y + 10, DX: 40}) {
		t.Fatal("horizontal wheel was not routed to the overflowing block")
	}
	h.frame()
	if !l.horizontal.Shown {
		t.Fatal("actual horizontal movement did not show the bar")
	}

	h.tt.Advance(701 * time.Millisecond)
	h.frame()
	if l.horizontal.Shown {
		t.Fatal("expired horizontal bar remained visible")
	}

	maxX := blockContentWidth(l) - blockViewport(l).W
	e.setBlockHorizontal(l, maxX)
	h.frame()
	if !l.horizontal.Shown {
		t.Fatal("actual movement to the edge did not show the bar")
	}
	beforeEdge := l.horizontal.Offset
	e.scrollBlock(ui.ScrollEvent{X: l.x + 10, Y: l.y + 10, DX: 100})
	if l.horizontal.Offset != beforeEdge {
		t.Fatalf("edge scroll changed offset from %v to %v", beforeEdge, l.horizontal.Offset)
	}
	h.frame()
	if !l.horizontal.Shown {
		t.Fatal("bar disappeared before its actual-movement lifetime expired")
	}
	h.tt.Advance(701 * time.Millisecond)
	h.frame()
	if l.horizontal.Shown {
		t.Fatal("edge interaction kept an expired bar visible")
	}
	e.scrollBlock(ui.ScrollEvent{X: l.x + 10, Y: l.y + 10, DX: 100})
	h.frame()
	if l.horizontal.Shown {
		t.Fatal("ineffective scrolling at the edge revived an expired bar")
	}
}

func TestHorizontalCodeDocumentRetainsViewportWhileEditing(t *testing.T) {
	src := strings.Repeat("wide_code_", 80)
	e := New(src, Options{Code: "go", FontSize: 16, MaxWidth: 420})
	h := &harness{t: t, e: e}
	h.tt = h.tester(func() { e.View().Style(style.Width(style.Fill), style.Height(style.Fill)) }, 620, 400)
	h.frame()
	h.frame()
	e.setBlockHorizontal(e.leaves[0], 120)
	h.frame()
	e.replace(25, 26, "W")
	e.commit(25, 25)
	e.layoutIfNeeded()
	if got := e.leaves[0].horizontal.Offset; got != 120 {
		t.Fatalf("editing a code document reset its horizontal viewport: got=%v want=120", got)
	}
	e.SetSource(src)
	e.layoutIfNeeded()
	if got := e.leaves[0].horizontal.Offset; got != 0 {
		t.Fatalf("opening a code document retained the previous document's viewport: %v", got)
	}
}

// TestWheelNotchScrollsThePageInTheEvent pins the wheel's ownership: a mouse
// wheel's notch is applied to the page by the editor's own scroll handler, in
// the event, rather than left to the scroll container, whose notches glide
// for 150 ms. A touchpad's precise move and a Shift-turn stay the container's.
func TestWheelNotchScrollsThePageInTheEvent(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&src, "Wheel line %03d: the quick brown fox jumps over the lazy dog.\n", i)
	}
	h := newHarness(t, src.String())
	h.focus()
	h.scrollTo(120)

	before := h.e.scroll.Y()
	if !h.e.scrollEvent(ui.ScrollEvent{DY: 40}) {
		t.Fatal("the editor left a mouse wheel notch to the container's glide")
	}
	h.frame()
	if got, want := h.e.scroll.Y(), before+40; got != want {
		t.Fatalf("after one wheel notch scroll = %v, want %v in the same frame", got, want)
	}

	// Up is the same distance, at once.
	if !h.e.scrollEvent(ui.ScrollEvent{DY: -40}) {
		t.Fatal("the editor left the upward notch to the container's glide")
	}
	h.frame()
	if got, want := h.e.scroll.Y(), before; got != want {
		t.Fatalf("after the upward notch scroll = %v, want %v", got, want)
	}

	// A touchpad's move follows the fingers already: the container applies it.
	if h.e.scrollEvent(ui.ScrollEvent{DY: 40, Precise: true}) {
		t.Fatal("a precise touchpad move was taken from the scroll container")
	}
	// Shift turns the wheel sideways, which the container owns.
	if h.e.scrollEvent(ui.ScrollEvent{DY: 40, Mods: ui.Shift}) {
		t.Fatal("a Shift-wheel was taken from the scroll container")
	}
}
