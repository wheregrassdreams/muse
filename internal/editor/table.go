package editor

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	editormodel "github.com/wheregrassdreams/tarn/editor/core/text/session"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	"github.com/wheregrassdreams/tarn/internal/editor/floattoolbar"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	"time"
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
	edits, ok := tableui.PlanAddColumnRight(documentViewForTable(e, t))
	if !ok {
		return false, nil
	}
	tx := editormodel.Transaction{Before: e.Session.Selection(), Edits: edits}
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
	frame := tableui.Frame{ScrollY: e.scroll.Y(), ScopeID: e.uiScopeID}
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
	for _, leaf := range e.paintVisibleSpan(e.scroll.Y()-32, e.scroll.Y()+e.viewH+32) {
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

func (h editorTableUIHost) MenuScroll(lineStart int, button, viewport ui.Rect, event ui.ScrollEvent) bool {
	e := h.editor
	t := e.tableByLineStart(lineStart)
	if t == nil {
		return false
	}
	return e.scrollTableOverlay(t, event)
}

func (h editorTableUIHost) MenuHover(lineStart int, button, viewport ui.Rect, x, y float32) {
	e := h.editor
	if e.tableByLineStart(lineStart) == nil {
		return
	}
	e.hover(button.X+x-viewport.X, button.Y+y-viewport.Y+e.scroll.Y())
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

// HandleWake makes a table handle's growth value while the pointer's arrival
// is handled, so the value belongs to the window rather than to the frame
// that is about to read it.
func (h editorTableUIHost) HandleWake(key string) { h.editor.tableHandleWake(key) }

// HandleGrowth reports how far a table handle is grown right now, so the view
// can tell an open handle from one that never left the bar.
func (h editorTableUIHost) HandleGrowth(key string, now time.Time) float32 {
	return h.editor.tableHandleGrowth(key, now)
}

// HandlePhase points a table handle at its target and reports its growth as
// the view draws it.
func (h editorTableUIHost) HandlePhase(key string, target tableui.HandleTarget, now time.Time) tableui.HandleMotion {
	return h.editor.tableHandlePhase(key, target, now)
}

// ToolbarPrepare makes the toolbar clock's values while the view is made.
func (h editorTableUIHost) ToolbarPrepare() { h.editor.tableToolbarClock.Prepare() }

// ToolbarPhase points the axis toolbar at shown/not and moves the host's
// clock. A shown phase also leaves the bar behind: a dismissed toolbar fades
// out as what it was, and its selection is already gone by then.
func (h editorTableUIHost) ToolbarPhase(key string, target ui.Rect, shown bool, bar floattoolbar.Model, still bool) (ui.Rect, float32, bool) {
	return h.editor.tableToolbarPhase(key, target, shown, bar, still)
}

// ToolbarBar is the bar the toolbar was last shown with.
func (h editorTableUIHost) ToolbarBar() floattoolbar.Model { return h.editor.tableToolbarBar }

// tableToolbarPhase moves the toolbar toward shown/not, timing the way with
// the house spring and fade.
func (e *Editor) tableToolbarPhase(key string, target ui.Rect, shown bool, bar floattoolbar.Model, still bool) (ui.Rect, float32, bool) {
	rect, veil, moving := e.tableToolbarClock.Phase(key, target, shown, still)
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

// clearTableHandlePhases puts every handle's growth back at the bar. A
// reorder moves the bands under the handles, so a value kept from before the
// drop can belong to a band that is now somewhere else; the values themselves
// are kept, because the handle left under the pointer still has one to grow
// from once the settle window passes.
func (e *Editor) clearTableHandlePhases() {
	for _, anim := range e.tableHandles {
		anim.Jump(0)
	}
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

// tableHandleWake makes a handle's growth value while a handler runs. A value
// made inside a binding belongs to that run and is thrown away when the run is
// made again, so the hand's arrival is what makes it. The new value starts
// where the old one showed, so re-entering a handle that is shrinking grows it
// back from where it is instead of snapping it shut.
func (e *Editor) tableHandleWake(key string) {
	from := float32(0)
	if old := e.tableHandles[key]; old != nil {
		from = old.Peek()
	}
	if e.tableHandles == nil {
		e.tableHandles = make(map[string]*ui.Animated)
	}
	e.tableHandles[key] = ui.NewAnimated(from, motion.Fast)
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
	if anim := e.tableHandles[key]; anim != nil {
		return anim.Peek()
	}
	return 0
}

// tableHandlePhase points a handle at its target and reports its growth as the
// view draws it. The value the hand's arrival made keeps a reversed transition
// continuous; a handle with no value yet is drawn already where its target
// says.
func (e *Editor) tableHandlePhase(key string, target tableui.HandleTarget, now time.Time) tableui.HandleMotion {
	if target == tableui.HandleHidden {
		delete(e.tableHandles, key)
		return tableui.FixedMotion(0)
	}
	anim := e.tableHandles[key]
	if e.tableHandleSettled(now) {
		// Just after a drop a handle shows as the bar and waits for the
		// pointer to settle.
		if anim != nil {
			anim.Jump(0)
		}
		return tableui.FixedMotion(0)
	}
	if anim == nil {
		// No hand made a value: draw the mark already where it is going.
		return tableui.FixedMotion(target.Growth())
	}
	if anim.Target() != target.Growth() {
		anim.Animate(target.Growth(), target.Animation())
	}
	return tableui.AnimatedMotion(anim)
}

func (e *Editor) tableUI() tableui.Component {
	return tableui.NewWith(editorTableUIHost{editor: e}, e.opts.Theme, e.opts.Text)
}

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
	label     func(provider.Text) string
	separator bool
	action    func(t *leaf, row, col int) (tableui.Action, bool)
}

var tableCommandSpecs = []tableCommandSpec{
	{id: tableRowAbove, label: func(tx provider.Text) string { return tx.EditorInsertRowAbove() }, action: func(t *leaf, row, _ int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.InsertRowBefore, First: row}, true
	}},
	{id: tableRowBelow, label: func(tx provider.Text) string { return tx.EditorInsertRowBelow() }, action: func(t *leaf, row, _ int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.InsertRowBefore, First: row + 1}, true
	}},
	{id: tableDeleteRow, label: func(tx provider.Text) string { return tx.EditorDeleteRow() }, action: func(t *leaf, row, _ int) (tableui.Action, bool) {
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
	{id: tableColumnLeft, label: func(tx provider.Text) string { return tx.EditorInsertColumnLeft() }, action: func(t *leaf, _, col int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.InsertColumnBefore, First: col}, true
	}},
	{id: tableColumnRight, label: func(tx provider.Text) string { return tx.EditorInsertColumnRight() }, action: func(t *leaf, _, col int) (tableui.Action, bool) {
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.InsertColumnBefore, First: col + 1}, true
	}},
	{id: tableDeleteColumn, label: func(tx provider.Text) string { return tx.EditorDeleteColumn() }, action: func(t *leaf, _, col int) (tableui.Action, bool) {
		if t.tab.cols() <= 1 {
			// The lone column is the table: a zero-column table has no
			// shape, so deleting the last column deletes the table.
			return tableui.Action{LineStart: t.lineStart, Kind: tableui.DeleteTable}, true
		}
		return tableui.Action{LineStart: t.lineStart, Kind: tableui.DeleteColumns, First: col, Last: col}, true
	}},
	{separator: true},
	{id: tableAlignLeft, label: func(tx provider.Text) string { return tx.EditorAlignLeft() }, action: tableAlignAction(tablemodel.AlignmentLeft)},
	{id: tableAlignCenter, label: func(tx provider.Text) string { return tx.EditorAlignCenter() }, action: tableAlignAction(tablemodel.AlignmentCenter)},
	{id: tableAlignRight, label: func(tx provider.Text) string { return tx.EditorAlignRight() }, action: tableAlignAction(tablemodel.AlignmentRight)},
	{separator: true},
	{id: tableDeleteTable, label: func(tx provider.Text) string { return tx.EditorDeleteTable() }, action: func(t *leaf, _, _ int) (tableui.Action, bool) {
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

type tableAxis = tablemodel.Axis

const (
	tableRows    = tablemodel.Rows
	tableColumns = tablemodel.Columns
	tableWhole   = tablemodel.Whole
	tableCells   = tablemodel.Cells
)

// tableSourceLine maps a table data row to its source line index. Line 0 is
// the header, line 1 the alignment delimiter, and body row r sits at r+1.
func tableSourceLine(row int) int {
	if row <= 0 {
		return 0
	}
	return row + 1
}

// tableSelection is the editor's mutable view of tablemodel.Selection. It
// stores only the canonical cell endpoints; the engine's First/Last,
// LegacyAnchor and Active are derived when an immutable value is built for a
// command, history snapshot or table UI. Those derived fields are deliberately
// absent here so live state cannot disagree with its own endpoints.
type tableSelection struct {
	lineStart  int
	anchorRow  int
	anchorCol  int
	focusRow   int
	focusCol   int
	cellRegion bool
	axis       tableAxis
	activeRow  int
	right      bool
	origin     tablemodel.SelectionOrigin
}

// firstIndex and lastIndex are the inclusive structural bounds of the
// selection along its axis.
func (s *tableSelection) firstIndex() int {
	switch s.axis {
	case tableRows, tableCells:
		return min(s.anchorRow, s.focusRow)
	case tableColumns:
		return min(s.anchorCol, s.focusCol)
	default: // whole table
		return 0
	}
}

func (s *tableSelection) lastIndex() int {
	switch s.axis {
	case tableRows, tableCells:
		return max(s.anchorRow, s.focusRow)
	case tableColumns:
		return max(s.anchorCol, s.focusCol)
	default: // whole table
		return max(s.anchorRow, s.focusRow)
	}
}

// anchorIndex and activeIndex are the directional endpoints: the cell the
// selection started on and the one it currently extends to.
func (s *tableSelection) anchorIndex() int {
	if s.axis == tableRows || s.axis == tableWhole {
		return s.anchorRow
	}
	return s.anchorCol
}

func (s *tableSelection) activeIndex() int {
	if s.axis == tableRows || s.axis == tableWhole {
		return s.focusRow
	}
	return s.focusCol
}

// tableContentBridge is the engine's bridge value: a text focus that stands
// in for a structural table selection while the caret is inside one cell.
type tableContentBridge = tablemodel.ContentBridge

func cloneTableBridge(s *tableContentBridge) *tableContentBridge {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

// tableNavigationState is the editor's immutable table state value. Text
// endpoints stay separate from table structure; a bridge owns its text focus.
func (e *Editor) tableNavigationState() tablemodel.Snapshot {
	return tablemodel.Snapshot{
		Mode: string(e.vimController().Mode()),
		TextSelection: editormodel.Selection{
			Anchor: e.Session.Selection().Anchor, Head: e.Caret(),
			Inclusive: e.Session.Selection().Inclusive, Linewise: e.Session.Selection().Linewise,
		},
		Selection:      tableSelectionSnapshot(e.tableSelection),
		DocumentRegion: tableSelectionSnapshot(e.tableDocumentRegion),
		Bridge:         cloneTableBridge(e.tableBridge),
		VirtualEdit:    tableVirtualSnapshot(e.tableVirtualEdit),
		Visual:         tableVisualSnapshot(e),
	}
}

func tableVirtualSnapshot(s *tableVirtualEditState) *tablemodel.VirtualEdit {
	return cloneVirtualEdit(s)
}

func tableVirtualFromSnapshot(s *tablemodel.VirtualEdit) *tableVirtualEditState {
	return cloneVirtualEdit(s)
}

func cloneVirtualEdit(s *tableVirtualEditState) *tableVirtualEditState {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func tableVisualSnapshot(e *Editor) *tablemodel.VisualSelection {
	s := e.tableSelection
	if s == nil {
		return nil
	}
	mode := tablemodel.VisualModeNone
	if s.axis == tableRows && e.vimController().Mode() == helix.ModeVisual && e.vimController().View().Linewise {
		mode = tablemodel.VisualModeLine
	} else if s.axis == tableColumns && e.vimController().Mode() == helix.ModeBlockVisual {
		mode = tablemodel.VisualModeColumn
	}
	if mode == tablemodel.VisualModeNone {
		return nil
	}
	return &tablemodel.VisualSelection{Mode: mode, Anchor: tablemodel.Cell{Row: s.anchorRow, Col: s.anchorCol}, Focus: tablemodel.Cell{Row: s.focusRow, Col: s.focusCol}}
}

func (e *Editor) tableSnapshot() tablemodel.Snapshot { return e.tableNavigationState() }

func tableSelectionSnapshot(s *tableSelection) *tablemodel.Selection {
	if s == nil {
		return nil
	}
	return &tablemodel.Selection{
		LineStart:  s.lineStart,
		Anchor:     tablemodel.Cell{Row: s.anchorRow, Col: s.anchorCol},
		Focus:      tablemodel.Cell{Row: s.focusRow, Col: s.focusCol},
		CellRegion: s.cellRegion,
		Axis:       tablemodel.Axis(s.axis), First: s.firstIndex(), Last: s.lastIndex(),
		LegacyAnchor: s.anchorIndex(),
		Active:       s.activeIndex(), ActiveRow: s.activeRow, Right: s.right,
		Origin: s.origin,
	}
}

func (e *Editor) tableTextOrigin() tablemodel.SelectionOrigin {
	switch e.vimController().Mode() {
	case helix.ModeVisual, helix.ModeSelect:
		return tablemodel.SelectionOriginVisualText
	case helix.ModeBlockVisual:
		return tablemodel.SelectionOriginTable
	default:
		return tablemodel.SelectionOriginText
	}
}

func tableSelectionFromSnapshot(s *tablemodel.Selection) *tableSelection {
	if s == nil {
		return nil
	}
	return &tableSelection{
		lineStart: s.LineStart,
		anchorRow: s.Anchor.Row, anchorCol: s.Anchor.Col,
		focusRow: s.Focus.Row, focusCol: s.Focus.Col,
		cellRegion: s.CellRegion,
		axis:       tableAxis(s.Axis), activeRow: s.ActiveRow, right: s.Right,
		origin: s.Origin,
	}
}

func (e *Editor) restoreTableSnapshot(s tablemodel.Snapshot) {
	e.restoreTableNavigation(s)
}

func sameTableNavigationState(a, b tablemodel.Snapshot) bool { return tablemodel.Equal(a, b) }

func (e *Editor) restoreTableNavigation(s tablemodel.Snapshot) {
	e.modalSetMode(helix.Mode(s.Mode))
	e.setSessionSelection(s.TextSelection.Anchor, s.TextSelection.Head)
	e.setSessionInclusive(s.TextSelection.Inclusive)
	e.setSessionLinewise(s.TextSelection.Linewise)
	e.tableSelection, e.tableBridge = nil, nil
	e.tableDocumentRegion = nil
	if s.Selection != nil {
		e.tableSelection = tableSelectionFromSnapshot(s.Selection)
	}
	if s.Bridge != nil {
		e.tableBridge = cloneTableBridge(s.Bridge)
	}
	if s.DocumentRegion != nil {
		e.tableDocumentRegion = tableSelectionFromSnapshot(s.DocumentRegion)
	}
	e.tableVirtualEdit = tableVirtualFromSnapshot(s.VirtualEdit)
	e.hasGoal = false
	e.wantReveal = true
	e.invalidate()
}

// replayTableNavigation restores the complete prior selection state when the
// latest cell transition is followed by its inverse direction.
func (e *Editor) replayTableNavigation(rowDelta, colDelta int) bool {
	result, err := e.tableUI().Dispatch(tableui.Action{Kind: tableui.ReplayNavigation, BeforeState: e.tableNavigationState(), RowDelta: rowDelta, ColDelta: colDelta})
	if err == nil && result.Found {
		e.restoreTableNavigation(result.Snapshot)
		return true
	}
	return false
}

func (e *Editor) recordTableNavigation(before tablemodel.Snapshot, rowDelta, colDelta int) {
	after := e.tableNavigationState()
	_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.RecordNavigation, BeforeState: before, AfterState: after, RowDelta: rowDelta, ColDelta: colDelta})
}

// selectionFocus is the active variant's focus, never the dormant text head.
func (e *Editor) selectionFocus() int {
	s, t := e.tableSelection, e.tableSelectionLeaf()
	if s != nil && t != nil {
		if s.axis == tableCells {
			row := max(0, min(s.focusRow, len(t.tab.rows)-1))
			col := max(0, min(s.focusCol, len(t.tab.rows[row])-1))
			cell := t.tab.rows[row][col]
			return cell.start
		}
		if s.axis == tableWhole {
			if s.right {
				return blockEnd(e.Source(), t)
			}
			return t.lineStart
		}
		if s.axis == tableRows {
			return e.tableRowBoundary(t, s.activeIndex(), s.right)
		}
		if s.axis == tableColumns {
			row := t.tab.rows[max(0, min(s.activeRow, len(t.tab.rows)-1))]
			cell := row[max(0, min(s.activeIndex(), len(row)-1))]
			if s.right {
				return cell.end
			}
			return cell.start
		}
	}
	return e.Caret()
}

type tableBlockInsert struct {
	lineStart int
	firstCol  int
	rows      []int
	text      string
}

func (e *Editor) tableSelectionLeaf() *leaf {
	if e.tableSelection == nil {
		return nil
	}
	for _, l := range e.leaves {
		if l.kind == kTable && l.lineStart == e.tableSelection.lineStart && l.tab != nil {
			return l
		}
	}
	return nil
}

// tablePositionAtSource maps parser-owned table line boundaries to structural
// coordinates. The source offset identifies a parsed line only; row and cell
// shape still come from the table projection, never from pipe or cell text.
func (e *Editor) tablePositionAtSource(t *leaf, off int) (row, col int, ok bool) {
	if t == nil || t.tab == nil || len(t.tab.rows) == 0 {
		return 0, 0, false
	}
	cell, ok := tablemodel.CellAtSourceOffset(documentViewForTable(e, t), off, tablemodel.PreferNextCell)
	return cell.Row, cell.Col, ok
}

func (e *Editor) selectTableAxis(t *leaf, axis tableAxis, first, last int, extend bool) {
	if t == nil {
		return
	}
	_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.SelectAxis, LineStart: t.lineStart, Axis: tablemodel.Axis(axis), First: first, Last: last, Extend: extend})
}

func (e *Editor) applyTableAxis(t *leaf, axis tableAxis, first, last int, extend bool) {
	if e.block != nil {
		e.block = nil
	}
	e.finishBlockInput()
	if !e.tableNavigating {
		e.resetTableNavigation()
	}
	if t == nil || t.tab == nil {
		return
	}
	limit := len(t.tab.rows)
	if axis == tableColumns {
		limit = t.tab.cols()
	} else if axis == tableWhole {
		first, last = 0, max(limit-1, 0)
	}
	if limit == 0 {
		return
	}
	anchor := max(0, min(first, limit-1))
	active := max(0, min(last, limit-1))
	first, last = max(0, min(first, limit-1)), max(0, min(last, limit-1))
	if first > last {
		first, last = last, first
	}
	if extend && e.tableSelection != nil && e.tableSelection.lineStart == t.lineStart && e.tableSelection.axis == axis {
		anchor = e.tableSelection.anchorIndex()
		last = max(0, min(last, limit-1))
		first = min(anchor, last)
		last = max(anchor, last)
	}
	region := (tablemodel.Grid{LineStart: t.lineStart, Rows: len(t.tab.rows), Cols: t.tab.cols()}).AxisRegion(axis, anchor, active, true)
	if region == nil {
		return
	}
	s := tableSelectionFromSnapshot(region)
	// Axis selections predate cell-region selections and retain their mode
	// marker; both shapes share the domain's canonical endpoints and bounds.
	s.cellRegion = false
	s.activeRow = 0
	if axis == tableRows {
		s.activeRow = active
	}
	e.tableSelection = s
	e.tableSelectionMode = e.vimController().Mode()
	e.tableBridge = nil
	e.clearComposition()
	e.hasGoal = false
	e.wantReveal = true
	e.invalidate()
}

// selectTableCellRegion updates the one active table selection using parser
// cell coordinates. It intentionally leaves ordinary text endpoints dormant.
func (e *Editor) selectTableCellRegion(t *leaf, anchorRow, anchorCol, focusRow, focusCol int) bool {
	if t == nil {
		return false
	}
	result, err := e.tableUI().Dispatch(tableui.Action{
		Kind: tableui.SelectCell, LineStart: t.lineStart,
		Anchor: tablemodel.Cell{Row: anchorRow, Col: anchorCol},
		Focus:  tablemodel.Cell{Row: focusRow, Col: focusCol},
	})
	return err == nil && result.Changed
}

func (e *Editor) applyTableCellRegion(t *leaf, anchorRow, anchorCol, focusRow, focusCol int) bool {
	if t == nil || t.tab == nil || len(t.tab.rows) == 0 || t.tab.cols() == 0 {
		return false
	}
	region, ok := tablemodel.PromoteCellRegion(
		tablemodel.Grid{LineStart: t.lineStart, Rows: len(t.tab.rows), Cols: t.tab.cols()},
		tablemodel.Cell{Row: anchorRow, Col: anchorCol},
		tablemodel.Cell{Row: focusRow, Col: focusCol}, true, e.tableTextOrigin(),
	)
	if !ok {
		return false
	}
	e.clearTableSelectionSession()
	// The region owns table presentation while the document endpoints retain
	// any selected text outside the table. Clear incompatible linewise/text flags.
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.vimController().SetLinewise(false)
	e.tableSelection = &tableSelection{
		lineStart: region.LineStart,
		axis:      tableAxis(region.Axis),
		anchorRow: region.Anchor.Row, anchorCol: region.Anchor.Col,
		focusRow: region.Focus.Row, focusCol: region.Focus.Col,
		cellRegion: region.CellRegion, activeRow: region.ActiveRow,
		right: region.Right, origin: region.Origin,
	}
	e.tableBridge = nil
	if !e.tableNavigating {
		e.resetTableNavigation()
	}
	e.wantReveal = true
	e.invalidate()
	return true
}

func (e *Editor) resetTableNavigation() {
	_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.ResetNavigation})
}

func (e *Editor) tableSelectionCellRegion(s *tableSelection) (tablemodel.Selection, bool) {
	if s == nil || !s.cellRegion {
		return tablemodel.Selection{}, false
	}
	selection := tableSelectionSnapshot(s)
	if selection == nil {
		return tablemodel.Selection{}, false
	}
	return *selection, true
}

// moveTableCellRegion delegates structural movement to the table domain and
// installs the resulting immutable selection snapshot in the UI host.
func (e *Editor) moveTableCellRegion(rowDelta, colDelta int) bool {
	if e.replayTableNavigation(rowDelta, colDelta) {
		return true
	}
	selection := e.tableSelection
	if selection == nil || !selection.cellRegion {
		return false
	}
	t := e.tableSelectionLeaf()
	if t == nil || t.tab == nil {
		return false
	}
	before := e.tableNavigationState()
	grid := tablemodel.Grid{LineStart: t.lineStart, Rows: len(t.tab.rows), Cols: t.tab.cols()}
	move := tablemodel.MoveRegion(grid, *tableSelectionSnapshot(selection), rowDelta, colDelta)
	if !move.Handled {
		return false
	}
	if move.Exited {
		// A text-origin cell rectangle moves horizontally between rows at the
		// same column. Table-origin rectangles keep the traditional behavior:
		// crossing any outer edge resumes ordinary document selection.
		if rowDelta == 0 && colDelta != 0 && selection.origin == tablemodel.SelectionOriginVisualText {
			nextRow := selection.focusRow
			if colDelta < 0 {
				nextRow--
			} else {
				nextRow++
			}
			if nextRow >= 0 && nextRow < grid.Rows {
				if wrapped, ok := tablemodel.PromoteCellRegion(grid,
					tablemodel.Cell{Row: selection.anchorRow, Col: selection.anchorCol},
					tablemodel.Cell{Row: nextRow, Col: selection.focusCol}, selection.right, selection.origin); ok {
					e.tableSelection = tableSelectionFromSnapshot(wrapped)
					e.tableDocumentRegion = nil
					e.hasGoal = false
					e.wantReveal = true
					e.invalidate()
					e.recordTableNavigation(before, rowDelta, colDelta)
					return true
				}
			}
		}

		// Keep the last cell rectangle as a structural part while extending the
		// source selection into the neighboring document text.
		e.tableSelection = nil
		e.tableBridge = nil
		e.tableDocumentRegion = cloneTableSelection(selection)
		direction := -1
		if move.Direction.Row > 0 || move.Direction.Col > 0 {
			direction = 1
		}
		e.tableNavigating = true
		e.leaveTableBoundary(t, direction, true)
		e.tableNavigating = false
		if selection.origin == tablemodel.SelectionOriginVisualText {
			e.vimController().SetTextVisualActive(false)
		}
		// The source envelope can temporarily map to a row-shaped selection.
		// Keep the cell rectangle as a suspended document part instead.
		e.tableSelection = nil
		e.tableDocumentRegion = cloneTableSelection(selection)
		e.hasGoal = false
		e.wantReveal = true
		e.invalidate()
		e.recordTableNavigation(before, rowDelta, colDelta)
		return true
	}
	e.tableSelection = tableSelectionFromSnapshot(&move.Selection)
	e.tableDocumentRegion = nil
	e.hasGoal = false
	e.wantReveal = true
	e.invalidate()
	e.recordTableNavigation(before, rowDelta, colDelta)
	return true
}

// tableHorizontalTransition exposes adjacent cell text first. Continuing to
// the far edge promotes the traversed row or column to a structure.

func (e *Editor) tableSelectionSourceRange(t *leaf, s *tableSelection) (int, int, bool) {
	if t == nil || s == nil || t.tab == nil {
		return 0, 0, false
	}
	effective, ok := tablemodel.EffectiveSelection(
		documentViewForTable(e, t), e.Session.Selection(), tableSelectionSnapshot(s), nil, e.block != nil,
	)
	if !ok {
		return 0, 0, false
	}
	range_, ok := effective.SourceRange(documentViewForTable(e, t))
	return range_.Start, range_.End, ok
}

func (e *Editor) tableRowBoundary(t *leaf, row int, right bool) int {
	lines := e.tableLines(t)
	line := row
	if row > 0 {
		line = row + 1
	}
	if line < 0 || line >= len(lines) {
		return t.lineStart
	}
	if right {
		return lines[line][1]
	}
	return lines[line][0]
}

func (e *Editor) tableSelectionContainsCell(t *leaf, row, col int) bool {
	return tableSelectionContainsCell(e.tableSelection, t, row, col)
}

func tableSelectionContainsCell(s *tableSelection, t *leaf, row, col int) bool {
	if s == nil || t == nil || s.lineStart != t.lineStart {
		return false
	}
	selection := tableSelectionSnapshot(s)
	return selection != nil && selection.Contains(tablemodel.Cell{Row: row, Col: col})
}

// tableSelectionContentRange returns the rendered content span of a structural
// selection. It lets a structural selection downgrade into one ordinary text
// selection when horizontal motion enters adjacent content.
func (e *Editor) tableSelectionContentRange(t *leaf, s *tableSelection) (int, int) {
	if t == nil || s == nil || t.tab == nil || len(t.tab.rows) == 0 {
		return 0, 0
	}
	range_, ok := tableSelectionSnapshot(s).ContentRange(documentViewForTable(e, t))
	if !ok {
		return 0, 0
	}
	return range_.Start, range_.End
}

func (e *Editor) tableSelectionCaretRect() (ui.Rect, bool) {
	s := e.tableSelection
	t := e.tableSelectionLeaf()
	if s == nil || t == nil || t.geom == nil || len(t.geom.rowY) < 2 {
		return ui.Rect{}, false
	}
	row := 0
	x := tableContentX(t)
	if s.cellRegion {
		row = max(0, min(s.focusRow, min(len(t.tab.rows), len(t.geom.rowY)-1)-1))
		col := max(0, min(s.focusCol, len(t.geom.colX)-2))
		x += t.geom.colX[col]
	} else if s.axis == tableColumns {
		col := max(0, min(s.activeIndex(), len(t.geom.colX)-2))
		if s.right {
			col++
		}
		x += t.geom.colX[col]
		row = max(0, min(s.activeRow, min(len(t.tab.rows), len(t.geom.rowY)-1)-1))
	} else {
		row = max(0, min(s.activeIndex(), min(len(t.tab.rows), len(t.geom.rowY)-1)-1))
		if s.axis == tableWhole {
			row = 0
			if s.right {
				row = len(t.tab.rows) - 1
			}
		}
		if s.right {
			x += t.geom.w
		}
	}
	return ui.Rect{X: x, Y: t.y + t.geom.rowY[row], W: 1, H: t.geom.rowY[row+1] - t.geom.rowY[row]}, true
}

func (e *Editor) tableBoundaryAtOffset(off int) (*leaf, int, bool, bool) {
	if e.phantom != nil && e.leafIsPhantom(off) {
		return nil, 0, false, false
	}
	for _, t := range e.leaves {
		if t.kind != kTable || t.tab == nil || t.geom == nil {
			continue
		}
		lines := e.tableLines(t)
		for row := range t.tab.rows {
			li := row
			if row > 0 {
				li++
			}
			if li >= len(lines) || row+1 >= len(t.geom.rowY) {
				continue
			}
			if off == lines[li][0] {
				return t, row, false, true
			}
			if off == lines[li][1] {
				return t, row, true, true
			}
		}
	}
	return nil, 0, false, false
}

func (e *Editor) moveStructuralRow(dir int, extend bool) bool {
	s := e.tableSelection
	if s == nil || (s.axis != tableRows && s.axis != tableWhole) {
		return false
	}
	t := e.tableSelectionLeaf()
	if t == nil {
		return false
	}
	active := s.activeIndex() + dir
	if s.axis == tableWhole || active < 0 || active >= len(t.tab.rows) {
		focus := e.selectionFocus()
		a, z := e.selection()
		e.clearTableSelection()
		e.setSessionHead(focus)
		e.setSessionAnchor(focus)
		if extend {
			e.setSessionAnchor(a)
			if dir < 0 {
				e.setSessionAnchor(z)
			}
		}
		e.leaveTableBoundary(t, dir, extend)
		return true
	}
	anchor := active
	if extend {
		anchor = s.anchorIndex()
	}
	right, origin := s.right, s.origin
	e.selectTableAxis(t, tableRows, anchor, active, false)
	e.tableSelection.right = right
	if extend {
		e.tableSelection.origin = origin
	}
	return true
}

func (e *Editor) structuralSelectionForRange() bool {
	// Recompute from the current endpoints on every extended move. Keeping a
	// previous structural state here made a shrinking selection stay structural.
	suspended := cloneTableSelection(e.tableDocumentRegion)
	e.tableSelection = nil
	if e.Session.Selection().Anchor == e.Caret() {
		return false
	}
	for _, t := range e.leaves {
		if t.kind != kTable || t.tab == nil {
			continue
		}
		// When a text-origin rectangle's head leaves the table, preserve its
		// exact cell focus while the ordinary source range grows outside. A
		// fresh projection from the expanded envelope would move the table
		// focus to the row touched by the document endpoint.
		if suspended != nil && suspended.lineStart == t.lineStart &&
			(e.Session.Selection().Anchor < t.lineStart || e.Session.Selection().Anchor > blockEnd(e.Source(), t) ||
				e.Caret() < t.lineStart || e.Caret() > blockEnd(e.Source(), t)) {
			start, end := e.selection()
			if start < blockEnd(e.Source(), t) && end > t.lineStart {
				e.tableDocumentRegion = suspended
				return true
			}
		}
		// Keep a table's projected structural selection alongside the document
		// envelope when the endpoints extend into surrounding text. The domain
		// splitter owns the promotion rule; the host only stores its snapshot.
		if e.block == nil && e.vimController().Mode() != helix.ModeBlockVisual {
			selection := e.Session.Selection()
			selection.Head = e.Caret()
			parts := tablemodel.ProjectDocumentSelection(selection, []tablemodel.DocumentView{documentViewForTable(e, t)})
			for _, part := range parts {
				if part.Table != nil && (selection.Anchor < t.lineStart || selection.Anchor > blockEnd(e.Source(), t) || selection.Head < t.lineStart || selection.Head > blockEnd(e.Source(), t)) {
					part.Table.Origin = e.tableTextOrigin()
					e.tableDocumentRegion = tableSelectionFromSnapshot(part.Table)
					return true
				}
			}
		}
		// A region suspended while the Visual caret was outside its table is
		// part of the same selection session. Re-entering the table resumes it
		// from the saved anchor and the parser-owned cell containing the caret;
		// the document endpoints continue to own any text outside the table.
		if suspended != nil && suspended.origin != tablemodel.SelectionOriginTable && suspended.lineStart == t.lineStart {
			focusTable, focusRow, focusCol, focusOK := e.tableCellAtSourceOffset(e.Caret())
			if focusOK && focusTable.lineStart == t.lineStart {
				if e.selectTableCellRegion(t, suspended.anchorRow, suspended.anchorCol, focusRow, focusCol) {
					e.tableSelection.origin = suspended.origin
					e.tableDocumentRegion = nil
					return true
				}
			}
		}
		lines := e.tableLines(t)
		// A document selection can contain text and table structures together.
		// Do not replace that envelope with a single row at the active edge.
		if e.Session.Selection().Anchor < t.lineStart || e.Session.Selection().Anchor > blockEnd(e.Source(), t) || e.Caret() < t.lineStart || e.Caret() > blockEnd(e.Source(), t) {
			continue
		}
		rowAtOffset := func(off int) (int, bool) {
			for row := range t.tab.rows {
				li := tableSourceLine(row)
				if li < len(lines) && off >= lines[li][0] && off <= lines[li][1] {
					return row, true
				}
			}
			return 0, false
		}
		arow, aok := rowAtOffset(e.Session.Selection().Anchor)
		crow, cok := rowAtOffset(e.Caret())
		if aok && cok {
			rowBoundary := func(row, off int) bool {
				li := tableSourceLine(row)
				return li < len(lines) && (off == lines[li][0] || off == lines[li][1])
			}
			if rowBoundary(arow, e.Session.Selection().Anchor) || rowBoundary(crow, e.Caret()) {
				li := tableSourceLine(crow)
				right := li < len(lines) && e.Caret() == lines[li][1]
				s := &tableSelection{lineStart: t.lineStart, axis: tableRows, anchorRow: arow, focusRow: crow, activeRow: crow, right: right, origin: e.tableTextOrigin()}
				e.tableSelection = s
				return true
			}
		}
		for r := range t.tab.rows {
			li := tableSourceLine(r)
			if li >= len(lines) {
				continue
			}
			ls, le := lines[li][0], lines[li][1]
			anchorLine, caretLine := lineStartAt(e.Source(), e.Session.Selection().Anchor), lineStartAt(e.Source(), e.Caret())
			touches := e.Session.Selection().Anchor == ls || e.Session.Selection().Anchor == le || e.Caret() == ls || e.Caret() == le
			if touches && (anchorLine == ls || caretLine == ls) {
				s := &tableSelection{lineStart: t.lineStart, axis: tableRows, anchorRow: r, focusRow: r, activeRow: r, origin: e.tableTextOrigin()}
				e.tableSelection = s
				return true
			}
		}
		_, ar, ac := cellAt(t, e.Session.Selection().Anchor)
		_, cr, cc := cellAt(t, e.Caret())
		if e.vimController().Mode() == helix.ModeBlockVisual && ar >= 0 && cr >= 0 && ar != cr {
			lastRow := len(t.tab.rows) - 1
			topCol, bottomCol := -1, -1
			if ar == 0 && e.Session.Selection().Anchor <= t.tab.rows[ar][ac].start && cr == lastRow && e.Caret() >= t.tab.rows[cr][cc].end {
				topCol, bottomCol = ac, cc
			} else if cr == 0 && e.Caret() <= t.tab.rows[cr][cc].start && ar == lastRow && e.Session.Selection().Anchor >= t.tab.rows[ar][ac].end {
				topCol, bottomCol = cc, ac
			}
			if topCol >= 0 {
				right := e.Caret() >= t.tab.rows[cr][cc].end
				e.tableSelection = &tableSelection{lineStart: t.lineStart, axis: tableColumns, anchorCol: topCol, focusCol: bottomCol, activeRow: cr, right: right, origin: e.tableTextOrigin()}
				return true
			}
		}
	}
	return false
}

func (e *Editor) tableHorizontalTransition(dir int) bool {
	if b := e.tableBridge; b != nil {
		if dir == b.Direction {
			var t *leaf
			for _, l := range e.leaves {
				if l.kind == kTable && l.lineStart == b.LineStart {
					t = l
					break
				}
			}
			if t != nil && b.Row < len(t.tab.rows) && b.Col < len(t.tab.rows[b.Row]) {
				cell := t.tab.rows[b.Row][b.Col]
				atEdge := dir > 0 && e.Caret() == cell.end || dir < 0 && e.Caret() == cell.start
				if b.Axis == tableRows {
					row := t.tab.rows[b.Row]
					if dir > 0 {
						atEdge = e.Caret() == row[len(row)-1].end
					} else {
						atEdge = e.Caret() == row[0].start
					}
				}
				if atEdge {
					resume, row, axis, index, anchor, origin := b.Resume, b.Row, b.Axis, b.Index, b.SelectionAnchor, b.Origin
					e.tableBridge = nil
					e.modalSetMode(helix.Mode(resume))
					e.selectTableAxis(t, axis, anchor, index, false)
					e.tableSelection.activeRow = row
					e.tableSelection.right = dir > 0
					e.tableSelection.origin = origin
					return true
				}
			}
			return false
		}
		return false
	}
	s := e.tableSelection
	if s == nil || s.axis == tableWhole {
		return false
	}
	t := e.tableSelectionLeaf()
	if t == nil {
		return false
	}
	row, col, axis, index := s.activeRow, -1, tableColumns, -1
	inward := s.right && dir < 0 || !s.right && dir > 0
	if s.axis == tableColumns {
		col = s.activeIndex()
		if !inward {
			col += dir
		}
		index = col
	} else {
		row = s.activeIndex()
		if !inward {
			row += dir
		}
		if row < 0 || row >= len(t.tab.rows) {
			return true
		}
		axis, index = tableRows, row
		if inward {
			if dir > 0 {
				col = 0
			} else {
				col = len(t.tab.rows[row]) - 1
			}
		} else if dir > 0 {
			col = 0
		} else {
			col = len(t.tab.rows[row]) - 1
		}
	}
	if row < 0 || row >= len(t.tab.rows) || col < 0 || col >= len(t.tab.rows[row]) {
		// An outward motion from a structural edge must not fall through to
		// ordinary source stepping, whose table cell order can wrap visually.
		return s.axis == tableRows || s.axis == tableColumns
	}
	cell := t.tab.rows[row][col]
	resume := string(e.vimController().Mode())
	if e.Keymap() != "default" && resume == "BlockVisual" {
		e.modalSetMode(helix.ModeVisual)
	}
	e.tableHandleDrag = nil
	e.tableBridge = &tableContentBridge{
		LineStart: t.lineStart, Axis: axis, Row: row, Col: col, Direction: dir,
		Resume: resume, Index: index, SelectionAnchor: s.anchorIndex(), Origin: s.origin,
	}
	textAnchor := e.Session.Selection().Anchor
	contentStart, contentEnd := e.tableSelectionContentRange(t, s)
	e.tableSelection = nil
	if dir > 0 {
		e.setSessionSelection(contentStart, e.step(cell.start, 1, false))
	} else {
		e.setSessionSelection(contentEnd, e.step(cell.end, -1, false))
	}
	if s.origin != tablemodel.SelectionOriginTable {
		e.setSessionAnchor(textAnchor)
	}
	e.hasGoal = false
	e.wantReveal = true
	e.invalidate()
	return true
}

// moveHorizontal records explicit navigation transitions. Opposite motion
// retraces the exact preceding state, including bridge identity and text source,
// instead of reconstructing a selection from a whole-row content range.
func (e *Editor) moveHorizontal(dir int, extend bool) {
	before := e.tableNavigationState()
	if e.replayTableNavigation(0, dir) {
		return
	}
	wasNavigating := e.tableNavigating
	e.tableNavigating = true
	defer func() { e.tableNavigating = wasNavigating }()
	if !e.tableHorizontalTransition(dir) {
		e.setCaret(e.step(e.Caret(), dir, false), extend)
	}
	e.recordTableNavigation(before, 0, dir)
}

// tableVirtualEdge identifies the source side represented by a virtual cell
// cursor. The cursor is structural state and has no source byte offset.
type tableVirtualEdge = tablemodel.VirtualEdge

const (
	tableVirtualLeading  = tablemodel.VirtualBeforeCell
	tableVirtualTrailing = tablemodel.VirtualAfterCell
)

// tableVirtualEditState is the engine's virtual cell cursor: a structural
// caret that has no source byte offset.
type tableVirtualEditState = tablemodel.VirtualEdit

func (e *Editor) enterTableVirtualEdit(t *leaf, row, col int, edge tableVirtualEdge, axis tableAxis, postDelete bool) bool {
	if t == nil || t.kind != kTable || t.tab == nil || t.lineStart < 0 || row < 0 || col < 0 || row >= len(t.tab.rows) || col >= len(t.tab.rows[row]) {
		e.clearTableVirtualEdit()
		return false
	}
	e.tableVirtualEdit = &tableVirtualEditState{LineStart: t.lineStart, Cell: tablemodel.Cell{Row: row, Col: col}, Edge: edge, Axis: axis, PostDelete: postDelete}
	return true
}

func (e *Editor) updateTableVirtualEdit(row, col int, edge tableVirtualEdge, axis tableAxis, postDelete bool) bool {
	t, _, ok := e.resolveTableVirtualEdit()
	if !ok || row < 0 || col < 0 || row >= len(t.tab.rows) || col >= len(t.tab.rows[row]) {
		e.clearTableVirtualEdit()
		return false
	}
	e.tableVirtualEdit.Cell = tablemodel.Cell{Row: row, Col: col}
	e.tableVirtualEdit.Edge = edge
	e.tableVirtualEdit.Axis = axis
	e.tableVirtualEdit.PostDelete = postDelete
	return true
}

func (e *Editor) clearTableVirtualEdit() { e.tableVirtualEdit = nil }

func (e *Editor) resolveTableVirtualEdit() (*leaf, tableVirtualEditState, bool) {
	e.sync()
	s := e.tableVirtualEdit
	if s == nil || s.LineStart < 0 {
		return nil, tableVirtualEditState{}, false
	}
	for _, l := range e.leaves {
		if l.kind != kTable || l.lineStart != s.LineStart || l.tab == nil || len(l.tab.rows) == 0 {
			continue
		}
		row, col := s.Cell.Row, s.Cell.Col
		if s.PostDelete {
			// Structural deletion can remove the row that held a virtual caret.
			// Keep the semantic insertion target attached to the remaining edge
			// row instead of dropping to source-level block paste.
			row = max(0, min(row, len(l.tab.rows)-1))
			col = max(0, min(col, len(l.tab.rows[row])-1))
		} else if row < 0 || row >= len(l.tab.rows) || col < 0 || col >= len(l.tab.rows[row]) {
			return nil, tableVirtualEditState{}, false
		}
		resolved := *s
		resolved.Cell = tablemodel.Cell{Row: row, Col: col}
		return l, resolved, true
	}
	return nil, tableVirtualEditState{}, false
}

// focusTableMenuCell gives menu actions the same table-cell focus semantics as
// Vim and pointer navigation. An existing region containing the menu cell is
// retained; choosing a menu outside it moves the active region to that cell.
func (e *Editor) focusTableMenuCell(t *leaf, row, col int) {
	// An ordinary text selection belongs to the document text layer. Do not
	// replace it with a structural cell selection just because a table menu ran.
	if e.Session.Selection().Anchor != e.Caret() && e.tableSelection == nil && e.tableBridge == nil {
		return
	}
	if e.tableSelection != nil && e.tableSelection.lineStart == t.lineStart && e.tableSelectionContainsCell(t, row, col) {
		return
	}
	e.selectTableCellRegion(t, row, col, row, col)
}
