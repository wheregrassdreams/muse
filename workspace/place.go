package workspace

// A place is everything a reader expects to come back to when a note opens
// again: the caret and the selection (anchor and focus), the vertical and
// horizontal scroll, the collapsed folds, and the modal mode. It is stored in
// navigation history and, for restarts, in the per-vault place cache.

// TextRange is a source interval. In a Place.Selection, Start is the
// selection's anchor and End its focus, so a selection that was made
// backwards comes back with the same head at the caret.
type TextRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// BlockScroll is one block's horizontal scroll. Offset is the source offset
// of the block's first line, which survives edits above it better than a leaf
// index; X is the scroll in DIPs inside that block (a table, a code fence, a
// raw slot, a diagram).
type BlockScroll struct {
	Offset int     `json:"offset"`
	X      float32 `json:"x"`
}

// Position is the stored shape of one document's place. Caret is the same
// position as Selection.End for a text selection; it stays a separate field
// because an editor without a selection API still has a caret. Mode is the
// Vim mode ("normal", "insert", "visual"), empty when Vim is not in use.
type Position struct {
	Path       string        `json:"path"`
	Caret      int           `json:"caret,omitempty"`
	Selection  TextRange     `json:"selection"`
	Scroll     float32       `json:"scroll,omitempty"`
	Horizontal []BlockScroll `json:"horizontal,omitempty"`
	Folds      []TextRange   `json:"folds,omitempty"`
	Mode       string        `json:"mode,omitempty"`
}

// Zero reports whether a place is indistinguishable from a freshly opened
// note. Such a place is not worth storing: applying it would only take the
// editor's reveal-on-open away to leave the view where it already is.
func (p Position) Zero() bool {
	return p.Caret == 0 && p.Selection == TextRange{} && p.Scroll == 0 &&
		len(p.Horizontal) == 0 && len(p.Folds) == 0 && p.Mode == ""
}

func (p Position) clone() Position {
	p.Horizontal = append([]BlockScroll(nil), p.Horizontal...)
	p.Folds = append([]TextRange(nil), p.Folds...)
	return p
}
