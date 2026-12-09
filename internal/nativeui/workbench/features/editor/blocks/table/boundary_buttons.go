package tableui

import (
	"strconv"

	"github.com/egoist/mygo/ui"
	table "github.com/wheregrassdreams/muse-editor/markdown/table"
	"github.com/wheregrassdreams/tarn/internal/i18n"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/components/icons"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/motion"
	"github.com/wheregrassdreams/tarn/internal/nativeui/workbench/framework/zlayers"
)

// The boundary marks are the handle mark at a table's corners: where a
// handle's trigger edge crosses a row or column line, a small accent point
// stands while the strip does. Under the pointer it grows into a circular
// button on the same clock — the strip's growth, the strip's alpha ramp —
// and the button inserts a row or column at that boundary: a column's pair
// reads as the vertical insert, a row's as the horizontal one.
//
// A mark belongs to its boundary line, not to the cell whose hover raised
// it: two neighbouring cells share the crossing between them, and the mark
// there is one element with one growth, so crossing the cells never makes
// it replay. Once grown, a mark answers to its own circle — the pointer
// stays on it even where the table's trigger cells have run out — and a
// mark the pointer is still standing on survives the hover that raised it
// being gone.
//
// The table's top-left corner is where the two pairs would meet, so it
// holds one mark instead of two: a point that grows into a pill of two
// tangent circles, the right one anchored on the corner as the vertical
// insert, the left one reaching leftward as the horizontal one. Each half
// of the pill takes its own press.

const (
	// dotRest is the resting dot's diameter: the strip's own thickness, so
	// the pair reads as the edge's ends rather than as two more controls.
	dotRest float32 = 3
	// buttonSize is the grown button's diameter — the mark's own hover
	// area, which it answers to once grown. It is the action rank's 24,
	// sized here rather than imported so the marks keep their own scale
	// even if the action rank moves.
	buttonSize float32 = 24
	// buttonIcon is the mark's side inside a grown button: the action
	// rank's icon size, which the circle is sized to carry.
	buttonIcon float32 = 14
	// buttonMinSpan is the narrowest column that still shows both marks.
	// Under it the pair's hit areas would overlap, and the leading one
	// alone still says where the insert goes.
	buttonMinSpan float32 = 24
)

// boundaryButtonKey names one mark across frames: the table, the axis, and
// the boundary line it stands on. Neighbouring cells share a boundary, so
// they share the mark — one element, one growth, no replay.
type boundaryButtonKey struct {
	scopeID   uint64
	lineStart int
	axis      table.Axis
	boundary  int
}

// boundaryCornerKey names the corner's single mark: the pill and each of
// its two hit halves.
type boundaryCornerKey struct {
	scopeID   uint64
	lineStart int
	left      bool
}

// boundaryMark is one standing mark: the boundary line it belongs to and
// where it stands, in window space.
type boundaryMark struct {
	boundary int
	center   ui.Point
}

// boundaryMarkAt is where the mark on one boundary line stands, in window
// space, clipped into the viewport like the strip is.
func boundaryMarkAt(item Table, axis table.Axis, boundary int, viewport ui.Rect, scrollY float32) (ui.Point, bool) {
	if axis == table.Columns {
		if boundary < 0 || boundary >= len(item.Columns) {
			return ui.Point{}, false
		}
		x := max(item.Bounds.X, item.Bounds.X-item.HorizontalOffset+item.Columns[boundary])
		x = min(x, item.Bounds.X+item.Viewport.W)
		p := ui.Point{X: viewport.X + x, Y: viewport.Y + item.Bounds.Y - scrollY}
		if p.X < viewport.X || p.X > viewport.X+viewport.W || p.Y < viewport.Y || p.Y > viewport.Y+viewport.H {
			return ui.Point{}, false
		}
		return p, true
	}
	// The row marks stand at the table's true left edge, which a wide table
	// scrolled sideways has lost from view — the row handles leave with it,
	// and their marks leave too.
	if item.HorizontalOffset > 0 || boundary < 0 || boundary >= len(item.Rows) {
		return ui.Point{}, false
	}
	return ui.Point{
		X: viewport.X + item.Bounds.X,
		Y: viewport.Y + item.Bounds.Y + item.Rows[boundary] - scrollY,
	}, true
}

// boundaryButtonCenters is where the pair of one axis hover stands, in
// window space, leading boundary first — on the crossings themselves. A
// column's pair sits where the column's two boundaries cross the table's
// top edge; a row's where its two boundaries cross the left edge. A span
// narrower than buttonMinSpan keeps only the leading mark.
func boundaryButtonCenters(item Table, axis table.Axis, index int, viewport ui.Rect, scrollY float32) []ui.Point {
	first, ok := boundaryMarkAt(item, axis, index, viewport, scrollY)
	if !ok {
		return nil
	}
	second, ok := boundaryMarkAt(item, axis, index+1, viewport, scrollY)
	if ok && abs(second.X-first.X) >= buttonMinSpan || axis == table.Rows && ok {
		return []ui.Point{first, second}
	}
	return []ui.Point{first}
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// boundaryInsertAction is what a mark's press performs: an insert at the
// boundary the mark stands on, as one caret-preserving transaction. A
// column's boundary inserts before that column; a row's inserts above the
// row it sits on — at the table's very top, that lands just under the
// header, the same line the header's own command uses.
func boundaryInsertAction(lineStart int, axis table.Axis, boundary int) Action {
	if axis == table.Columns {
		return Action{Kind: InsertColumnBefore, LineStart: lineStart, First: boundary}
	}
	return Action{Kind: InsertRowBefore, LineStart: lineStart, First: boundary}
}

// boundaryButtons draws one axis hover's pair. The marks share the
// selection handles' pass, so a drag already suppresses them by the time
// this runs.
func (c Component) boundaryButtons(ctx *ui.Context, viewport ui.Rect, pointer ui.Point, frame Frame, item Table, axis table.Axis, index int, accent ui.Color) {
	if index < 0 || index+2 > len(item.Columns) || index+2 > len(item.Rows) {
		return
	}
	centers := boundaryButtonCenters(item, axis, index, viewport, frame.ScrollY)
	if len(centers) == 0 {
		return
	}
	marks := make([]boundaryMark, len(centers))
	for i, center := range centers {
		marks[i] = boundaryMark{boundary: index + i, center: center}
	}
	c.boundaryPair(ctx, viewport, frame, item, axis, marks, accent)
}

// boundaryTrailing draws the trailing mark of the corner's two pairs: when
// the corner's pill stands, each pair still marks the boundary away from
// the corner.
func (c Component) boundaryTrailing(ctx *ui.Context, viewport ui.Rect, frame Frame, item Table, axis table.Axis, index int, accent ui.Color) {
	centers := boundaryButtonCenters(item, axis, index, viewport, frame.ScrollY)
	if len(centers) < 2 {
		return
	}
	c.boundaryPair(ctx, viewport, frame, item, axis, []boundaryMark{{boundary: index + 1, center: centers[1]}}, accent)
}

// boundaryPair draws the given marks of one boundary axis.
func (c Component) boundaryPair(ctx *ui.Context, viewport ui.Rect, frame Frame, item Table, axis table.Axis, marks []boundaryMark, accent ui.Color) {
	label, svg := i18n.EditorTableInsertVertical(), icons.BetweenVerticalStart()
	if axis == table.Rows {
		label, svg = i18n.EditorTableInsertHorizontal(), icons.BetweenHorizontalStart()
	}
	zlayers.Build(ctx, zlayers.BlockDecoration, func() {
		for _, mark := range marks {
			// The mark answers to its own circle: the hit area is the
			// grown button, not the table's trigger cell, so the pointer
			// keeps it from wherever on the button it stands.
			bounds := ui.Rect{X: mark.center.X - buttonSize/2, Y: mark.center.Y - buttonSize/2, W: buttonSize, H: buttonSize}
			el := ui.Box(ctx.Key(boundaryButtonKey{frame.ScopeID, item.LineStart, axis, mark.boundary})).Absolute().
				Left(bounds.X).Top(bounds.Y).Width(bounds.W).Height(bounds.H).
				Label(label).Tooltip(label).Cursor(ui.CursorPointer).
				HandleInput(func(event ui.InputEvent) bool {
					switch event.Kind {
					case ui.InputScroll:
						return c.host.MenuInput(item.LineStart, bounds, viewport, event)
					case ui.InputPointerDown:
						if event.Button != 0 {
							return false
						}
						_, _ = c.host.EdgeAction(boundaryInsertAction(item.LineStart, axis, mark.boundary))
						c.host.Focus()
						return true
					}
					return false
				})
			_, _, over := el.PointerPosition()
			target := HandleRest
			if over && !ctx.HoverSuppressed() {
				target = HandleExpanded
			}
			now := ctx.Now()
			key := boundaryButtonPhaseKey(frame.ScopeID, item.LineStart, axis, mark.boundary)
			since, from := c.host.HandlePhase(key, target, now)
			grow := handleGrow(since, from, target, now)
			// The strip's own pacing: a mark on its way somewhere asks for
			// the next frame; one at rest draws its one frame and stops.
			motion.Frame(ctx, target == HandleExpanded && grow < 1 || target == HandleRest && grow > 0)
			el.Draw(func(p *ui.Painter, r ui.Rect) {
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				// The dot and the button are the same mark at two sizes:
				// a point at rest, and what it swells into under the
				// pointer, round at every size it passes through.
				d := lerp(dotRest, buttonSize, grow)
				// Half-strength at rest, like the strip; growing firms it
				// up into the full accent.
				p.Fill(ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}, accent.Alpha(0.5+0.5*grow), d/2)
				if grow > handleGripAt {
					// The mark arrives with the strip's grip, in the grip's
					// ink: white on the accent, at the ramp's tail.
					ink := ui.RGBA(255, 255, 255, min((grow-handleGripAt)/(1-handleGripAt), 1))
					p.Icon(svg, ui.Rect{X: cx - buttonIcon/2, Y: cy - buttonIcon/2, W: buttonIcon, H: buttonIcon}, ink)
				}
			})
		}
	})
}

// boundaryCornerRect is the grown corner pill, in window space: height one
// circle, width two, the right cap centred on the corner it belongs to.
func boundaryCornerRect(item Table, viewport ui.Rect, scrollY float32) ui.Rect {
	cx := viewport.X + item.Bounds.X
	cy := viewport.Y + item.Bounds.Y - scrollY
	return ui.Rect{X: cx - buttonSize*3/2, Y: cy - buttonSize/2, W: 2 * buttonSize, H: buttonSize}
}

// boundaryCornerButton draws the corner's single mark: a point on the
// table's top-left corner that grows, under the pointer, into a pill of
// two tangent circles — the right one anchored on the corner as the
// vertical insert, the left one reaching leftward as the horizontal one.
// Each half of the pill takes its own press, with its own name.
func (c Component) boundaryCornerButton(ctx *ui.Context, viewport ui.Rect, frame Frame, item Table, accent ui.Color) {
	if item.HorizontalOffset > 0 {
		return
	}
	pill := boundaryCornerRect(item, viewport, frame.ScrollY)
	cx := pill.X + pill.W - buttonSize/2
	leftCap, rightCap := cx-buttonSize, cx
	zlayers.Build(ctx, zlayers.BlockDecoration, func() {
		// The pill paints on one element; the two halves take the presses
		// on their own, so each half carries its own name and its own
		// insert. Their hover is the painter's cue to grow, and the half
		// under the pointer is the cap that brightens.
		var hoverL, hoverR bool
		half := func(left bool, label string, action Action) {
			bounds := ui.Rect{X: pill.X, Y: pill.Y, W: buttonSize, H: buttonSize}
			if !left {
				bounds.X += buttonSize
			}
			el := ui.Box(ctx.Key(boundaryCornerKey{frame.ScopeID, item.LineStart, left})).Absolute().
				Left(bounds.X).Top(bounds.Y).Width(bounds.W).Height(bounds.H).
				Label(label).Tooltip(label).Cursor(ui.CursorPointer).
				HandleInput(func(event ui.InputEvent) bool {
					switch event.Kind {
					case ui.InputScroll:
						return c.host.MenuInput(item.LineStart, bounds, viewport, event)
					case ui.InputPointerDown:
						if event.Button != 0 {
							return false
						}
						_, _ = c.host.EdgeAction(action)
						c.host.Focus()
						return true
					}
					return false
				})
			if _, _, over := el.PointerPosition(); over {
				if left {
					hoverL = true
				} else {
					hoverR = true
				}
			}
		}
		// The left circle is the horizontal insert at the table's own top
		// boundary: a row before the header — every row a row, and the
		// domain shifts the header down. The right one is the vertical
		// insert at the boundary the corner belongs to: a column before
		// the first.
		half(true, i18n.EditorTableInsertHorizontal(), Action{Kind: InsertRowBefore, LineStart: item.LineStart, First: 0})
		half(false, i18n.EditorTableInsertVertical(), boundaryInsertAction(item.LineStart, table.Columns, 0))

		target := HandleRest
		if (hoverL || hoverR) && !ctx.HoverSuppressed() {
			target = HandleExpanded
		}
		now := ctx.Now()
		key := boundaryCornerPhaseKey(frame.ScopeID, item.LineStart)
		since, from := c.host.HandlePhase(key, target, now)
		grow := handleGrow(since, from, target, now)
		motion.Frame(ctx, target == HandleExpanded && grow < 1 || target == HandleRest && grow > 0)
		// The painter sits under the halves' input: it draws, they take
		// the presses.
		ui.Box(ctx.Key(boundaryCornerPaintKey{frame.ScopeID, item.LineStart})).Absolute().
			Left(pill.X).Top(pill.Y).Width(pill.W).Height(pill.H).
			IgnoreInput(true).
			Draw(func(p *ui.Painter, r ui.Rect) {
				cxp, cyp := r.X+r.W-buttonSize/2, r.Y+r.H/2
				// The dot and the pill are the same mark at two shapes: a
				// point on the corner at rest, and what it stretches into
				// under the pointer, full-rounded at every size it passes
				// through.
				dot := ui.Rect{X: cxp - dotRest/2, Y: cyp - dotRest/2, W: dotRest, H: dotRest}
				mark := ui.Rect{
					X: lerp(dot.X, pill.X, grow), Y: lerp(dot.Y, pill.Y, grow),
					W: lerp(dot.W, pill.W, grow), H: lerp(dot.H, pill.H, grow),
				}
				p.Fill(mark, accent.Alpha(0.5+0.5*grow), min(mark.W, mark.H)/2)
				if grow > handleGripAt {
					// The caps name themselves in the grip's ink: white on
					// the accent, the half under the pointer a step
					// brighter than its partner.
					base := float32(0.7)
					inkL := ui.RGBA(255, 255, 255, min(base+boolAlpha(hoverL), 1))
					inkR := ui.RGBA(255, 255, 255, min(base+boolAlpha(hoverR), 1))
					p.Icon(icons.BetweenHorizontalStart(), ui.Rect{X: leftCap - buttonIcon/2, Y: cyp - buttonIcon/2, W: buttonIcon, H: buttonIcon}, inkL)
					p.Icon(icons.BetweenVerticalStart(), ui.Rect{X: rightCap - buttonIcon/2, Y: cyp - buttonIcon/2, W: buttonIcon, H: buttonIcon}, inkR)
				}
			})
	})
}

// boolAlpha is the step a hovered half gains over its partner.
func boolAlpha(hovered bool) float32 {
	if hovered {
		return 0.3
	}
	return 0
}

// boundaryHeld keeps alive the mark the pointer is standing on when the
// table's trigger cells have run out — the pointer drifted off the page's
// cells while staying on a grown button, and the button is its own place.
// It reports whether a mark held the pointer, so the caller leaves the
// rest of the pair alone.
func (c Component) boundaryHeld(ctx *ui.Context, viewport ui.Rect, pointer ui.Point, frame Frame, item Table, accent ui.Color) bool {
	if item.HorizontalOffset > 0 {
		return false
	}
	wx, wy := viewport.X+pointer.X, viewport.Y+pointer.Y-frame.ScrollY
	// The corner pill holds its own pointer.
	if pill := boundaryCornerRect(item, viewport, frame.ScrollY); pill.Contains(wx, wy) {
		c.boundaryCornerButton(ctx, viewport, frame, item, accent)
		return true
	}
	// A top-edge crossing holds the pointer: that one mark stands alone.
	if near(wy, viewport.Y+item.Bounds.Y-frame.ScrollY) {
		for b := 0; b+1 < len(item.Columns); b++ {
			if center, ok := boundaryMarkAt(item, table.Columns, b, viewport, frame.ScrollY); ok && near(wx, center.X) {
				c.boundaryPair(ctx, viewport, frame, item, table.Columns, []boundaryMark{{boundary: b, center: center}}, accent)
				return true
			}
		}
	}
	// A left-edge crossing likewise.
	if near(wx, viewport.X+item.Bounds.X) {
		for b := 0; b+1 < len(item.Rows); b++ {
			if center, ok := boundaryMarkAt(item, table.Rows, b, viewport, frame.ScrollY); ok && near(wy, center.Y) {
				c.boundaryPair(ctx, viewport, frame, item, table.Rows, []boundaryMark{{boundary: b, center: center}}, accent)
				return true
			}
		}
	}
	return false
}

// near is the mark's own hold: the pointer is within its grown circle.
func near(a, b float32) bool {
	return abs(a-b) <= buttonSize/2
}

// boundaryCornerPaintKey names the corner mark's painter element.
type boundaryCornerPaintKey struct {
	scopeID   uint64
	lineStart int
}

// boundaryButtonPhaseKey names one mark's phase for the host's clock: the
// boundary line it stands on, so a mark keeps its growth across the cells
// that share it.
func boundaryButtonPhaseKey(scopeID uint64, lineStart int, axis table.Axis, boundary int) string {
	return handlePhaseKey(scopeID, lineStart, axis, boundary) + ":b" + strconv.Itoa(boundary)
}

// boundaryCornerPhaseKey names the corner mark's phase.
func boundaryCornerPhaseKey(scopeID uint64, lineStart int) string {
	return handlePhaseKey(scopeID, lineStart, table.Columns, 0) + ":corner"
}
