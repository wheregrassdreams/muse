package editor

import (
	"github.com/egoist/mygo/ui"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	"github.com/wheregrassdreams/tarn/internal/editor/dragghost"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
	"math"
	"time"
	"unicode/utf8"
)

func (e *Editor) tableRegisterForSelection(t *leaf, s *tableSelection) *tablemodel.Register {
	if t == nil || s == nil || s.lineStart != t.lineStart {
		return nil
	}
	selection := tableSelectionSnapshot(s)
	if selection == nil {
		return nil
	}
	return tableui.RegisterForSelection(documentViewForTable(e, t), *selection)
}

// deleteTableStructure removes a table after a structural delete asked for
// its last remaining axis — the last column or the last row. The table the
// selection described is gone, so the structural selection, the bridge and
// any pending navigation go with it; the host's DeleteTable dispatch does the
// same for the toolbar and context-menu entries.
func (e *Editor) deleteTableStructure(lineStart int) bool {
	result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.DeleteTable, LineStart: lineStart})
	if err != nil || !result.Changed {
		return false
	}
	e.clearTableVirtualEdit()
	e.clearTableSelectionSession()
	e.resetTableNavigation()
	e.vimController().SetLinewise(false)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.Session.UpdateLastHistoryAfter()
	return true
}

// applyTableSelection performs a row or column edit in one undo step. The
// parser remains the authority for whether the result is still a GFM table.
func (e *Editor) applyTableSelection(op editOperator) bool {
	s := e.tableSelection
	t := e.tableSelectionLeaf()
	if s == nil || t == nil {
		return false
	}
	selection := tableSelectionSnapshot(s)
	if selection == nil {
		return false
	}
	plan := tableui.PlanSelectionOperation(*selection, tablemodel.Grid{
		LineStart: t.lineStart, Rows: len(t.tab.rows), Cols: t.tab.cols(),
	}, op.String())
	if plan.ClearCellArea {
		e.setVimTableRegister(e.tableRegisterForSelection(t, s))
		if !e.clearTableCellRegion(t, *selection) {
			return false
		}
		if op == operatorChange {
			e.modalSetMode(helix.ModeInsert)
		} else {
			e.modalSetMode(helix.ModeNormal)
		}
		e.tableSelection = nil
		e.tableBridge = nil
		return true
	}
	if plan.Selection != *selection {
		e.tableSelection = tableSelectionFromSnapshot(&plan.Selection)
		s = e.tableSelection
	}
	reg := e.tableRegisterForSelection(t, s)
	e.setVimTableRegister(reg)
	if op == operatorYank {
		focus := e.selectionFocus()
		ranges := e.SelectionRanges()
		e.Copy()
		e.startVimYankFlash(ranges)
		// A yank doesn't leave a pending structural destination: the source
		// caret is still meaningful and p/P should resolve at its current cell.
		e.clearTableVirtualEdit()
		e.tableSelection = nil
		e.tableHandleDrag = nil
		e.tableBridge = nil
		e.resetTableNavigation()
		e.setSessionSelection(focus, focus)
		e.vimController().SetLinewise(false)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		if op == operatorDelete {
			e.clearTableSelectionSession()
			e.resetTableNavigation()
		}
		e.Session.UpdateLastHistoryAfter()
		return true
	}
	lines := e.tableLines(t)
	if len(lines) < 2 {
		return false
	}
	if s.axis == tableRows || s.axis == tableWhole {
		if s.axis == tableRows && op == operatorDelete && s.firstIndex() == 0 && s.lastIndex() >= len(t.tab.rows)-1 {
			// A selection covering every row is the table: it has no row
			// left to serve as the header, so the delete removes the table
			// structure. This also covers a header-only table, whose only
			// row is row zero.
			return e.deleteTableStructure(s.lineStart)
		}
		first, last := tableSourceLine(s.firstIndex()), tableSourceLine(s.lastIndex())
		if s.axis == tableWhole {
			first, last = 0, len(lines)-1
		}
		if first >= len(lines) || last >= len(lines) {
			return false
		}
		virtualLineStart := t.lineStart
		virtualRow := s.firstIndex()
		keepVirtual := op == operatorDelete && s.axis == tableRows
		if s.axis == tableWhole {
			e.clearTableVirtualEdit()
		}
		result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.DeleteRows, LineStart: s.lineStart, First: s.firstIndex(), Last: s.lastIndex(), Whole: s.axis == tableWhole, Change: op == operatorChange})
		if err != nil || !result.Changed {
			return false
		}
		if keepVirtual {
			var updated *leaf
			for _, candidate := range e.leaves {
				if candidate.kind == kTable && candidate.tab != nil && candidate.lineStart == virtualLineStart {
					updated = candidate
					break
				}
			}
			if updated != nil && len(updated.tab.rows) > 0 {
				virtualRow = max(0, min(virtualRow, len(updated.tab.rows)-1))
				e.enterTableVirtualEdit(updated, virtualRow, 0, tableVirtualLeading, tableRows, true)
			} else {
				e.clearTableVirtualEdit()
			}
		}
		if op == operatorChange {
			e.modalSetMode(helix.ModeInsert)
		}
		e.vimController().SetLinewise(false)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		if op == operatorDelete {
			e.clearTableSelectionSession()
			e.resetTableNavigation()
		}
		e.Session.UpdateLastHistoryAfter()
		return true
	}
	if s.axis == tableColumns {
		if op == operatorDelete && s.firstIndex() == 0 && s.lastIndex() >= t.tab.cols()-1 {
			// A selection covering every column is the table: a table
			// cannot have zero columns, so the delete removes the table
			// structure rather than asking the column controller for a
			// zero-column table. This is also the lone column's delete.
			return e.deleteTableStructure(s.lineStart)
		}
		virtualLineStart := t.lineStart
		virtualRow := max(0, min(s.activeRow, len(t.tab.rows)-1))
		virtualCol := s.firstIndex()
		keepVirtual := op == operatorDelete
		result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.DeleteColumns, LineStart: s.lineStart, First: s.firstIndex(), Last: s.lastIndex(), Change: op == operatorChange})
		if err != nil || !result.Changed {
			return false
		}
		if keepVirtual {
			var updated *leaf
			for _, candidate := range e.leaves {
				if candidate.kind == kTable && candidate.tab != nil && candidate.lineStart == virtualLineStart {
					updated = candidate
					break
				}
			}
			if updated != nil && updated.tab.cols() > 0 && len(updated.tab.rows) > 0 {
				virtualRow = max(0, min(virtualRow, len(updated.tab.rows)-1))
				virtualCol = max(0, min(virtualCol, updated.tab.cols()-1))
				e.enterTableVirtualEdit(updated, virtualRow, virtualCol, tableVirtualLeading, tableColumns, true)
			} else {
				e.clearTableVirtualEdit()
			}
		}
		if op == operatorChange {
			e.modalSetMode(helix.ModeInsert)
			e.modal.blockInsert = &tableBlockInsert{lineStart: s.lineStart, firstCol: s.firstIndex()}
		}
		e.vimController().SetLinewise(false)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		return true
	}
	return false
}

func (e *Editor) typeTableColumnSelection(text string) bool {
	s := e.tableSelection
	t := e.tableSelectionLeaf()
	if s == nil || s.axis != tableColumns || t == nil {
		return false
	}
	result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.TypeColumnSelection, LineStart: s.lineStart, First: s.firstIndex(), Last: s.lastIndex(), Text: text})
	if err != nil || !result.Changed {
		return false
	}
	e.modalSetMode(helix.ModeInsert)
	e.modal.blockInsert = &tableBlockInsert{lineStart: s.lineStart, firstCol: s.firstIndex(), text: text}
	return true
}

func (e *Editor) typeTableBlock(text string) bool {
	b := e.modal.blockInsert
	if b == nil {
		return false
	}
	result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.TypeBlock, LineStart: b.lineStart, Focus: tablemodel.Cell{Col: b.firstCol}, Text: text})
	if err != nil || !result.Changed {
		e.modal.blockInsert = nil
		return false
	}
	b.text += text
	return true
}

func (e *Editor) backspaceTableBlock() bool {
	b := e.modal.blockInsert
	if b == nil || b.text == "" {
		return b != nil
	}
	_, n := utf8.DecodeLastRuneInString(b.text)
	remove := b.text[len(b.text)-n:]
	result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.BackspaceBlock, LineStart: b.lineStart, Focus: tablemodel.Cell{Col: b.firstCol}, Text: remove})
	if err != nil || !result.Changed {
		e.modal.blockInsert = nil
		return false
	}
	b.text = b.text[:len(b.text)-n]
	return true
}

func (e *Editor) pasteTableRegister(before bool) bool {
	r := e.modal.registerTable
	if r == nil || len(r.Rows()) == 0 {
		return false
	}
	if s := e.tableSelection; s != nil && s.cellRegion {
		if t := e.tableSelectionLeaf(); t != nil {
			region, ok := e.tableSelectionCellRegion(s)
			matrix := &tableCellMatrix{Cells: r.RowsWithHeader(), Alignments: r.Alignments()}
			if ok && e.replaceTableCellRegion(t, region, matrix) {
				e.tableSelection = nil
				e.tableBridge = nil
				e.tableDocumentRegion = nil
				e.Session.UpdateLastHistoryAfter()
				return true
			}
		}
	}
	// A structural delete/yank leaves its target as row/column coordinates.
	// Resolve that semantic position first: the text caret may be on a pipe or
	// separator where unitAt has no cell to return.
	var t *leaf
	row, col := -1, -1
	virtualLineStart := -1
	if r.Region() && r.Axis() == tableCells {
		t, row, col, _ = e.tableRegionAtCaret()
	}
	if t != nil {
		// Region registers use the focused cell as their semantic origin.
	} else if virtualTable, position, ok := e.resolveTableVirtualEdit(); ok {
		t, row, col = virtualTable, position.Cell.Row, position.Cell.Col
		virtualLineStart = position.LineStart
	} else {
		e.clearTableVirtualEdit()
		u := e.unitAt(e.Caret())
		if u != nil {
			t = e.tableOf(u)
			if t != nil {
				_, row, col = cellAt(t, e.Caret())
			}
		}
		if t == nil {
			if edge, after := e.tableAtEdge(e.Caret()); edge != nil {
				t = edge
				row, col = 0, 0
				if after && len(t.tab.rows) > 0 {
					row = len(t.tab.rows) - 1
					col = max(0, len(t.tab.rows[row])-1)
				}
			}
		}
		if t == nil {
			for _, candidate := range e.leaves {
				if candidate.kind != kTable || candidate.tab == nil || e.Caret() < candidate.lineStart || e.Caret() > blockEnd(e.Source(), candidate) {
					continue
				}
				t = candidate
				row, col, _ = e.tablePositionAtSource(t, e.Caret())
				break
			}
		} else if row < 0 || col < 0 {
			row, col, _ = e.tablePositionAtSource(t, e.Caret())
		}
	}
	if t != nil && virtualLineStart < 0 {
		virtualLineStart = t.lineStart
	}
	if t == nil || t.tab == nil || r.Whole() {
		value := r.Markdown()
		if value == "" {
			return false
		}
		at, end := e.modalLine(e.selectionFocus())
		if !before {
			at = end
		}
		if t != nil {
			at = t.lineStart
			if !before {
				at = blockEnd(e.Source(), t)
			}
		}
		result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.PasteBlock, First: at, Text: value})
		if err != nil || !result.Changed {
			return false
		}
		e.clearTableVirtualEdit()
		return true
	}
	lines := e.tableLines(t)
	if len(lines) < 2 || row < 0 || col < 0 {
		return false
	}
	if r.Region() && r.Axis() == tableCells {
		startCol := col
		if !before {
			startCol++
		}
		region := tablemodel.Selection{
			LineStart: t.lineStart, Anchor: tablemodel.Cell{Row: row, Col: startCol},
			Focus: tablemodel.Cell{Row: row, Col: startCol}, CellRegion: true,
		}
		if e.replaceTableCellRegion(t, region, &tableCellMatrix{Cells: r.Rows(), Alignments: r.Alignments()}) {
			e.clearTableVirtualEdit()
			return true
		}
		return false
	}
	if r.Axis() == tableRows {
		result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.PasteRows, LineStart: t.lineStart, First: row, Before: before, Matrix: tablemodel.Matrix{Cells: r.Rows()}})
		if err != nil || !result.Changed {
			return false
		}
		insertedRow := result.Insertion
		var updated *leaf
		for _, candidate := range e.leaves {
			if candidate.kind == kTable && candidate.tab != nil && candidate.lineStart == t.lineStart {
				updated = candidate
				break
			}
		}
		if updated != nil && len(updated.tab.rows) > 0 {
			insertedRow = max(0, min(insertedRow, len(updated.tab.rows)-1))
			e.enterTableVirtualEdit(updated, insertedRow, 0, tableVirtualLeading, tableRows, false)
		} else {
			e.clearTableVirtualEdit()
		}
		e.clearTableSelectionSession()
		e.Session.UpdateLastHistoryAfter()
		return true
	}
	if r.Axis() == tableColumns {
		virtualRow := row
		col = max(0, min(col, t.tab.cols()-1))
		if !before {
			col++
		}
		matrix := r.Matrix()
		result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.PasteColumns, LineStart: virtualLineStart, First: virtualRow, Focus: tablemodel.Cell{Col: col}, Matrix: matrix})
		if err != nil || !result.Changed {
			return false
		}
		var updated *leaf
		for _, candidate := range e.leaves {
			if candidate.kind == kTable && candidate.tab != nil && candidate.lineStart == virtualLineStart {
				updated = candidate
				break
			}
		}
		if updated != nil && len(updated.tab.rows) > 0 {
			virtualRow = max(0, min(virtualRow, len(updated.tab.rows)-1))
			insertedCol := max(0, min(col, updated.tab.cols()-1))
			if insertedCol < len(updated.tab.rows[virtualRow]) {
				e.enterTableVirtualEdit(updated, virtualRow, insertedCol, tableVirtualLeading, tableColumns, false)
			} else {
				e.clearTableVirtualEdit()
			}
		} else {
			e.clearTableVirtualEdit()
		}
		e.clearTableSelectionSession()
		e.Session.UpdateLastHistoryAfter()
		return true
	}
	return false
}

// Handle dragging owns reordering only. Text dragging and keyboard structure
// extension keep their existing selection paths and never create this state.
type tableHandleDrag struct {
	lineStart, first, last, index, gap int
	axis                               tableAxis
	startX, startY, position           float32
	moving                             bool
	ghost                              *dragghost.Carried
	revision                           uint64
}

func (e *Editor) beginTableHandleDrag(t *leaf, axis tableAxis, index int, shift bool, x, y float32) {
	if t == nil || t.tab == nil || t.geom == nil {
		return
	}
	s := e.tableSelection
	if shift && s != nil && s.lineStart == t.lineStart && s.axis == axis {
		e.selectTableAxis(t, axis, s.anchorIndex(), index, false)
	} else if s == nil || s.lineStart != t.lineStart || s.axis != axis || index < s.firstIndex() || index > s.lastIndex() {
		e.selectTableAxis(t, axis, index, index, false)
	}
	s = e.tableSelection
	if s == nil {
		return
	}
	e.setSessionSelectionMode(false, false)
	e.vimController().SetLinewise(false)
	position := y
	if axis == tableColumns {
		position = x
	}
	e.tableHandleDrag = &tableHandleDrag{lineStart: t.lineStart, first: s.firstIndex(), last: s.lastIndex(), index: index, axis: axis, gap: index, startX: x, startY: y, position: position, revision: e.Session.Revision()}
	e.wantReveal = false
	e.invalidate()
}

func (e *Editor) updateTableHandleDrag(x, y float32) {
	d := e.tableHandleDrag
	if d == nil {
		return
	}
	t := e.tableSelectionLeaf()
	if t == nil || t.geom == nil || t.lineStart != d.lineStart || e.Session.Revision() != d.revision {
		e.tableHandleDrag = nil
		return
	}
	if math.Abs(float64(x-d.startX))+math.Abs(float64(y-d.startY)) >= 4 {
		d.moving = true
	}
	edges, p := t.geom.rowY, y-t.y
	if d.axis == tableColumns {
		edges, p = t.geom.colX, x-tableContentX(t)
		d.position = max(t.x, min(x, t.x+tableViewportWidth(t)))
	} else {
		d.position = max(t.y, min(y, t.y+t.h))
	}
	d.gap = len(edges) - 1
	for i := 0; i+1 < len(edges); i++ {
		if p < (edges[i]+edges[i+1])/2 {
			d.gap = i
			break
		}
	}
	e.invalidate()
}

func (e *Editor) finishTableHandleDrag(canceled bool) {
	d := e.tableHandleDrag
	e.tableHandleDrag = nil
	// The drop moves the bands under the handles; a phase kept from before it
	// would light a strip that has just become another column or row. The
	// handle the pointer is left on is already out, so it is marked settled:
	// it appears where it was, without growing again after the drop.
	e.clearTableHandlePhases()
	e.tableHandleSettleAt = time.Now()
	if d != nil && !canceled && d.moving && d.revision == e.Session.Revision() {
		e.reorderTable(d.lineStart, d.axis, d.first, d.last, d.gap)
	}
	e.invalidate()
}

func (e *Editor) reorderTable(lineStart int, axis tableAxis, first, last, gap int) bool {
	e.layoutIfNeeded()
	t := e.tableByLineStart(lineStart)
	if t == nil || axis != tableRows && axis != tableColumns {
		return false
	}
	horizontal := t.horizontal.Offset
	anchor, active, activeRow, right := first, last, 0, true
	if s := e.tableSelection; s != nil && s.lineStart == lineStart && s.axis == axis {
		anchor, active, activeRow, right = s.anchorIndex(), s.activeIndex(), s.activeRow, s.right
	}
	modelAxis := tablemodel.Rows
	if axis == tableColumns {
		modelAxis = tablemodel.Columns
	}
	var at int
	didChange := false
	e.actCaretStill(func() {
		kind := tableui.ReorderRows
		if modelAxis == tablemodel.Columns {
			kind = tableui.ReorderColumns
		}
		result, err := e.tableUI().Dispatch(tableui.Action{Kind: kind, LineStart: lineStart, Axis: modelAxis, First: first, Last: last, Gap: gap})
		if err != nil || !result.Changed {
			return
		}
		didChange = true
		at = result.Insertion
		e.layoutIfNeeded()
		updated := e.tableByLineStart(lineStart)
		if updated == nil {
			return
		}
		e.selectTableAxis(updated, axis, at, at+last-first, false)
		s := e.tableSelection
		nextAnchor := at + max(0, min(anchor-first, last-first))
		nextActive := at + max(0, min(active-first, last-first))
		if axis == tableRows {
			s.anchorRow, s.focusRow = nextAnchor, nextActive
			s.activeRow = nextActive
		} else {
			s.anchorCol, s.focusCol = nextAnchor, nextActive
			s.activeRow = activeRow
		}
		s.right = right
		e.Session.UpdateLastHistoryAfter()
	})
	if !didChange {
		return false
	}
	e.preserveTableHorizontal(lineStart, horizontal)
	return true
}

// Source edits rebuild table leaves. Keep the user's displayed horizontal
// viewport across a control action, clamped if the new table is narrower.
func (e *Editor) preserveTableHorizontal(lineStart int, offset float32) {
	e.layoutIfNeeded()
	for _, l := range e.leaves {
		if l.kind == kTable && l.lineStart == lineStart {
			e.setBlockHorizontal(l, offset)
			e.layoutIfNeeded()
			return
		}
	}
}

// tableBandArea is the rows or columns a drag carries, in document
// coordinates: the band's own box, from the table's first column to its last
// visible one.
func (e *Editor) tableBandArea(drag *tableHandleDrag) (ui.Rect, bool) {
	leaf := e.tableByLineStart(drag.lineStart)
	if leaf == nil || leaf.geom == nil || drag.first < 0 || drag.last < drag.first {
		return ui.Rect{}, false
	}
	switch drag.axis {
	case tablemodel.Rows:
		if drag.last+1 >= len(leaf.geom.rowY) {
			return ui.Rect{}, false
		}
		y0 := leaf.y + leaf.geom.rowY[drag.first]
		y1 := leaf.y + leaf.geom.rowY[drag.last+1]
		return ui.Rect{X: leaf.x, Y: y0, W: tableViewportWidth(leaf), H: y1 - y0}, true
	case tablemodel.Columns:
		if drag.last+1 >= len(leaf.geom.colX) {
			return ui.Rect{}, false
		}
		x0 := leaf.x + leaf.geom.colX[drag.first] - leaf.horizontal.Offset
		x1 := leaf.x + leaf.geom.colX[drag.last+1] - leaf.horizontal.Offset
		return ui.Rect{X: x0, Y: leaf.y, W: x1 - x0, H: leaf.h}, true
	}
	return ui.Rect{}, false
}

// tableGhostSnapshot takes the carried band into a bitmap, once for the drag:
// the frame this paint pass built holds exactly what the band paints, so the
// ghost is a copy of it rather than a second drawing of its source. The drag's
// own chrome and the landing bar are not in it, because the pass adds them
// after this point. The band rides the same raster factory as a block's ghost,
// so the bitmap never inherits the table slot's clip.
func (e *Editor) tableGhostSnapshot(p *ui.Painter, ox, oy float32) {
	drag := e.tableHandleDrag
	if drag == nil || drag.ghost != nil {
		return
	}
	band, ok := e.tableBandArea(drag)
	if !ok || band.W <= 0 || band.H <= 0 {
		return
	}
	// The frame is in the painter's coordinates; the band is in the
	// document's, so the page's origin moves with it.
	area := band
	area.X, area.Y = ox+band.X, oy+band.Y
	s := &e.renderScratch
	frame := render.Frame{
		Revision: e.Session.Revision(),
		Style:    e.renderStyle(),
		Behind:   s.behind,
		Blocks:   s.blocks,
		InFront:  s.inFront,
	}
	drag.ghost = &dragghost.Carried{
		Box:    band,
		Raster: dragghost.Snap(p, frame, s.resources.ports(), area, band.W, band.H),
	}
}

type tableCellMatrix = tablemodel.Matrix

// tableRegionBounds projects the canonical cell endpoints into a rectangle
// for leaf geometry and selection painting. Selection semantics remain owned
// by editor/blocks/table.
func tableRegionBounds(selection tablemodel.Selection) (top, left, bottom, right int) {
	return selection.Bounds()
}

func tableAlignmentsFromParser(values []syntax.IncrementalAlign) []tablemodel.Alignment {
	result := make([]tablemodel.Alignment, len(values))
	for i, value := range values {
		result[i] = tablemodel.Alignment(value)
	}
	return result
}

func parserAlignmentsFromTable(values []tablemodel.Alignment) []syntax.IncrementalAlign {
	result := make([]syntax.IncrementalAlign, len(values))
	for i, value := range values {
		result[i] = syntax.IncrementalAlign(value)
	}
	return result
}

func (e *Editor) tableCellMatrix(t *leaf, selection tablemodel.Selection) *tableCellMatrix {
	if t == nil || t.tab == nil || t.lineStart != selection.LineStart {
		return nil
	}
	grid := tablemodel.Grid{LineStart: t.lineStart, Rows: len(t.tab.rows), Cols: t.tab.cols()}
	selection, ok := selection.Clamp(grid)
	if !ok {
		return nil
	}
	view := documentViewForTable(e, t)
	matrix, ok := tablemodel.CopyRegion(view, selection)
	if !ok {
		return nil
	}
	_, left, _, right := tableRegionBounds(selection)
	matrix.Alignments = make([]tablemodel.Alignment, right-left+1)
	for col := left; col <= right; col++ {
		matrix.Alignments[col-left] = tablemodel.Alignment(alignAt(t.tab.align, col))
	}
	return &matrix
}

func (e *Editor) clearTableCellRegion(t *leaf, selection tablemodel.Selection) bool {
	if t == nil || t.tab == nil || t.lineStart != selection.LineStart {
		return false
	}
	result, err := e.tableUI().Dispatch(tableui.Action{
		Kind: tableui.ClearRegion, LineStart: selection.LineStart, Selection: &selection,
	})
	return err == nil && result.Changed
}

func (e *Editor) replaceTableCellRegion(t *leaf, selection tablemodel.Selection, matrix *tableCellMatrix) bool {
	if t == nil || t.tab == nil || matrix == nil || t.lineStart != selection.LineStart {
		return false
	}
	result, err := e.tableUI().Dispatch(tableui.Action{
		Kind: tableui.ReplaceRegion, LineStart: selection.LineStart, Selection: &selection, Matrix: *matrix,
	})
	return err == nil && result.Changed
}

func (e *Editor) tableRegionAtCaret() (*leaf, int, int, bool) {
	return e.tableCellAtSourceOffset(e.Caret())
}

func (e *Editor) tableCellAtSourceOffset(off int) (*leaf, int, int, bool) {
	for _, t := range e.leaves {
		if t.kind != kTable || t.tab == nil || off < t.lineStart || off > blockEnd(e.Source(), t) {
			continue
		}
		row, col, ok := e.tablePositionAtSource(t, off)
		return t, row, col, ok
	}
	return nil, 0, 0, false
}

func (e *Editor) promoteVisualTextToCellRegion() bool {
	if !e.vimController().View().VimTextVisualActive ||
		e.tableSelection != nil && e.tableSelection.cellRegion ||
		e.tableBridge != nil || e.vimController().Mode() != helix.ModeVisual ||
		e.vimController().View().Linewise || e.Keymap() != "vim" {
		return false
	}
	selection := e.Session.Selection()
	anchor, focus := selection.Anchor, e.Caret()
	anchorTable, anchorRow, anchorCol, anchorOK := e.tableCellAtSourceOffset(anchor)
	focusTable, focusRow, focusCol, focusOK := e.tableCellAtSourceOffset(focus)
	if !anchorOK || !focusOK || anchorTable.lineStart != focusTable.lineStart || anchorRow == focusRow && anchorCol == focusCol {
		return false
	}
	if !e.selectTableCellRegion(anchorTable, anchorRow, anchorCol, focusRow, focusCol) {
		return false
	}
	// SelectCell records SelectionOriginVisualText from the active Vim mode;
	// the typed table selection carries that provenance after the bridge ends.
	e.vimController().SetTextVisualActive(false)
	return true
}

type selectionPart struct {
	source    editormodel.TextRange
	structure *tableSelection
}

func cloneTableSelection(s *tableSelection) *tableSelection {
	if s == nil {
		return nil
	}
	copy := *s
	return &copy
}

func (e *Editor) tableStructureInRange(t *leaf, a, z int) *tableSelection {
	if t == nil || t.tab == nil {
		return nil
	}
	projected, ok := tablemodel.SelectionForTextRange(documentViewForTable(e, t), editormodel.Selection{Anchor: a, Head: z})
	if !ok {
		return nil
	}
	return tableSelectionFromSnapshot(projected)
}

func (e *Editor) tableStructureSelection(t *leaf) *tableSelection {
	if t == nil || t.tab == nil {
		return nil
	}
	selection := e.Session.Selection()
	selection.Head = e.Caret()
	s, ok := tablemodel.EffectiveSelection(
		documentViewForTable(e, t), selection,
		tableSelectionSnapshot(e.tableSelection),
		tableSelectionSnapshot(e.tableDocumentRegion),
		e.block != nil,
	)
	if !ok {
		return nil
	}
	return tableSelectionFromSnapshot(s)
}

func (e *Editor) textSelectionForUnit(u *leaf) (int, int) {
	if e.block != nil || u != nil && u.table != nil && e.tableStructureSelection(u.table) != nil {
		return 0, 0
	}
	return e.textSelectionRange()
}

// selectionParts projects a document selection into ordered source ranges and
// structural table regions. This adapter translates between editor parser
// leaves and the table domain model.
func (e *Editor) selectionParts() []selectionPart {
	e.sync()
	start, end := e.selection()
	if start == end {
		return nil
	}
	parts := make([]selectionPart, 0, len(e.leaves))
	startOffset := start
	for _, l := range e.leaves {
		if l.kind != kTable || l.tab == nil {
			continue
		}
		structure := e.tableStructureSelection(l)
		if structure == nil {
			continue
		}
		lo, hi := l.lineStart, blockEnd(e.Source(), l)
		if startOffset < lo {
			parts = append(parts, selectionPart{source: editormodel.TextRange{Start: startOffset, End: lo}})
		}
		parts = append(parts, selectionPart{source: editormodel.TextRange{Start: lo, End: hi}, structure: structure})
		startOffset = hi
	}
	if startOffset < end {
		parts = append(parts, selectionPart{source: editormodel.TextRange{Start: startOffset, End: end}})
	}
	return parts
}

// TableSnapshot is a detached, read-only copy of one Markdown table for a
// full-window preview. It owns strings only: no parser leaf, no source range,
// no selection, so the preview may outlive the edit that produced it.
//
// HeaderRows counts the source rows that belong to the table header. A GFM
// table always has exactly one (the alignment delimiter line is not a row),
// and zero is left for a host that builds a snapshot without one.
type TableSnapshot struct {
	Cells      [][]string
	Alignments []tablemodel.Alignment
	HeaderRows int
}

// Rows returns the snapshot's row count.
func (s TableSnapshot) Rows() int { return len(s.Cells) }

// Columns returns the widest row's cell count. Ragged source rows are padded
// to it with empty cells when the snapshot is taken.
func (s TableSnapshot) Columns() int {
	cols := 0
	for _, row := range s.Cells {
		cols = max(cols, len(row))
	}
	return cols
}

// previewTableSnapshot copies the whole table at lineStart for the preview. The
// caret plays no part: the snapshot covers every row including the header,
// and a table whose source is showing snapshots the same cells.
func (e *Editor) previewTableSnapshot(lineStart int) (TableSnapshot, bool) {
	if e == nil {
		return TableSnapshot{}, false
	}
	view, ok := (editorTableHost{editor: e}).TableView(lineStart)
	if !ok || len(view.Rows) == 0 {
		return TableSnapshot{}, false
	}
	cols := 0
	for _, row := range view.Rows {
		cols = max(cols, len(row))
	}
	if cols == 0 {
		return TableSnapshot{}, false
	}
	grid := tablemodel.Grid{LineStart: view.LineStart, Rows: len(view.Rows), Cols: cols}
	region := grid.Region(
		tablemodel.Cell{Row: 0, Col: 0},
		tablemodel.Cell{Row: len(view.Rows) - 1, Col: cols - 1},
		true,
	)
	if region == nil {
		return TableSnapshot{}, false
	}
	matrix, ok := tablemodel.CopyRegion(view, *region)
	if !ok {
		return TableSnapshot{}, false
	}
	// CopyRegion already allocates detached cells; copying the slices here
	// keeps the snapshot independent of its own caller as well.
	cells := make([][]string, len(matrix.Cells))
	for i, row := range matrix.Cells {
		cells[i] = append([]string(nil), row...)
	}
	return TableSnapshot{
		Cells:      cells,
		Alignments: append([]tablemodel.Alignment(nil), matrix.Alignments...),
		HeaderRows: 1,
	}, true
}

// previewTable hands a detached whole-table snapshot to the host's preview
// surface. It reports false when the host has no preview or lineStart is not
// a table.
func (e *Editor) previewTable(lineStart int) bool {
	if e == nil || e.opts.OnTablePreview == nil {
		return false
	}
	snapshot, ok := e.previewTableSnapshot(lineStart)
	if !ok {
		return false
	}
	e.opts.OnTablePreview(snapshot)
	return true
}
