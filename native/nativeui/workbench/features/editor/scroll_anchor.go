package editor

import (
	"sort"

	"github.com/egoist/mygo/ui"
)

// The page holds the block it is showing under the same pixel when the
// document above it changes size without the reader asking. A picture measured
// for the first time, a block that finally reports its height, a fold — each
// moves everything under it by exactly its height, and without an anchor the
// view moves with it, which reads as the page jumping on its own.
//
// The anchor is a document place, not a leaf pointer: the source offset of
// the first block the viewport shows, and where that block sat on screen.
// A layout may rebuild or prune the leaves (a fold hides a whole section, a
// comment's leaves are rebuilt when the caret enters it), so the place is
// resolved back to whichever visible block now stands at or before it.
// scrollAnchor is the engine's whole state; it lives on the Editor as
// `anchor` and is reached through captureScrollAnchor and settleScrollAnchor
// alone.
type scrollAnchor struct {
	// place is the source offset where the anchored block's first line
	// starts, prefixes included. The block itself may be rebuilt or pruned
	// between the capture and the settle; the offset survives both.
	place int
	// y is where that block sat in the document's content at capture, and
	// screen where that was in the viewport. The anchor's job is to keep
	// screen unchanged when y moves.
	y      float32
	screen float32
	// scroll is the viewport offset at capture. The layout pass never writes
	// it; a difference over a pixel means the reader (or a reveal) moved the
	// viewport, and the anchor must not drag it back.
	scroll float32
	// rev is the document the anchor was taken in. An edit is the reader's
	// own move: the caret reveal and the insert glide answer for it, so the
	// anchor stands aside while the revision differs.
	rev uint64
	// settled records that this anchor has already been compared with a
	// layout. The settle runs once per frame; a second call in the same frame
	// must not compensate twice.
	settled bool
	valid   bool
}

// captureScrollAnchor remembers the first block the viewport shows and where
// it sits, for the next frame to compare against.
func (e *Editor) captureScrollAnchor() {
	if e.viewH <= 0 {
		e.anchor = scrollAnchor{}
		return
	}
	e.anchor = e.anchorAtViewport()
}

// anchorAtViewport takes a fresh anchor at the viewport's first visible
// block. It is the capture, and the settle's answer when the viewport itself
// moved: the reader's place is the authority, so the anchor starts there
// instead of pulling the page back.
func (e *Editor) anchorAtViewport() scrollAnchor {
	span := e.paintVisibleSpan(e.scroll.Y, e.scroll.Y+e.viewH)
	if len(span) == 0 {
		return scrollAnchor{}
	}
	// paintVisibleSpan has just synced the span's y from the virtual layout
	// index, so the first leaf's y is where this frame laid it out, in both
	// whole-document and virtual layouts.
	l := span[0]
	return scrollAnchor{
		place:  l.lineStart,
		y:      l.y,
		screen: l.y - e.scroll.Y,
		scroll: e.scroll.Y,
		rev:    e.Session.Revision(),
		valid:  true,
	}
}

// settleScrollAnchor keeps the anchored block where it was on screen. It runs
// after the layout has measured the new document and before the caret is
// revealed, so a measurement above the view no longer drags the page with it.
func (e *Editor) settleScrollAnchor() {
	a := &e.anchor
	if !a.valid || a.settled {
		return
	}
	a.settled = true
	// An edit, an undo, a document opening: the source place no longer means
	// what it meant, and the reveal already answers for the caret. Stand
	// aside until the next capture.
	if a.rev != e.Session.Revision() || e.viewH <= 0 {
		a.valid = false
		return
	}
	// The viewport moved since the capture. The layout pass itself never
	// writes scroll.Y; the reader's wheel, a reveal, or the toolkit clamping
	// the offset to a shorter document did. The new offset is the truth —
	// re-capture there rather than compensating and fighting the move.
	if delta := float64(e.scroll.Y) - float64(a.scroll); delta > 1 || delta < -1 {
		next := e.anchorAtViewport()
		next.settled = true
		*a = next
		return
	}
	r, place, ok := e.anchorRectAt(a.place)
	if !ok {
		// Nothing visible stands at or before the place: the layout dropped
		// the block and everything before it. Leave the viewport alone; the
		// next capture will anchor what is visible now.
		a.valid = false
		return
	}
	// Put the block back where the capture saw it, then keep the result
	// inside the document. The shift is the block's own movement, applied to
	// the viewport of this moment: a scroll in flight (a reveal's glide) has
	// already moved it, and writing the captured offset back would brake the
	// glide one sub-pixel step at a time. A clamp is a legitimately different
	// screen position, so the anchor records where it actually ended up.
	want := e.scroll.Y + (r.Y - a.y)
	want = min(max(want, 0), max(e.docH-e.viewH, 0))
	if want != e.scroll.Y {
		e.scroll.Y = want
	}
	a.place = place
	a.y = r.Y
	a.scroll = e.scroll.Y
	a.screen = r.Y - e.scroll.Y
}

// anchorRectAt resolves a capture's source place to the rect of the block
// that holds it now. The exact block is preferred; when a layout rebuilt or
// pruned it, the nearest visible block at or before the place stands in for
// it, which keeps the screen position of surviving content rather than
// dropping the anchor.
func (e *Editor) anchorRectAt(place int) (ui.Rect, int, bool) {
	i := anchorIndexAt(e.visibleLeaves, place)
	if i < 0 {
		return ui.Rect{}, 0, false
	}
	l := e.visibleLeaves[i]
	y := l.y
	if e.virtualIndex.Ready(len(e.visibleLeaves)) {
		// A virtual layout's leaf y may be stale: the index carries the
		// measured corrections that moved the blocks below them.
		y = e.virtualY(i)
	}
	return ui.Rect{X: l.x, Y: y, W: l.w, H: l.h}, l.lineStart, true
}

// anchorIndexAt finds the leaf that holds place: the one whose first line
// starts there, else the nearest visible leaf before it. It returns -1 when
// every leaf starts after the place, which is the one case with nothing to
// stand in for it. The leaves are in source order, so the lookup is a binary
// search; the function is pure, and the engine's tests exercise it directly.
func anchorIndexAt(leaves []*leaf, place int) int {
	i := sort.Search(len(leaves), func(i int) bool {
		return leaves[i].lineStart >= place
	})
	if i < len(leaves) && leaves[i].lineStart == place {
		return i
	}
	if i > 0 {
		return i - 1
	}
	return -1
}
