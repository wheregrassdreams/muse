package editor

import editormodel "github.com/wheregrassdreams/muse-editor/text/session"

// selectionKind names which target owns the current selection. The editor
// keeps the targets themselves in their own state; this value is the one
// read-side projection every caller shares.
type selectionKind uint8

const (
	selectionText selectionKind = iota
	selectionBlockRect
	selectionTable
)

// selectionValue is a selection read once: kind, text metadata, the structure
// that owns it, its source envelope and its ordered ranges. Callers that used
// to re-derive these independently (selection, SelectionRanges, SelectedText,
// Place) consume this value instead.
type selectionValue struct {
	kind      selectionKind
	text      editormodel.Selection
	table     *tableSelection
	block     *blockSelection
	object    *objectSelection
	envelope  Range
	ranges    []Range
	structure bool // a table or block target exists, even if its range failed
}

// currentSelection reads the active selection from Session, table and block
// state. Table projection wins, then a geometric block, then text.
func (e *Editor) currentSelection() selectionValue {
	v := selectionValue{
		kind:      selectionText,
		text:      e.Session.Selection(),
		object:    e.selectedObject,
		structure: e.tableSelection != nil || e.block != nil,
	}
	if s := e.tableSelection; s != nil {
		if a, z, ok := e.tableSelectionSourceRange(e.tableSelectionLeaf(), s); ok {
			v.kind = selectionTable
			v.table = s
			v.envelope = Range{Start: a, End: z}
			if a < z {
				v.ranges = []Range{{Start: a, End: z}}
			}
			return v
		}
	}
	if b := e.block; b != nil {
		v.kind = selectionBlockRect
		v.block = b
		rs := e.blockRanges()
		if len(rs) > 0 {
			v.envelope = Range{Start: rs[0].Start, End: rs[len(rs)-1].End}
			v.ranges = rs
		}
		return v
	}
	a, z := e.textSelectionEnvelope()
	v.envelope = Range{Start: a, End: z}
	if a < z {
		v.ranges = []Range{{Start: a, End: z}}
	}
	return v
}

// textSelectionEnvelope normalizes Session's anchor/head for linewise,
// inclusive and reversed selections.
func (e *Editor) textSelectionEnvelope() (int, int) {
	if e.Session.Selection().Linewise {
		aa, _ := e.sourceLineRange(e.Session.Selection().Anchor)
		ca, cz := e.sourceLineRange(e.Caret())
		if cz < len(e.Source()) {
			cz++
		}
		if aa <= ca {
			return aa, cz
		}
		_, az := e.sourceLineRange(e.Session.Selection().Anchor)
		if az < len(e.Source()) {
			az++
		}
		return ca, az
	}
	if e.Session.Selection().Anchor < e.Caret() {
		if e.Session.Selection().Inclusive {
			return e.Session.Selection().Anchor, e.nextGraphemeBoundary(e.Caret())
		}
		return e.Session.Selection().Anchor, e.Caret()
	}
	if e.Session.Selection().Inclusive {
		return e.Caret(), e.nextGraphemeBoundary(e.Session.Selection().Anchor)
	}
	return e.Caret(), e.Session.Selection().Anchor
}
