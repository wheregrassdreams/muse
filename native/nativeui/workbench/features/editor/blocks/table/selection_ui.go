package tableui

import (
	"image/color"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/table"
	"muse/locales"
	"muse/nativeui/workbench/framework/components/grip"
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
				c.paintHandleDrag(ctx, viewport, item, *frame.Drag, frame.ScrollY, frame.ScopeID, dark)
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
	}
}

func (c Component) selectionHandle(ctx *ui.Context, viewport ui.Rect, pointer ui.Point, frame Frame, item Table, axis table.Axis, index int, bounds ui.Rect, label string, textSize float32, accent ui.Color, dark bool) {
	ui.Overlay(ctx, func() {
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
		hot := (axis == table.Rows && hoverRow == index || axis == table.Columns && hoverCol == index) &&
			!ctx.HoverSuppressed()
		active := over && !ctx.HoverSuppressed()
		now := ctx.Now()
		since, growing := c.host.HandlePhase(handlePhaseKey(frame.ScopeID, item.LineStart, axis, index), active, now)
		grow := handleGrow(since, now, growing)
		// The strip shows whenever the pointer is in its row or column; it
		// only leaves once the pointer has gone and the growth has settled.
		if !hot && !over && grow <= 0 {
			return
		}
		if grow < 1 {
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

// handleGrow is how far the strip has grown into its plate: it opens over
// handleOpen when the pointer arrives and closes over handleClose after it
// leaves, so a sweep across the table does not leave marks behind.
func handleGrow(since, now time.Time, growing bool) float32 {
	if since.IsZero() {
		return 0
	}
	t := float32(now.Sub(since))
	if growing {
		return ui.EaseOut(min(max(t/float32(handleOpen), 0), 1))
	}
	return 1 - ui.EaseOut(min(max(t/float32(handleClose), 0), 1))
}

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func pointerForEvent(bounds, viewport ui.Rect, scrollY float32, event ui.InputEvent) Point {
	return Point{X: bounds.X + event.X - viewport.X, Y: bounds.Y + event.Y - viewport.Y + scrollY}
}

func visibleHandle(r, viewport ui.Rect) bool {
	return r.W > 0 && r.H > 0 && r.X+r.W > viewport.X && r.X < viewport.X+viewport.W && r.Y+r.H > viewport.Y && r.Y < viewport.Y+viewport.H
}

func (c Component) paintHandleDrag(ctx *ui.Context, viewport ui.Rect, item Table, drag DragPreview, scrollY float32, scopeID uint64, dark bool) {
	x, y := viewport.X+item.Bounds.X, viewport.Y+item.Bounds.Y-scrollY
	ctx.After(16 * time.Millisecond)
	ui.Overlay(ctx, func() {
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
				// A row or column is carried the way a block is: the table shows
				// where it would land, and nothing slides along a track. The
				// bar is the same marker the block drag drops with.
				if drag.Moving && (drag.Gap < drag.First || drag.Gap > drag.Last+1) {
					clip := ui.Rect{X: x - 2, Y: y - 2, W: item.Viewport.W + 4, H: item.Bounds.H + 4}
					p.Clip(clip, 0, func() {
						// The bar spans the table's visible width, or height,
						// so the gap reads across the whole table and not just
						// the cell under the pointer. Its box keeps the old
						// 4 DIP band, and the token centres the 2 DIP bar in it,
						// leaving the line where the drag would drop.
						bar := grip.Accent(p.Theme())
						if drag.Axis == table.Rows && drag.Gap >= 0 && drag.Gap < len(item.Rows) {
							grip.Bar(p, ui.Rect{X: x - 1, Y: y + item.Rows[drag.Gap] - 2, W: item.Viewport.W + 2, H: 4}, bar)
						} else if drag.Axis == table.Columns && drag.Gap >= 0 && drag.Gap < len(item.Columns) {
							grip.Bar(p, ui.Rect{X: x + item.Columns[drag.Gap] - item.HorizontalOffset - 2, Y: y - 1, W: 4, H: item.Bounds.H + 2}, bar)
						}
					})
				}
			})
		})
	})
}

func colorFromTheme(c color.RGBA) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}
