package editor

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
	"github.com/wheregrassdreams/tarn/i18n"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	"github.com/wheregrassdreams/tarn/internal/editor/floattoolbar"
)

// editorTableHost adapts the editor's private parser/history state to the
// table subsystem's small source-view and transaction contract.
type editorTableHost struct{ editor *Editor }

func (h editorTableHost) TableView(lineStart int) (tablemodel.DocumentView, bool) {
	e := h.editor
	e.sync()
	t := e.tableByLineStart(lineStart)
	if t == nil {
		return tablemodel.DocumentView{}, false
	}
	return documentViewForTable(e, t), true
}

func (h editorTableHost) TextSelection() editormodel.Selection {
	return h.editor.Session.Selection()
}

func (h editorTableHost) DocumentSource() string { return h.editor.Source() }

func (h editorTableHost) Apply(transaction editormodel.Transaction) error {
	_, err := h.editor.Session.ApplyTransactionWithOptions(transaction, editormodel.TransactionOptions{
		Group:          editormodel.HistoryGroupExplicit,
		BeforeMetadata: h.editor.Session.CaptureHistory(),
	})
	// A table's structural edit is an edit like any other: the caret is
	// solid from here even when the transaction leaves its offset alone.
	if err == nil {
		h.editor.restartCaretStill(h.editor.vimClock())
	}
	return err
}

type editorTableEdgeHost struct {
	editorTableHost
	extendFinalLine bool
}

func (h editorTableEdgeHost) Apply(transaction editormodel.Transaction) error {
	transaction.After = transaction.MapSelection(transaction.Before)
	return h.editorTableHost.Apply(transaction)
}

func (h editorTableEdgeHost) addColumnRight(lineStart int) (bool, error) {
	e := h.editor
	t := e.tableByLineStart(lineStart)
	if t == nil {
		return false, nil
	}
	lines := e.tableLines(t)
	if len(lines) < 2 {
		return false, nil
	}
	tx := editormodel.Transaction{Before: e.Session.Selection()}
	for row, line := range lines {
		pipes := splitRow(e.Source(), line)
		if len(pipes) == 0 {
			continue
		}
		text := "   |"
		if row == 1 {
			text = " --- |"
		}
		at := line[1]
		if strings.TrimSpace(e.Source()[pipes[len(pipes)-1]+1:at]) != "" {
			text = " |" + text
		}
		tx.Edits = append(tx.Edits, editormodel.TextEdit{
			Range: editormodel.TextRange{Start: at, End: at}, Text: text,
		})
	}
	if len(tx.Edits) == 0 {
		return false, nil
	}
	tx.After = tx.MapSelection(tx.Before)
	if err := h.Apply(tx); err != nil {
		return false, err
	}
	return true, nil
}

func (h editorTableEdgeHost) TableView(lineStart int) (tablemodel.DocumentView, bool) {
	view, ok := h.editorTableHost.TableView(lineStart)
	if !ok || len(view.Lines) == 0 {
		return view, ok
	}
	if !h.extendFinalLine {
		return view, true
	}
	// The view is cached on the leaf; extend a copy so one edge host cannot
	// change the projection another caller reads.
	view.Lines = append([]tablemodel.LineView(nil), view.Lines...)
	last := &view.Lines[len(view.Lines)-1].Range
	if last.End < len(view.Source) && view.Source[last.End] == '\n' {
		last.End++
	} else if last.End+1 < len(view.Source) && view.Source[last.End] == '\r' && view.Source[last.End+1] == '\n' {
		last.End += 2
	}
	return view, true
}

func documentViewForTable(e *Editor, t *leaf) tablemodel.DocumentView {
	if t.tab.view != nil {
		return *t.tab.view
	}
	view := tablemodel.DocumentView{
		LineStart:  t.lineStart,
		End:        blockEnd(e.Source(), t),
		Source:     e.Source(),
		Prefix:     e.Source()[t.lineStart:t.start],
		Rows:       make([][]editormodel.TextRange, len(t.tab.rows)),
		Lines:      make([]tablemodel.LineView, 0),
		Alignments: make([]tablemodel.Alignment, len(t.tab.align)),
	}
	view.ContinuationPrefix = blankMarkers(view.Prefix)
	for col, alignment := range t.tab.align {
		view.Alignments[col] = tablemodel.Alignment(alignment)
	}
	for _, line := range e.tableLines(t) {
		view.Lines = append(view.Lines, tablemodel.LineView{
			Range: editormodel.TextRange{Start: line[0], End: line[1]},
			Pipes: splitRow(e.Source(), line),
		})
	}
	for row, cells := range t.tab.rows {
		view.Rows[row] = make([]editormodel.TextRange, len(cells))
		for col, cell := range cells {
			view.Rows[row][col] = editormodel.TextRange{Start: cell.start, End: cell.end}
		}
	}
	t.tab.view = &view
	return view
}

// tablePlanHost captures a table transaction instead of applying it. Mixed
// document selections need the controller's structural planning, but all parts
// must land in one editor transaction and one undo step.
type tablePlanHost struct {
	view      tablemodel.DocumentView
	selection editormodel.Selection
	applied   editormodel.Transaction
	ok        bool
}

func (h *tablePlanHost) TableView(int) (tablemodel.DocumentView, bool) {
	return h.view, true
}
func (h *tablePlanHost) DocumentSource() string { return h.view.Source }
func (h *tablePlanHost) TextSelection() editormodel.Selection {
	return h.selection
}
func (h *tablePlanHost) Apply(tx editormodel.Transaction) error {
	h.applied, h.ok = tx, true
	return nil
}

// editorTableUIHost is the narrow presentation port implemented by the
// editor composition layer. It exposes value snapshots and typed table
// actions, never the Editor or its parser leaves, to the table UI package.
type editorTableUIHost struct{ editor *Editor }

func (h editorTableUIHost) Frame() tableui.Frame {
	e := h.editor
	e.sync()
	frame := tableui.Frame{ScrollY: e.scroll.Y, ScopeID: e.uiScopeID}
	if drag := e.tableHandleDrag; drag != nil {
		frame.Drag = &tableui.DragPreview{
			LineStart: drag.lineStart, Axis: drag.axis, First: drag.first, Last: drag.last,
			Index: drag.index, Gap: drag.gap, Position: drag.position, Moving: drag.moving,
			StartX: drag.startX, StartY: drag.startY,
		}
		if drag.ghost != nil {
			frame.Drag.DragImage, frame.Drag.DragW, frame.Drag.DragH = drag.ghost.Raster, drag.ghost.Box.W, drag.ghost.Box.H
		}
	}
	for _, leaf := range e.paintVisibleSpan(e.scroll.Y-32, e.scroll.Y+e.viewH+32) {
		if leaf.kind != kTable || leaf.tab == nil || leaf.geom == nil || e.foldHidden(leaf) {
			continue
		}
		frame.Tables = append(frame.Tables, tableui.Table{
			LineStart:        leaf.lineStart,
			Bounds:           tableui.Rect{X: leaf.x, Y: leaf.y, W: leaf.geom.w, H: leaf.h},
			Viewport:         tableui.Rect{X: leaf.x, Y: leaf.y, W: tableViewportWidth(leaf), H: leaf.h},
			Columns:          append([]float32(nil), leaf.geom.colX...),
			Rows:             append([]float32(nil), leaf.geom.rowY...),
			CellCounts:       tableCellCounts(leaf.tab.rows),
			HorizontalOffset: leaf.horizontal.Offset,
			Alignments:       tableAlignmentsFromParser(leaf.tab.align),
		})
		// The toolbar reads the selection with the same pass that lays the
		// tables out: one snapshot, canonical cell endpoints included, and
		// only for a row or column selection — a cell rectangle is not a
		// row or a column, and the toolbar is not its affordance. With no
		// table region alive the projection has nothing to say, and a
		// typing frame pays nothing for asking.
		if frame.Sel == nil && (e.tableSelection != nil || e.tableDocumentRegion != nil) {
			if sel := e.tableStructureSelection(leaf); sel != nil && !sel.cellRegion &&
				(sel.axis == tableRows || sel.axis == tableColumns) {
				frame.Sel = tableSelectionSnapshot(sel)
			}
		}
	}
	return frame
}

func tableCellCounts(rows [][]*leaf) []int {
	counts := make([]int, len(rows))
	for row := range rows {
		counts[row] = len(rows[row])
	}
	return counts
}

func tableFrameForLeaf(leaf *leaf) tableui.Table {
	if leaf == nil || leaf.tab == nil || leaf.geom == nil {
		return tableui.Table{}
	}
	return tableui.Table{
		LineStart:        leaf.lineStart,
		Bounds:           tableui.Rect{X: leaf.x, Y: leaf.y, W: leaf.geom.w, H: leaf.h},
		Viewport:         tableui.Rect{X: leaf.x, Y: leaf.y, W: tableViewportWidth(leaf), H: leaf.h},
		Columns:          leaf.geom.colX,
		Rows:             leaf.geom.rowY,
		CellCounts:       tableCellCounts(leaf.tab.rows),
		HorizontalOffset: leaf.horizontal.Offset,
	}
}

// tableCellIndexAt keeps existing Editor navigation callsites on the shared
// table UI geometry contract instead of maintaining a second hit-test.
func tableCellIndexAt(leaf *leaf, x, y float32) (row, col int, ok bool) {
	if leaf == nil || leaf.geom == nil || leaf.tab == nil {
		return -1, -1, false
	}
	cell, ok := tableui.CellAtPoint(tableFrameForLeaf(leaf), x, y)
	return cell.Row, cell.Col, ok
}

func tableHoverAxes(leaf *leaf, x, y float32) (row, col int) {
	if leaf == nil || leaf.geom == nil || leaf.tab == nil {
		return -1, -1
	}
	return tableui.HoverAxes(tableFrameForLeaf(leaf), ui.Point{X: x, Y: y})
}

func tableRowIndexAt(leaf *leaf, y float32) int {
	if leaf == nil || leaf.geom == nil || len(leaf.geom.rowY) < 2 || leaf.tab == nil {
		return 0
	}
	return min(tableui.RowAtPoint(leaf.geom.rowY, y-leaf.y), max(len(leaf.tab.rows)-1, 0))
}

func (h editorTableUIHost) Dispatch(action tableui.Action) (tableui.Result, error) {
	e := h.editor
	if result, handled, err := tableui.DispatchDocumentAction(&e.tableController, editorTableHost{editor: e}, action); handled {
		return result, err
	}
	switch action.Kind {
	case tableui.BeginHandleDrag:
		t := e.tableByLineStart(action.LineStart)
		if t == nil {
			return tableui.Result{}, nil
		}
		// A new grip takes the hand: the insert pair a previous click left
		// standing comes down.
		e.tableInsertMark = nil
		e.beginTableHandleDrag(t, tableAxis(action.Axis), action.HandleIndex, action.Extend, action.Pointer.X, action.Pointer.Y)
		return tableui.Result{Changed: e.tableHandleDrag != nil}, nil
	case tableui.MoveHandleDrag:
		e.updateTableHandleDrag(action.Pointer.X, action.Pointer.Y)
		return tableui.Result{Changed: e.tableHandleDrag != nil}, nil
	case tableui.FinishHandleDrag:
		// A press that never became a drag is a click: it raises (or takes
		// down) the boundary insert pair on the strip it pressed.
		var click *tableInsertMark
		if !action.Canceled && e.tableHandleDrag != nil && !e.tableHandleDrag.moving {
			click = &tableInsertMark{
				lineStart: e.tableHandleDrag.lineStart, axis: e.tableHandleDrag.axis, index: e.tableHandleDrag.index,
			}
		}
		dragging := e.tableHandleDrag != nil
		e.finishTableHandleDrag(action.Canceled)
		if click != nil {
			e.toggleTableInsertMark(click.lineStart, click.axis, click.index)
		}
		return tableui.Result{Changed: dragging}, nil
	case tableui.SelectCell:
		t := e.tableByLineStart(action.LineStart)
		if t == nil {
			return tableui.Result{}, nil
		}
		return tableui.Result{Changed: e.applyTableCellRegion(t, action.Anchor.Row, action.Anchor.Col, action.Focus.Row, action.Focus.Col)}, nil
	case tableui.SelectAxis:
		t := e.tableByLineStart(action.LineStart)
		if t == nil {
			return tableui.Result{}, nil
		}
		e.applyTableAxis(t, tableAxis(action.Axis), action.First, action.Last, action.Extend)
	case tableui.AlignColumn:
		e.finishBlockInput()
		e.layoutIfNeeded()
		before := e.tableNavigationState()
		var horizontal float32
		if t := e.tableByLineStart(action.LineStart); t != nil {
			horizontal = t.horizontal.Offset
			foreignSelection := before.Selection != nil && before.Selection.LineStart != action.LineStart ||
				before.Bridge != nil && before.Bridge.LineStart != action.LineStart
			if !foreignSelection {
				e.focusTableMenuCell(t, action.Focus.Row, action.Focus.Col)
			}
		}
		changed, mapping, err := e.tableController.AlignColumn(editorTableHost{editor: e}, action.LineStart, action.Focus.Col, action.Alignment)
		if err != nil || !changed {
			return tableui.Result{Changed: changed, Mapping: mapping}, err
		}
		if before.Selection != nil || before.Bridge != nil {
			if before.Selection != nil {
				before.Selection.LineStart = mapping.Offset(before.Selection.LineStart)
			}
			if before.Bridge != nil {
				before.Bridge.LineStart = mapping.Offset(before.Bridge.LineStart)
				before.Bridge.SelectionAnchor = mapping.Offset(before.Bridge.SelectionAnchor)
			}
			selection := e.Session.Selection()
			before.TextSelection = editormodel.Selection{Anchor: selection.Anchor, Head: selection.Head}
			e.restoreTableNavigation(before)
			e.Session.UpdateLastHistoryAfter()
		}
		if e.block != nil {
			e.blockAnchorOffset = mapping.Offset(e.blockAnchorOffset)
			for i := range e.block.ranges {
				e.block.ranges[i].Start = mapping.Offset(e.block.ranges[i].Start)
				e.block.ranges[i].End = mapping.Offset(e.block.ranges[i].End)
			}
			e.block.revision++
		}
		e.preserveTableHorizontal(action.LineStart, horizontal)
		e.Focus()
		return tableui.Result{Changed: true, Mapping: mapping}, nil
	case tableui.DeleteTable:
		t := e.tableByLineStart(action.LineStart)
		changed, insertion, err := e.tableController.DeleteTable(editorTableHost{editor: e}, action.LineStart)
		if changed {
			if e.tableSelection != nil && e.tableSelection.lineStart == action.LineStart {
				// The table the structural selection pointed at is gone, so
				// the selection and any pending navigation have nothing left
				// to describe. History already captured the pre-delete state
				// in this transaction, so Undo restores it.
				e.clearTableSelectionSession()
				e.resetTableNavigation()
			}
			if e.leafAt(insertion) == nil || e.leafAt(insertion).lineStart != insertion {
				e.tidyEmpty()
				if e.phantom == nil && t != nil {
					e.setPhantom(&phantom{at: insertion, post: "\n", before: true, conts: t.conts})
				}
			}
			e.Session.UpdateLastHistoryAfter()
		}
		return tableui.Result{Changed: changed, Insertion: insertion}, err
	default:
		return tableui.Result{}, fmt.Errorf("unknown table UI action %d", action.Kind)
	}
	return tableui.Result{}, nil
}

func (h editorTableUIHost) MenuInput(lineStart int, button, viewport ui.Rect, event ui.InputEvent) bool {
	e := h.editor
	t := e.tableByLineStart(lineStart)
	if t == nil {
		return false
	}
	if event.Kind == ui.InputScroll {
		return e.scrollTableOverlay(t, event)
	}
	if event.Kind == ui.InputPointerMove {
		e.hover(button.X+event.X-viewport.X, button.Y+event.Y-viewport.Y+e.scroll.Y)
	}
	return false
}

func (h editorTableUIHost) EdgeAction(action tableui.Action) (result tableui.Result, err error) {
	h.editor.actCaretStill(func() {
		if action.Kind == tableui.AddRow || action.Kind == tableui.AddColumn {
			edgeHost := editorTableEdgeHost{
				editorTableHost: editorTableHost{editor: h.editor}, extendFinalLine: action.Kind == tableui.AddRow,
			}
			result, _, err = tableui.DispatchDocumentAction(&h.editor.tableController, edgeHost, action)
			if action.Kind == tableui.AddColumn && !result.Changed && err == nil {
				result.Changed, err = edgeHost.addColumnRight(action.LineStart)
			}
			return
		}
		result, err = h.Dispatch(action)
	})
	return result, err
}

// Focus is what the table's own controls ask for after a press: the keyboard
// comes back, the page stays where it was (see focusWithoutScroll).
func (h editorTableUIHost) Focus() { h.editor.focusWithoutScroll() }

// HandleGrowth reports how far a table handle is grown right now, so the view
// can tell an open handle from one that never left the bar.
func (h editorTableUIHost) HandleGrowth(key string, now time.Time) float32 {
	return h.editor.tableHandleGrowth(key, now)
}

// HandlePhase points a table handle at its target, keeping the growth it has
// reached as the start of the new phase.
func (h editorTableUIHost) HandlePhase(key string, target tableui.HandleTarget, now time.Time) (time.Time, float32) {
	return h.editor.tableHandlePhase(key, target, now)
}

// ToolbarPhase points the axis toolbar at shown/not and runs the host's
// clock. A shown phase also leaves the bar behind: a dismissed toolbar fades
// out as what it was, and its selection is already gone by then.
func (h editorTableUIHost) ToolbarPhase(key string, target ui.Rect, shown bool, bar floattoolbar.Model, now time.Time, still bool) (ui.Rect, float32, bool) {
	return h.editor.tableToolbarPhase(key, target, shown, bar, now, still)
}

// ToolbarBar is the bar the toolbar was last shown with.
func (h editorTableUIHost) ToolbarBar() floattoolbar.Model { return h.editor.tableToolbarBar }

// tableToolbarPhase moves the toolbar toward shown/not, timing the way with
// the house spring and fade.
func (e *Editor) tableToolbarPhase(key string, target ui.Rect, shown bool, bar floattoolbar.Model, now time.Time, still bool) (ui.Rect, float32, bool) {
	rect, veil, moving := e.tableToolbarClock.Phase(key, target, shown, now, still)
	if shown {
		e.tableToolbarBar = bar
	}
	return rect, veil, moving
}

// tableInsertMark is the boundary insert pair a strip's click left standing:
// one table, one axis hover, until the next click or a drag takes it down.
type tableInsertMark struct {
	lineStart int
	axis      tableAxis
	index     int
}

// toggleTableInsertMark raises the pair on one boundary hover, or takes down
// the pair already standing there.
func (e *Editor) toggleTableInsertMark(lineStart int, axis tableAxis, index int) {
	if m := e.tableInsertMark; m != nil && m.lineStart == lineStart && m.axis == axis && m.index == index {
		e.tableInsertMark = nil
	} else {
		e.tableInsertMark = &tableInsertMark{lineStart: lineStart, axis: axis, index: index}
	}
	e.invalidate()
}

// InsertMark is the pair standing on one table, as the axis and boundary
// hover it was raised on.
func (h editorTableUIHost) InsertMark(lineStart int) (axis tablemodel.Axis, index int, ok bool) {
	m := h.editor.tableInsertMark
	if m == nil || m.lineStart != lineStart {
		return 0, 0, false
	}
	return tablemodel.Axis(m.axis), m.index, true
}

// ClearInsertMark spends the pair: an insert or a new drag takes it down.
func (h editorTableUIHost) ClearInsertMark() { h.editor.tableInsertMark = nil }

// clearTableHandlePhases drops every handle's timing. A reorder moves the
// bands under the handles, so a phase kept from before the drop can belong to
// a band that is now somewhere else.
func (e *Editor) clearTableHandlePhases() {
	e.tableHandleClock.Clear()
}

// tableHandleSettleWindow is how long a drop's handles appear already grown:
// long enough to cover the bands the reorder moved under the pointer.
const tableHandleSettleWindow = 250 * time.Millisecond

// tableHandleSettled reports whether a table handle's growth still waits for
// the pointer to settle after a drop, clearing the window once it has.
func (e *Editor) tableHandleSettled(now time.Time) bool {
	if e.tableHandleSettleAt.IsZero() {
		return false
	}
	if now.Sub(e.tableHandleSettleAt) < tableHandleSettleWindow {
		return true
	}
	e.tableHandleSettleAt = time.Time{}
	return false
}

// tableHandleGrowth changes nothing: it reads the growth the handle has
// reached, or zero while a drop's handles are still waiting to open.
func (e *Editor) tableHandleGrowth(key string, now time.Time) float32 {
	// Just after a drop the pointer is standing among handles the reorder
	// moved under it. None of them should open: not the one the hand is on,
	// which the drag itself already answered for, and not the neighbour the
	// bands shifted into place. A strip still shows from the pointer's row or
	// column; only the growth waits for the pointer to settle.
	if e.tableHandleSettled(now) {
		return 0
	}
	return e.tableHandleClock.Growth(key, now)
}

// tableHandlePhase moves a handle to its target, timing the way there. The
// clock keeps a reversed transition continuous, so re-entering a handle that
// is shrinking grows it back from where it is instead of snapping it shut.
func (e *Editor) tableHandlePhase(key string, target tableui.HandleTarget, now time.Time) (time.Time, float32) {
	if target == tableui.HandleHidden {
		return e.tableHandleClock.Phase(key, target, now)
	}
	if e.tableHandleSettled(now) {
		return time.Time{}, 0
	}
	return e.tableHandleClock.Phase(key, target, now)
}

func (e *Editor) tableUI() tableui.Component { return tableui.New(editorTableUIHost{editor: e}) }

// tableCommandID names one table menu command. The menu and the dispatcher
// read the same spec table, so a label can never drift from its action.
type tableCommandID uint8

const (
	tableRowAbove tableCommandID = iota
	tableRowBelow
	tableDeleteRow
	tableColumnLeft
	tableColumnRight
	tableDeleteColumn
	tableAlignLeft
	tableAlignCenter
	tableAlignRight
	tableDeleteTable
)

type tableCommandSpec struct {
	id        tableCommandID
	label     func() string
	separator bool
	action    func(t *leaf, row, col int) (tableui.Action, bool)
}

var tableCommandSpecs = []tableCommandSpec{
	{id: tableRowAbove, label: i18n.EditorInsertRowAbove, action: func(t *leaf, row, _ int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.InsertRowBefore, First: row}, true
	}},
	{id: tableRowBelow, label: i18n.EditorInsertRowBelow, action: func(t *leaf, row, _ int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.InsertRowBefore, First: row + 1}, true
	}},
	{id: tableDeleteRow, label: i18n.EditorDeleteRow, action: func(t *leaf, row, _ int) (tableui.Action, bool) {
		if len(t.tab.rows) <= 1 {
			// The header is the only row: a table cannot have zero rows, so
			// deleting that row deletes the table, mirroring the lone column.
			return tableui.Action{LineStart: t.lineStart, Kind: tableui.DeleteTable}, true
		}
		// Rows are equal, the header included: row zero's delete transfers
		// the header to the first data row instead of silently doing nothing.
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.DeleteRows, First: row, Last: row}, true
	}},
	{separator: true},
	{id: tableColumnLeft, label: i18n.EditorInsertColumnLeft, action: func(t *leaf, _, col int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.InsertColumnBefore, First: col}, true
	}},
	{id: tableColumnRight, label: i18n.EditorInsertColumnRight, action: func(t *leaf, _, col int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.InsertColumnBefore, First: col + 1}, true
	}},
	{id: tableDeleteColumn, label: i18n.EditorDeleteColumn, action: func(t *leaf, _, col int) (tableui.Action, bool) {
		if t.tab.cols() <= 1 {
			// The lone column is the table: a zero-column table has no
			// shape, so deleting the last column deletes the table.
			return tableui.Action{LineStart: t.lineStart, Kind: tableui.DeleteTable}, true
		}
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.DeleteColumns, First: col, Last: col}, true
	}},
	{separator: true},
	{id: tableAlignLeft, label: i18n.EditorAlignLeft, action: tableAlignAction(tablemodel.AlignmentLeft)},
	{id: tableAlignCenter, label: i18n.EditorAlignCenter, action: tableAlignAction(tablemodel.AlignmentCenter)},
	{id: tableAlignRight, label: i18n.EditorAlignRight, action: tableAlignAction(tablemodel.AlignmentRight)},
	{separator: true},
	{id: tableDeleteTable, label: i18n.EditorDeleteTable, action: func(t *leaf, _, _ int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.DeleteTable}, true
	}},
}

func tableAlignAction(alignment tablemodel.Alignment) func(*leaf, int, int) (tableui.Action, bool) {
	return func(t *leaf, _, col int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.AlignColumn, First: col, Alignment: alignment}, true
	}
}

// TableCommand runs one menu command at the caret. The controller remains the
// sole owner of table source edits.
func (e *Editor) TableCommand(id tableCommandID) {
	e.layoutIfNeeded()
	t, row, col := e.cellPos(e.Caret())
	if t == nil {
		return
	}
	for _, spec := range tableCommandSpecs {
		if spec.id != id || spec.action == nil {
			continue
		}
		action, ok := spec.action(t, row, col)
		if !ok {
			return
		}
		action.Focus = tablemodel.Cell{Row: row, Col: col}
		_, _ = e.tableUI().Dispatch(action)
		return
	}
}

var _ tableui.Host = editorTableUIHost{}
