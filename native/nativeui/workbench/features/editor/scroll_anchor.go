package editor

// The page holds the block it is showing under the same pixel when the
// document above it changes size without the reader asking. A picture measured
// for the first time, a block that finally reports its height, a fold — each
// moves everything under it by exactly its height, and without an anchor the
// view moves with it, which reads as the page jumping on its own.
type scrollAnchor struct {
	// rev is the document the anchor was taken in. An edit is the reader's
	// own move: the reveal and the insert glide answer for it, so the anchor
	// stays out of the way while the revision differs.
	rev       uint64
	lineStart int
	y         float32
	valid     bool
}

// captureScrollAnchor remembers the first block the view shows and where it
// sits, for the next frame to compare against.
func (e *Editor) captureScrollAnchor() {
	e.anchor = scrollAnchor{}
	for _, l := range e.visibleLeaves {
		if l.y+l.h <= e.scroll.Y {
			continue
		}
		e.anchor = scrollAnchor{rev: e.Session.Revision(), lineStart: l.lineStart, y: l.y, valid: true}
		return
	}
}

// settleScrollAnchor keeps that block where it was on screen. It runs after
// the layout has measured the new document and before the caret is revealed,
// so a measurement above the view no longer drags the page with it.
func (e *Editor) settleScrollAnchor() {
	a := &e.anchor
	if !a.valid {
		return
	}
	if a.rev != e.Session.Revision() {
		a.valid = false
		return
	}
	l := e.leafAtLineStart(a.lineStart)
	if l == nil {
		a.valid = false
		return
	}
	if delta := l.y - a.y; delta != 0 {
		e.scroll.Y = max(e.scroll.Y+delta, 0)
		a.y = l.y
	}
}
