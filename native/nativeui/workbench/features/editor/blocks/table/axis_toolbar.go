package tableui

import (
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"muse/locales"
	"muse/nativeui/workbench/framework/components/floattoolbar"
	"muse/nativeui/workbench/framework/components/icons"
)

// The axis toolbar is the floating toolbar family's first member: the long
// pill of actions that stands over a selected row or column. Alignment means
// something on a column selection, so the trio rides there; clear and delete
// ride on either axis. The bar reads the frame's selection snapshot, and its
// motion lives in the host's toolbar clock, as the handles' does in theirs.

// AxisToolbar draws the selection's floating toolbar from a detached frame.
func (c Component) AxisToolbar(ctx *ui.Context, viewport ui.Rect, frame Frame, dark bool) {
	if c.host == nil {
		return
	}
	key := ""
	shown := false
	target := ui.Rect{}
	bar := floattoolbar.Model{Dark: dark}
	if frame.Sel != nil && !frame.Sel.CellRegion && selAxis(frame.Sel.Axis) {
		for _, item := range frame.Tables {
			if item.LineStart != frame.Sel.LineStart {
				continue
			}
			// The bar is placed even when the delete guard drops a button:
			// the pill that remains still stands at the selection.
			if anchor, n, ok := axisToolbarAnchor(item, *frame.Sel); ok && n > 0 {
				// The anchor arrives in the table's canvas space; the place
				// clamps in the window's, so the page's own offset goes on
				// here, once, the way the edge controls convert.
				anchor.X += viewport.X
				anchor.Y += viewport.Y - frame.ScrollY
				buttons := axisToolbarButtons(c, item, *frame.Sel)
				w, h := floattoolbar.BarSize(len(buttons))
				key = toolbarPhaseKey(frame.ScopeID, frame.Sel.LineStart)
				target = floattoolbar.Place(anchor, w, h, viewport)
				bar.Key, bar.Buttons = toolbarElementKey{frame.ScopeID}, buttons
				shown = true
			}
			break
		}
	}
	// still is the reader's own preference: a reduced-motion session lands
	// the bar at once, exactly as the trail panel does.
	rect, veil, moving := c.host.ToolbarPhase(key, target, shown, bar, ctx.Now(), ctx.Preferences().ReduceMotion)
	if veil > 0.01 {
		// A dismissed toolbar fades out as the bar it was: its selection is
		// already gone by then, so the content comes from the host.
		drawn := bar
		if !shown {
			drawn = c.host.ToolbarBar()
		}
		drawn.Rect, drawn.Veil, drawn.Open = rect, veil, shown
		floattoolbar.Render(ctx, drawn)
	}
	if moving {
		ctx.After(16 * time.Millisecond)
	}
}

// selAxis reports whether an axis is a row or column selection — the shapes
// the toolbar serves. A whole-table selection is neither.
func selAxis(axis tablemodel.Axis) bool {
	return axis == tablemodel.Rows || axis == tablemodel.Columns
}

// axisToolbarAnchor is the selected span in window space, at window time:
// a column selection's visible width at the table's top edge, a row
// selection's own band at the table's left edge. buttons is the bar's rank —
// five on a column, two on a row — or zero when the selection has no span
// the viewport can hold.
func axisToolbarAnchor(item Table, sel tablemodel.Selection) (anchor ui.Rect, buttons int, ok bool) {
	if sel.First > sel.Last {
		return ui.Rect{}, 0, false
	}
	if sel.Axis == tablemodel.Columns {
		if sel.Last+1 >= len(item.Columns) {
			return ui.Rect{}, 0, false
		}
		left := max(item.Bounds.X, item.Bounds.X-item.HorizontalOffset+item.Columns[sel.First])
		right := min(item.Bounds.X+item.Viewport.W, item.Bounds.X-item.HorizontalOffset+item.Columns[sel.Last+1])
		if right <= left {
			return ui.Rect{}, 0, false
		}
		return ui.Rect{X: left, Y: item.Bounds.Y, W: right - left, H: item.Bounds.H}, axisToolbarButtonCount(item, sel), true
	}
	if sel.Axis == tablemodel.Rows {
		// The row bar stands at the table's true left edge, which a wide
		// table scrolled sideways has lost from view.
		if item.HorizontalOffset > 0 || sel.Last+1 >= len(item.Rows) {
			return ui.Rect{}, 0, false
		}
		width := min(item.Bounds.W, item.Viewport.W)
		if width <= 0 {
			return ui.Rect{}, 0, false
		}
		return ui.Rect{
			X: item.Bounds.X, Y: item.Bounds.Y + item.Rows[sel.First],
			W: width, H: item.Rows[sel.Last+1] - item.Rows[sel.First],
		}, axisToolbarButtonCount(item, sel), true
	}
	return ui.Rect{}, 0, false
}

// axisToolbarButtonCount is how many buttons the selection's bar carries:
// a column adds the alignment trio; a delete that would take the table's
// last column is left out, because the table's shape is not the toolbar's
// to remove. Rows are always deletable — the header's own delete is the
// transfer that promotes the first data row.
func axisToolbarButtonCount(item Table, sel tablemodel.Selection) int {
	n := 2 // clear, delete
	if sel.Axis == tablemodel.Columns {
		n += 3
		if axisDeleteGuarded(item, sel) {
			n--
		}
	}
	return n
}

// axisDeleteGuarded reports whether the selection deletes everything a
// table needs: a column selection covering every column would leave a
// table with no cells.
func axisDeleteGuarded(item Table, sel tablemodel.Selection) bool {
	return sel.Axis == tablemodel.Columns && sel.First == 0 && sel.Last >= len(item.Columns)-2
}

// axisToolbarButtons is the selection's toolbar, in row order.
func axisToolbarButtons(c Component, item Table, sel tablemodel.Selection) []floattoolbar.Button {
	buttons := []floattoolbar.Button{
		{
			ID: "clear", Icon: icons.Eraser(), Label: locales.EditorTableClearCells(),
			Run: func() {
				selection := sel
				_, _ = c.Dispatch(Action{Kind: ClearRegion, LineStart: item.LineStart, Selection: &selection})
				c.host.Focus()
			},
		},
	}
	if !axisDeleteGuarded(item, sel) {
		label, kind := locales.EditorDeleteColumn(), DeleteColumns
		if sel.Axis == tablemodel.Rows {
			label, kind = locales.EditorDeleteRow(), DeleteRows
		}
		buttons = append(buttons, floattoolbar.Button{
			ID: "delete", Icon: icons.Trash(), Label: label, Danger: true,
			Run: func() {
				// Rows are equal, the header included: a header-only
				// selection deletes row zero, the first data row promoting
				// into its place. A selection that reaches into the body
				// deletes those rows and keeps the header, the line the
				// table's own text cannot spare.
				if sel.Axis == tablemodel.Rows && sel.First == 0 && sel.Last == 0 {
					_, _ = c.Dispatch(Action{Kind: DeleteRows, LineStart: item.LineStart, First: 0, Last: 0})
					c.host.Focus()
					return
				}
				_, _ = c.Dispatch(Action{Kind: kind, LineStart: item.LineStart, First: max(sel.First, 1), Last: sel.Last})
				c.host.Focus()
			},
		})
	}
	if sel.Axis != tablemodel.Columns {
		return buttons
	}
	// Alignment is a column property, so the trio rides a column selection
	// and runs across every column the selection holds.
	alignment := []struct {
		id    string
		icon  *ui.SVG
		label string
		value tablemodel.Alignment
	}{
		{"align-left", icons.AlignLeft(), locales.EditorAlignLeft(), tablemodel.AlignmentLeft},
		{"align-center", icons.AlignCenter(), locales.EditorAlignCenter(), tablemodel.AlignmentCenter},
		{"align-right", icons.AlignRight(), locales.EditorAlignRight(), tablemodel.AlignmentRight},
	}
	trio := make([]floattoolbar.Button, 0, len(alignment))
	for _, a := range alignment {
		a := a
		trio = append(trio, floattoolbar.Button{
			ID: a.id, Icon: a.icon, Label: a.label,
			Run: func() {
				for col := sel.First; col <= sel.Last; col++ {
					_, _ = c.Dispatch(Action{Kind: AlignColumn, LineStart: item.LineStart, Focus: tablemodel.Cell{Row: 0, Col: col}, Alignment: a.value})
				}
				c.host.Focus()
			},
		})
	}
	return append(trio, buttons...)
}

// toolbarPhaseKey names one toolbar across frames for the host's clock: one
// clock, keyed by the table whose selection drives it.
func toolbarPhaseKey(scopeID uint64, lineStart int) string {
	return "toolbar:" + strconv.FormatUint(scopeID, 10) + ":" + strconv.Itoa(lineStart)
}

// toolbarElementKey is the bar's element identity: one bar per scope, so a
// selection moving within a table drives the same element.
type toolbarElementKey struct {
	scopeID uint64
}
