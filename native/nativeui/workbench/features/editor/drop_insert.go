package editor

import (
	"github.com/egoist/mygo/ui"
)

// CellInsertion reports where a link dropped at point would land: the caret
// offset inside the table cell under it. ok is false when the point is not in
// a cell — a drop there would cut a Markdown unit open rather than insert
// text, so the drop stays illegal.
//
// The cell is a byte range of the document source, so writing inside it is an
// ordinary text edit that the ordinary parse picks up.
func (e *Editor) CellInsertion(point ui.Point) (offset int, ok bool) {
	if e == nil {
		return 0, false
	}
	offset = e.hitTest(point.X, point.Y)
	return offset, e.OffsetInCell(offset)
}

// OffsetInCell reports whether a source offset sits inside a table cell.
func (e *Editor) OffsetInCell(offset int) bool {
	if e == nil {
		return false
	}
	table, row, col, ok := e.tableCellAtSourceOffset(offset)
	if !ok || table == nil || table.tab == nil {
		return false
	}
	if row < 0 || row >= len(table.tab.rows) || col < 0 || col >= len(table.tab.rows[row]) {
		return false
	}
	return true
}

// InsertInline writes text at offset as one undoable edit the document owns,
// and leaves the caret after it. The caller is responsible for text that is
// already valid for where it lands: a drop formats its link for a table cell.
func (e *Editor) InsertInline(offset int, text string) bool {
	if e == nil || text == "" || !e.OffsetInCell(offset) {
		return false
	}
	e.layoutIfNeeded()
	before := e.Source()
	if offset < 0 || offset > len(before) {
		return false
	}
	e.setCaret(offset, false)
	e.begin(stepEdit)
	e.replace(offset, offset, text)
	e.commit(offset+len(text), offset+len(text))
	return e.Source() != before
}
