package tableui

import (
	"image/color"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/table"
	"muse/locales"
	"muse/nativeui/workbench/framework/components/grip"
	"muse/nativeui/workbench/framework/zlayers"
	tabletheme "muse/theme"
)

const (
	// handleReach is how far a handle's hit area reaches across the table's
	// edge: the strip is the target, and the pointer finds it from both sides.
	handleReach float32 = 9
	// handleOpen and handleClose time the strip growing into its plate and
	// shrinking back. The plate is mostly there before the grip dots arrive,
	// so the dots read as the mark's content, not as a second appearance.
	handleOpen    = 120 * time.Millisecond
	handleClose   = 180 * time.Millisecond
	handleFrame   = 16 * time.Millisecond
	handlePlateAt = 0.2
	handleGripAt  = 0.55
)

type tableHandleKey struct {
	scopeID   uint64
	lineStart int
	axis      table.Axis
	index     int
}

// SelectionHandles draws row and column selection affordances from an
// immutable frame. Pointer gestures are translated to typed actions; all
// editor/session state remains with the Host.
func (c Component) SelectionHandles(ctx *ui.Context, viewport ui.Rect, pointer ui.Point, frame Frame, textSize float32, accent ui.Color, dark bool) {
	if c.host == nil {
		return
	}
	for _, item := range frame.Tables {
		if len(item.Rows) < 2 || len(item.Columns) < 2 {
			continue
		}
		if frame.Drag != nil {
			if frame.Drag.LineStart == item.LineStart {
				c.paintHandleDrag(ctx, viewport, Point{X: pointer.X, Y: pointer.Y}, item, *frame.Drag, frame.ScrollY, frame.ScopeID, dark)
				// The handle is held, not dismissed: it stays in the hand at
				// full size while the band it carries follows the pointer.
				c.paintHeldHandle(ctx, viewport, pointer, item, *frame.Drag, frame.ScrollY, frame.ScopeID, dark)
			}
			continue
		}
		for row := 0; row+1 < len(item.Rows); row++ {
			if item.HorizontalOffset > 0 {
				continue // the table's true left edge is outside its viewport
			}
			// The strip is the handle's home: its hit area reaches across the
			// table's edge, so the pointer finds it from either side and no
			// control sits outside the table any more.
			r := ui.Rect{
				X: viewport.X + item.Bounds.X - handleReach,
				Y: viewport.Y + item.Bounds.Y + (item.Rows[row]+item.Rows[row+1])/2 - textSize*1.15/2 - frame.ScrollY,
				W: 2 * handleReach, H: textSize * 1.15,
			}
			if visibleHandle(r, viewport) {
				c.selectionHandle(ctx, viewport, pointer, frame, item, table.Rows, row, r, locales.EditorSelectRow(row+1), textSize, accent, dark)
			}
		}
		for col := 0; col+1 < len(item.Columns); col++ {
			left := max(item.Bounds.X, item.Bounds.X-item.HorizontalOffset+item.Columns[col])
			right := min(item.Bounds.X+item.Viewport.W, item.Bounds.X-item.HorizontalOffset+item.Columns[col+1])
			if right <= left {
				continue
			}
			r := ui.Rect{
				X: viewport.X + (left+right)/2 - handleReach - 6,
				Y: viewport.Y + item.Bounds.Y - handleReach - frame.ScrollY,
				W: 2*handleReach + 12, H: 2 * handleReach,
			}
			if visibleHandle(r, viewport) {
				c.selectionHandle(ctx, viewport, pointer, frame, item, table.Columns, col, r, locales.EditorSelectColumn(col+1), textSize, accent, dark)
			}
		}
		// The boundary marks ride the same pass as the strips they
		// accompany: a column hover raises the vertical insert's pair on
		// the top edge, a row hover the horizontal pair on the left edge.
		// In the corner cell the two pairs would meet, so the corner holds
		// one mark — the pill of two inserts — and both pairs' trailing
		// marks stand away from it. Past the trigger cells, a mark the
		// pointer still stands on keeps standing on its own.
		if hoverRow, hoverCol := HoverAxes(item, pointer); hoverRow >= 0 || hoverCol >= 0 {
			if hoverCol == 0 && hoverRow == 0 {
				c.boundaryCornerButton(ctx, viewport, frame, item, accent)
				c.boundaryTrailing(ctx, viewport, frame, item, table.Columns, 0, accent)
				c.boundaryTrailing(ctx, viewport, frame, item, table.Rows, 0, accent)
			} else if hoverCol >= 0 {
				c.boundaryButtons(ctx, viewport, pointer, frame, item, table.Columns, hoverCol, accent)
			} else {
				c.boundaryButtons(ctx, viewport, pointer, frame, item, table.Rows, hoverRow, accent)
			}
		} else if c.boundaryHeld(ctx, viewport, pointer, frame, item, accent) {
			// The mark the pointer stands on was drawn; nothing else to
			// raise.
		}
	}
}

func (c Component) selectionHandle(ctx *ui.Context, viewport ui.Rect, pointer ui.Point, frame Frame, item Table, axis table.Axis, index int, bounds ui.Rect, label string, textSize float32, accent ui.Color, dark bool) {
	zlayers.Build(ctx, zlayers.BlockDecoration, func() {
		el := ui.Box(ctx.Key(tableHandleKey{frame.ScopeID, item.LineStart, axis, index})).Absolute().Left(bounds.X).Top(bounds.Y).Width(bounds.W).Height(bounds.H).
			Label(label).Cursor(ui.CursorPointer).
			HandleInput(func(event ui.InputEvent) bool {
				switch event.Kind {
				case ui.InputScroll:
					return c.host.MenuInput(item.LineStart, bounds, viewport, event)
				case ui.InputPointerDown:
					if event.Button != 0 {
						return false
					}
					_, _ = c.Dispatch(Action{
						Kind: BeginHandleDrag, LineStart: item.LineStart, Axis: axis,
						HandleIndex: index, Extend: event.Mods&ui.Shift != 0,
						Pointer: pointerForEvent(bounds, viewport, frame.ScrollY, event),
					})
					c.host.Focus()
					return true
				case ui.InputPointerMove:
					if event.Button == 0 && frame.Drag != nil {
						_, _ = c.Dispatch(Action{Kind: MoveHandleDrag, LineStart: item.LineStart, Pointer: pointerForEvent(bounds, viewport, frame.ScrollY, event)})
						return true
					}
				case ui.InputPointerUp:
					if frame.Drag != nil {
						if !event.Canceled {
							_, _ = c.Dispatch(Action{Kind: MoveHandleDrag, LineStart: item.LineStart, Pointer: pointerForEvent(bounds, viewport, frame.ScrollY, event)})
						}
						_, _ = c.Dispatch(Action{Kind: FinishHandleDrag, LineStart: item.LineStart, Canceled: event.Canceled})
						return true
					}
				}
				return false
			})
		_, _, over := el.PointerPosition()
		// Two distances, two questions. The strip belongs to the pointer's
		// row or column and shows from anywhere in it, as it always did; the
		// plate it grows into is the pointer coming close to the strip itself.
		hoverRow, hoverCol := HoverAxes(item, pointer)
		resting := (axis == table.Rows && hoverRow == index || axis == table.Columns && hoverCol == index) &&
			!ctx.HoverSuppressed()
		active := over && !ctx.HoverSuppressed()
		now := ctx.Now()
		key := handlePhaseKey(frame.ScopeID, item.LineStart, axis, index)
		// The resting state is read before the animation is chosen: the
		// pointer's position now says whether a bar will be left behind. Only
		// a handle with a bar to return to makes the shrink pass; one whose
		// resting position shows no bar has nowhere to shrink to and goes in
		// a single step. Leaving the window or a scroll region reads the same
		// way, because the pointer is outside the bar's trigger area there.
		target := HandleExpanded
		if !active {
			switch handleExitFor(resting, c.host.HandleGrowth(key, now) > 0) {
			case handleShrink, handleStay:
				target = HandleRest
			default:
				target = HandleHidden
			}
		}
		since, from := c.host.HandlePhase(key, target, now)
		if target == HandleHidden {
			return
		}
		grow := handleGrow(since, from, target, now)
		// Only a mark that is on its way somewhere asks for the next frame; a
		// strip at rest and a settled plate draw their one frame and stop.
		if target == HandleExpanded && grow < 1 || target == HandleRest && grow > 0 {
			ctx.After(handleFrame)
		}
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			// The mark is the strip's own colour: what grows is the accent
			// line, so the plate it becomes stays accent and only the dots
			// arrive on top of it.
			ink := ui.RGBA(255, 255, 255, 1)
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			// The strip and the plate are the same mark at two sizes: the
			// strip lies along the table's edge, the plate is what it becomes.
			var strip, plate ui.Rect
			var orient grip.Axis
			if axis == table.Rows {
				strip = ui.Rect{X: cx - 1.5, Y: cy - 9, W: 3, H: 18}
				plate = ui.Rect{X: cx - 5, Y: cy - 12, W: 10, H: 24}
				orient = grip.Vertical
			} else {
				strip = ui.Rect{X: cx - 10, Y: cy - 1.5, W: 20, H: 3}
				plate = ui.Rect{X: cx - 12, Y: cy - 5, W: 24, H: 10}
				orient = grip.Horizontal
			}
			mark := ui.Rect{
				X: lerp(strip.X, plate.X, grow), Y: lerp(strip.Y, plate.Y, grow),
				W: lerp(strip.W, plate.W, grow), H: lerp(strip.H, plate.H, grow),
			}
			// The strip is half-strength at rest; growing firms it up, so the
			// plate reads as the same mark, denser. The plate is fully rounded
			// at every size it passes through: the mark swells into a pill
			// rather than a rectangle with softened corners.
			p.Fill(mark, accent.Alpha(0.5+0.5*grow), min(mark.W, mark.H)/2)
			if grow > handleGripAt {
				grip.Grip(p, mark, orient, ink)
			}
		})
	})
}

// handlePhaseKey names one handle across frames for the host's clock.
func handlePhaseKey(scopeID uint64, lineStart int, axis table.Axis, index int) string {
	return strconv.FormatUint(scopeID, 10) + ":" + strconv.Itoa(lineStart) + ":" +
		strconv.Itoa(int(axis)) + ":" + strconv.Itoa(index)
}

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func pointerForEvent(bounds, viewport ui.Rect, scrollY float32, event ui.InputEvent) Point {
	return Point{X: bounds.X + event.X - viewport.X, Y: bounds.Y + event.Y - viewport.Y + scrollY}
}

func visibleHandle(r, viewport ui.Rect) bool {
	return r.W > 0 && r.H > 0 && r.X+r.W > viewport.X && r.X < viewport.X+viewport.W && r.Y+r.H > viewport.Y && r.Y < viewport.Y+viewport.H
}

func (c Component) paintHandleDrag(ctx *ui.Context, viewport ui.Rect, pointer Point, item Table, drag DragPreview, scrollY float32, scopeID uint64, dark bool) {
	x, y := viewport.X+item.Bounds.X, viewport.Y+item.Bounds.Y-scrollY
	ctx.After(16 * time.Millisecond)
	zlayers.Build(ctx, zlayers.BlockDecoration, func() {
		ui.Box(ctx.Key(tableHandleKey{scopeID, item.LineStart, drag.Axis, drag.Index})).Absolute().Left(viewport.X).Top(viewport.Y).Width(viewport.W).Height(viewport.H).
			HandleInput(func(event ui.InputEvent) bool {
				switch event.Kind {
				case ui.InputPointerMove:
					if event.Button == 0 {
						_, _ = c.Dispatch(Action{Kind: MoveHandleDrag, LineStart: item.LineStart, Pointer: Point{X: event.X, Y: event.Y + scrollY}})
						return true
					}
				case ui.InputPointerUp:
					if event.Button == 0 {
						if !event.Canceled {
							_, _ = c.Dispatch(Action{Kind: MoveHandleDrag, LineStart: item.LineStart, Pointer: Point{X: event.X, Y: event.Y + scrollY}})
						}
						_, _ = c.Dispatch(Action{Kind: FinishHandleDrag, LineStart: item.LineStart, Canceled: event.Canceled})
						return true
					}
				}
				return false
			}).Draw(func(p *ui.Painter, _ ui.Rect) {
			p.Clip(viewport, 0, func() {
				// The carried rows or columns fade under the page, exactly as a
				// carried block does: the table reads as missing that band,
				// which is what says it has been picked up.
				if band, ok := dragBand(item, drag, x, y); ok {
					p.Fill(band, tabletheme.Paper(dark).Alpha(handleDragFadeAlpha), 0)
				}
			})
		})
		// The band itself follows the hand, ghosted, exactly as a carried block
		// does: the pixels are the host's, the place is the pointer's.
		if drag.Ghost != nil && drag.GhostW > 0 && drag.GhostH > 0 {
			// The pointer arrives in document space (it is what the cell hit
			// test reads), so the page's scroll comes off once, in the
			// origin, where the overlay is placed in window space.
			gx, gy := draggedGhostOrigin(viewport, pointer, item, drag, scrollY)
			ghost, gw, gh := drag.Ghost, drag.GhostW, drag.GhostH
			zlayers.Build(ctx, zlayers.BlockDecoration, func() {
				ui.Box(ctx.Key(tableGhostKey{scopeID, item.LineStart})).Absolute().Left(gx).Top(gy).
					Width(gw).Height(gh).Opacity(handleGhostAlpha).IgnoreInput(true).
					Draw(func(p *ui.Painter, box ui.Rect) {
						p.ImageRegion(ghost.Bitmap(), ui.Rect{W: gw, H: gh}, box, ui.ImageOptions{})
					})
			})
		}
		// The landing bar is the block drag's bar, motion included: it slides
		// to the gap it would drop into and lights the page under it.
		if bar, ok := dragBarRect(item, drag, x, y); ok {
			el := ui.Box(ctx.Key(tableDragBarKey{scopeID, item.LineStart, drag.Axis})).Absolute().
				Width(bar.W).Height(bar.H).IgnoreInput(true)
			el.Left(el.AnimateTo("x", bar.X, grip.BarMotion))
			el.Top(el.AnimateTo("y", bar.Y, grip.BarMotion))
			el.Draw(func(p *ui.Painter, box ui.Rect) {
				accent := grip.Accent(p.Theme())
				line := ui.Rect{X: box.X, Y: box.Y + (box.H-grip.BarThickness)/2, W: box.W, H: grip.BarThickness}
				p.Shadow(line, grip.BarThickness/2, 0, 0, 10, 0, accent.Alpha(0.45))
				grip.Bar(p, box, accent)
			})
		}
	})
}

// paintHeldHandle keeps the handle under the pointer for as long as the drag
// runs. A press that made a grip vanish would read as a click that swallowed
// its own affordance; held, the plate is what the hand is holding.
func (c Component) paintHeldHandle(ctx *ui.Context, viewport ui.Rect, pointer ui.Point, item Table, drag DragPreview, scrollY float32, scopeID uint64, dark bool) {
	// The plate stays on the edge it grew from: it slides along the table's
	// own border with the hand instead of drifting to wherever inside the
	// strip the press happened to land.
	var plate ui.Rect
	axis := grip.Vertical
	if drag.Axis == table.Rows {
		x := viewport.X + item.Bounds.X
		plate = ui.Rect{X: x - 5, Y: viewport.Y + pointer.Y - scrollY - 12, W: 10, H: 24}
	} else {
		y := viewport.Y + item.Bounds.Y - scrollY
		plate = ui.Rect{X: viewport.X + pointer.X - 12, Y: y - 5, W: 24, H: 10}
		axis = grip.Horizontal
	}
	accent := ctx.Theme().Accent
	zlayers.Build(ctx, zlayers.BlockDecoration, func() {
		ui.Box(ctx.Key(tableHeldKey{scopeID, item.LineStart})).Absolute().
			Left(plate.X).Top(plate.Y).Width(plate.W).Height(plate.H).IgnoreInput(true).
			Draw(func(p *ui.Painter, box ui.Rect) {
				p.Fill(box, accent, min(box.W, box.H)/2)
				grip.Grip(p, box, axis, ui.RGBA(255, 255, 255, 1))
			})
	})
}

// dragGrabOffset is where the press landed inside the band, in the component's
// coordinates, so the ghost can keep it under the pointer.
func dragGrabOffset(item Table, drag DragPreview) (dx, dy float32, ok bool) {
	if drag.Axis == table.Rows {
		if drag.First < 0 || drag.First >= len(item.Rows) {
			return 0, 0, false
		}
		return drag.StartX - item.Bounds.X, drag.StartY - (item.Bounds.Y + item.Rows[drag.First]), true
	}
	if drag.First < 0 || drag.First >= len(item.Columns) {
		return 0, 0, false
	}
	return drag.StartX - (item.Bounds.X + item.Columns[drag.First] - item.HorizontalOffset), drag.StartY - item.Bounds.Y, true
}

// draggedGhostOrigin is where the carried band's ghost stands, in window
// space. The ghost keeps the press's place under the pointer, as a block
// drag's does. A band can be larger than the viewport it is carried over — a
// whole column is as tall as its table — and clamping such a ghost into the
// viewport would collapse its position onto an edge, so an axis that does not
// fit is left unclamped and allowed to overflow the page, following the same
// overflow rule the table itself follows.
func draggedGhostOrigin(viewport ui.Rect, pointer Point, item Table, drag DragPreview, scrollY float32) (gx, gy float32) {
	dx, dy := handleGhostOffsetX, handleGhostOffsetY
	if grabX, grabY, ok := dragGrabOffset(item, drag); ok {
		dx, dy = grabX, grabY
	}
	// The pointer arrives in document space, so the page's scroll comes off
	// once, here, where the ghost is placed in window space.
	gx = viewport.X + pointer.X - dx
	gy = viewport.Y + pointer.Y - scrollY - dy
	if drag.GhostW <= viewport.W-2*handleGhostInset {
		gx = min(max(gx, viewport.X+handleGhostInset), viewport.X+viewport.W-drag.GhostW-handleGhostInset)
	}
	if drag.GhostH <= viewport.H-2*handleGhostInset {
		gy = min(max(gy, viewport.Y+handleGhostInset), viewport.Y+viewport.H-drag.GhostH-handleGhostInset)
	}
	return gx, gy
}

// tableHeldKey keys the plate a drag keeps in its hand.
type tableHeldKey struct {
	scopeID   uint64
	lineStart int
}

// The carried band's ghost keeps the block drag's reading: a little clear of
// the pointer, at the same strength.
const (
	handleGhostOffsetX float32 = 18
	handleGhostOffsetY float32 = 16
	handleGhostAlpha   float32 = 0.6
	// handleGhostInset is the margin a ghost that fits keeps inside the
	// viewport; one that does not fit is not clamped at all (see
	// draggedGhostOrigin).
	handleGhostInset float32 = 8
)

// tableGhostKey keys a drag's floating copy of the band it carries.
type tableGhostKey struct {
	scopeID   uint64
	lineStart int
}

// handleDragFadeAlpha is how much of the page covers the rows or columns a
// drag carries: the block drag's own value, so both reads as the same gesture.
const handleDragFadeAlpha float32 = 0.55

// tableDragBarKey keys a drag's landing bar so its slide follows the gap.
type tableDragBarKey struct {
	scopeID   uint64
	lineStart int
	axis      table.Axis
}

// dragBand is the rows or columns a drag carries, in table coordinates.
func dragBand(item Table, drag DragPreview, x, y float32) (ui.Rect, bool) {
	if drag.First < 0 || drag.Last < drag.First {
		return ui.Rect{}, false
	}
	if drag.Axis == table.Rows {
		if drag.Last+1 >= len(item.Rows) {
			return ui.Rect{}, false
		}
		return ui.Rect{X: x, Y: y + item.Rows[drag.First], W: item.Viewport.W, H: item.Rows[drag.Last+1] - item.Rows[drag.First]}, true
	}
	if drag.Last+1 >= len(item.Columns) {
		return ui.Rect{}, false
	}
	left := x + item.Columns[drag.First] - item.HorizontalOffset
	return ui.Rect{X: left, Y: y, W: item.Columns[drag.Last+1] - item.Columns[drag.First], H: item.Bounds.H}, true
}

// dragBarRect is where the landing bar stands: the gap the drag would drop
// into, across the whole table so it reads as the table's own boundary.
func dragBarRect(item Table, drag DragPreview, x, y float32) (ui.Rect, bool) {
	// The bar marks a move: a gap inside the band's own place would drop it
	// where it already is, so nothing is drawn.
	if !drag.Moving || (drag.Gap >= drag.First && drag.Gap <= drag.Last+1) {
		return ui.Rect{}, false
	}
	if drag.Axis == table.Rows && drag.Gap >= 0 && drag.Gap < len(item.Rows) {
		return ui.Rect{X: x - 1, Y: y + item.Rows[drag.Gap] - 2, W: item.Viewport.W + 2, H: 4}, true
	}
	if drag.Axis == table.Columns && drag.Gap >= 0 && drag.Gap < len(item.Columns) {
		return ui.Rect{X: x + item.Columns[drag.Gap] - item.HorizontalOffset - 2, Y: y - 1, W: 4, H: item.Bounds.H + 2}, true
	}
	return ui.Rect{}, false
}

func colorFromTheme(c color.RGBA) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}
