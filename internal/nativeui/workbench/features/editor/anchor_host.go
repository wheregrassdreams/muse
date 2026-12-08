package editor

import "github.com/egoist/mygo/ui"

// RangeRect returns the rect a document range covers in the window this
// frame, from the document's current layout. It is the rect an overlay
// anchored to that range must be placed against, and it is derived again on
// every call: an editor whose page scrolled has no rect to remember.
//
// ok is false when the range has no visible row — scrolled out of the
// viewport, or in a document that is no longer laid out — so an overlay
// dismisses instead of keeping a rect from before the scroll.
func (e *Editor) RangeRect(from, to int) (ui.Rect, bool) {
	r, ok := e.rangeRectDocument(from, to)
	if !ok {
		return ui.Rect{}, false
	}
	// The leaves are laid out in the page's own coordinates; the scroll
	// decides which band of them the reader can see.
	top := e.scroll.Y
	if e.viewH <= 0 || r.Y+r.H <= top || r.Y >= top+e.viewH {
		return ui.Rect{}, false
	}
	return ui.Rect{X: e.elemRect.X + r.X, Y: e.elemRect.Y + r.Y, W: r.W, H: r.H}, true
}

// rangeRectDocument is RangeRect in the page's coordinates, before the scroll.
func (e *Editor) rangeRectDocument(from, to int) (ui.Rect, bool) {
	e.layoutIfNeeded()
	if from > to {
		from, to = to, from
	}
	from = max(from, 0)
	to = min(to, len(e.Source()))
	if from == to {
		return e.caretRect(from)
	}
	var out ui.Rect
	found := false
	for _, u := range e.units() {
		v := u.view
		if v == nil || v.layout == nil || u.end <= from || u.start >= to {
			continue
		}
		rel0, rel1 := max(from, u.start)-u.lineStart, min(to, u.end)-u.lineStart
		for _, p := range v.disp.pieces {
			// Hidden syntax has no visible run of its own: the range's rect is
			// what the reader sees, not the bytes the link is written with.
			if p.kind == pDeco || p.s1 <= rel0 || p.s0 >= rel1 {
				continue
			}
			d0, d1 := p.d0, p.d1
			if p.s0 < rel0 {
				if d, ok := v.disp.srcToDisp(rel0); ok {
					d0 = max(d0, d)
				}
			}
			if p.s1 > rel1 {
				if d, ok := v.disp.srcToDisp(rel1); ok {
					d1 = min(d1, d)
				}
			}
			if d1 <= d0 {
				continue
			}
			for _, r := range v.layout.SelectionRects(ui.TextInputRange{Start: d0, End: d1}) {
				r.X += unitTextX(u, v)
				r.Y += u.y + v.ty
				out, found = unionRect(out, r), true
			}
		}
	}
	if found {
		return out, true
	}
	// A range the layout has no text run for — the inside of an object, say —
	// still has a row: the overlay stands by its caret rather than nowhere.
	return e.caretRect(from)
}

// OffsetAt returns the source offset at an editor-local point, or -1 when the
// point is outside the document: the conversion a host makes once, when it
// opens an overlay, so the overlay can carry a document anchor afterwards.
func (e *Editor) OffsetAt(x, y float32) int {
	if e.viewH <= 0 {
		return -1
	}
	return e.hitTest(x, y)
}
