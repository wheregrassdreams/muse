package dnd

import "github.com/egoist/mygo/ui"

// DragSession is one drag a surface keeps track of between frames: what it
// carries, and whether the press is still going.
//
// A surface that hides the dragged thing — a tab taken out of the strip, a row
// lifted out of a list — has to bring it back when the drag ends, and the
// first version of the strip forgot to. The rule is the same on every surface,
// so it lives here: sources report themselves every frame with Track, the
// surface closes its frame with Settle, and a session nothing reported is over.
// No surface has to remember to clear anything.
//
// One DragSession belongs to one surface and lives where that surface keeps its
// state, so it survives between frames.
type DragSession struct {
	item Item
	live bool
	seen bool
}

// Track keeps s alive for this frame and reports whether el is the source
// dragging it. Call it for every source the surface owns, as it builds them.
func (s *DragSession) Track(el ui.Element, item Item) bool {
	if s == nil {
		return false
	}
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if !el.Dragging() {
		return false
	}
	s.item = item
	s.live = true
	s.seen = true
	return true
}

// TrackLive keeps s alive for this frame and reports whether el is the source
// dragging it, for a surface whose drag carries no Item: the editor moving one
// of its own blocks never leaves that surface, so the session only has to
// know the press is still going.
func (s *DragSession) TrackLive(el ui.Element) bool {
	// TODO(mygo 1.0): Dragging() is gone: use .OnDragging(func(bool) { … })
	if s == nil || !el.Dragging() {
		return false
	}
	s.live = true
	s.seen = true
	return true
}

// Settle closes the frame. A session no source reported has ended — the press
// finished, the drag was let go over nothing, or it was given up — and its item
// is cleared, so the surface lays it out again on the next frame.
func (s *DragSession) Settle() {
	if s == nil {
		return
	}
	if !s.seen {
		s.live = false
		s.item = Item{}
	}
	s.seen = false
}

// Active reports whether a drag is in flight.
func (s *DragSession) Active() bool { return s != nil && s.live }

// Carried is what the drag in flight carries; ok is false when none is. A drag
// tracked with TrackLive carries no Item — there is nothing for a zone to take
// — so it reports none rather than a zero one.
func (s *DragSession) Carried() (Item, bool) {
	if s == nil || !s.live || s.item == (Item{}) {
		return Item{}, false
	}
	return s.item, true
}
