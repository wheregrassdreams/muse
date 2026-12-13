package dnd

import "github.com/egoist/mygo/ui"

// DragSession is one drag a surface keeps track of between frames: what it
// carries, and whether the press is still going.
//
// A surface that hides the dragged thing — a tab taken out of the strip, a row
// lifted out of a list — has to bring it back when the drag ends, and the
// first version of the strip forgot to. The rule is the same on every surface,
// so it lives here: each source reports its drag start and end through Track,
// the surface closes its frame with Settle, and a session whose source is no
// longer dragging is over. No surface has to remember to clear anything.
//
// One DragSession belongs to one surface and lives where that surface keeps its
// state, so it survives between frames.
type DragSession struct {
	item Item
	live bool
}

// Track follows el, the source of item, and reports whether it is dragging
// now. Call it for every source the surface owns, as it builds them. The
// session is kept alive by the toolkit's drag events rather than by a poll
// in every frame, so a view that runs once still sees the drag start and
// end.
func (s *DragSession) Track(el ui.Element, item Item) bool {
	if s == nil {
		return false
	}
	el.OnDragging(func(on bool) {
		if on {
			s.item = item
			s.live = true
			return
		}
		s.item = Item{}
		s.live = false
	})
	return s.live
}

// TrackLive follows el without an Item, for a surface whose drag carries no
// Item: the editor moving one of its own blocks never leaves that surface, so
// the session only has to know the press is still going.
func (s *DragSession) TrackLive(el ui.Element) bool {
	if s == nil {
		return false
	}
	el.OnDragging(func(on bool) {
		if on {
			s.live = true
			return
		}
		s.item = Item{}
		s.live = false
	})
	return s.live
}

// Settle closes the frame. The session has already ended if its source
// reported the drag over (OnDragging(false)); this only clears a stale item
// left by a session that never started.
func (s *DragSession) Settle() {
	if s == nil {
		return
	}
	if !s.live {
		s.item = Item{}
	}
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
