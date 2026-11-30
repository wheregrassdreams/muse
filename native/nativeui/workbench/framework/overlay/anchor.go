// Package overlay holds the one geometry rule every floating surface shares:
// it is attached to a place in the document, not to a place on the screen.
package overlay

import "github.com/egoist/mygo/ui"

// Anchor is a place in the document, not on the screen. Resolving it every
// frame is what keeps an overlay attached when the page scrolls; a stored
// rect is a bug waiting to be reported.
//
// Note names the document the offsets belong to, so an overlay cannot carry
// an anchor across a note that has since been replaced. From and To are byte
// offsets in that document; From == To is a caret.
type Anchor struct {
	Note     string
	From, To int
}

// Valid reports whether the anchor names a document place at all.
func (a Anchor) Valid() bool {
	return a.Note != "" && a.From >= 0 && a.To >= a.From
}

// Resolver maps an anchor to the rect it covers in the window this frame,
// through the layout of the document that owns it. It reports false when the
// anchor has no current rect: scrolled out of view, or in a document that is
// no longer shown.
type Resolver func(Anchor) (ui.Rect, bool)

// Rect resolves the anchor through the document's current layout. A caller
// that gets false must dismiss its overlay rather than fall back to an older
// rect: the only rect worth drawing is this frame's.
func (a Anchor) Rect(resolve Resolver) (ui.Rect, bool) {
	if !a.Valid() || resolve == nil {
		return ui.Rect{}, false
	}
	return resolve(a)
}
