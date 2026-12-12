package tableui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/editor/dragghost"
	"github.com/wheregrassdreams/tarn/internal/editor/floattoolbar"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/ui/edgefade"
	"github.com/wheregrassdreams/tarn/internal/ui/icons"
	"github.com/wheregrassdreams/tarn/internal/ui/motion"
	tabletheme "github.com/wheregrassdreams/tarn/internal/ui/theme"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/grip"
	"github.com/wheregrassdreams/tarn/internal/ui/widgets/reveal"
	"github.com/wheregrassdreams/tarn/internal/ui/zlayers"
	"image/color"
	"strconv"
	"time"
)

// Package tableui owns the editor's table interaction contract. It receives
// immutable geometry snapshots and sends typed table actions to its host; it
// never retains an editor, parser leaf, or mutable renderer object.

// Host supplies a borrowed visible frame and applies typed table actions.
// Implementations translate between UI geometry, editor state, and the table
// domain Controller. Frame slices must remain immutable until the current
// draw/input operation returns; the component does not copy them.
type Host interface {
	Frame() Frame
	Dispatch(Action) (Result, error)
	// EdgeAction applies an edge insertion while preserving the document caret
	// as one host transaction.
	EdgeAction(Action) (Result, error)
	Focus()
	MenuInput(lineStart int, button, viewport ui.Rect, event ui.InputEvent) bool
	// HandleGrowth is how far a handle is grown right now, in [0,1], without
	// changing where it is heading. The view reads the resting shape before it
	// chooses a transition: a handle only shrinks into a bar that its resting
	// position still shows.
	HandleGrowth(key string, now time.Time) float32
	// HandlePhase points a handle at target and reports when the phase began
	// and the growth it began from. A zero since means the target is already
	// reached and from is its value; HandleHidden forgets the handle. The
	// component keeps no state between frames, so the host owns the clock.
	HandlePhase(key string, target HandleTarget, now time.Time) (time.Time, float32)
	// ToolbarPhase points the axis toolbar at shown/not. The view passes the
	// bar it would draw; the host's clock answers with the place to draw at,
	// the veil to draw it with, and whether the motion asks for another
	// frame. A dismissed toolbar fades out as the bar it was last shown
	// with — its selection is already gone by then — so the host keeps that
	// bar and hands it back through ToolbarBar.
	ToolbarPhase(key string, target ui.Rect, shown bool, bar floattoolbar.Model, now time.Time, still bool) (ui.Rect, float32, bool)
	// ToolbarBar is the bar the toolbar was last shown with.
	ToolbarBar() floattoolbar.Model
	// InsertMark is the boundary insert pair a strip's click left standing
	// on one table, as the axis and boundary hover it was raised on. A
	// strip's press raises it; an insert or a new drag spends it.
	InsertMark(lineStart int) (axis tablemodel.Axis, index int, ok bool)
	// ClearInsertMark spends the pair.
	ClearInsertMark()
}

// Component is the feature-owned UI entry point over the host contract.
type Component struct{ host Host }

func New(host Host) Component { return Component{host: host} }

func (c Component) Frame() Frame {
	if c.host == nil {
		return Frame{}
	}
	return c.host.Frame()
}

func (c Component) Dispatch(action Action) (Result, error) {
	if c.host == nil {
		return Result{}, ErrHostUnavailable
	}
	return c.host.Dispatch(action)
}

// EdgesView presents table-edge controls from a detached viewport snapshot.
// The host preserves the document caret when a control inserts a row/column.
func (c Component) EdgesView(viewport ui.Rect, pointer ui.Point, frame Frame, dark bool) {
	ctx := ui.Current()
	if c.host == nil {
		return
	}
	for _, table := range frame.Tables {
		if len(table.Rows) == 0 || table.Bounds.H <= 0 {
			continue
		}
		// Edge controls follow the visible table content. In particular, the
		// trailing edge moves into the viewport as a wide table scrolls, which
		// keeps the add-column affordance reachable at the exposed right edge.
		x, y := viewport.X+table.Bounds.X-table.HorizontalOffset, viewport.Y+table.Bounds.Y-frame.ScrollY
		width, height := table.Bounds.W, table.Rows[len(table.Rows)-1]
		for _, column := range []bool{false, true} {
			bounds := ui.Rect{X: x, Y: y + height - 6, W: width, H: 24}
			label := i18n.EditorAddRowBelow()
			if column {
				if x+width > viewport.X+table.Bounds.X+table.Viewport.W+1 {
					continue
				}
				bounds = ui.Rect{X: x + width - 6, Y: y, W: 24, H: height}
				label = i18n.EditorAddColumnRight()
			}
			trigger := bounds
			if column {
				bounds.X += 10
				bounds.W -= 10
			} else {
				bounds.Y += 10
				bounds.H -= 10
				right := min(bounds.X+bounds.W, viewport.X+table.Bounds.X+table.Viewport.W)
				bounds.X = max(bounds.X, viewport.X+table.Bounds.X)
				bounds.W = right - bounds.X
			}
			right, bottom := min(bounds.X+bounds.W, viewport.X+viewport.W), min(bounds.Y+bounds.H, viewport.Y+viewport.H)
			bounds.X, bounds.Y = max(bounds.X, viewport.X), max(bounds.Y, viewport.Y)
			bounds.W, bounds.H = right-bounds.X, bottom-bounds.Y
			if bounds.W <= 0 || bounds.H <= 0 {
				continue
			}
			lineStart, controlBounds, hitBounds := table.LineStart, bounds, trigger
			zlayers.Build(zlayers.BlockDecoration, func() {
				// TODO(mygo 1.0): .Left(controlBounds.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(controlBounds.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(controlBounds.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(controlBounds.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
				el := ui.Box().Key(edgeKey{frame.ScopeID, lineStart, column}).Style(s.Position(s.Absolute), s.Left(controlBounds.X), s.Top(controlBounds.Y), s.Width(controlBounds.W), s.Height(controlBounds.H), s.Cursor(s.CursorPointer)).Label(label).Tooltip(label).
					HandleInput(func(event ui.InputEvent) bool { return c.host.MenuInput(lineStart, controlBounds, viewport, event) })
				// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
				_, _, over := el.PointerPosition()
				near := hitBounds.Contains(viewport.X+pointer.X, viewport.Y+pointer.Y-frame.ScrollY)
				// A drag's pointer still fills a box, but it is not a hover:
				// the plate stays dark while something is dragged past it.
				// TODO(mygo 1.0): c.HoverSuppressed is not in 1.0's *ui.Context
				shown := (over || near) && !ctx.HoverSuppressed()
				background, _ := tableControlColors(dark)
				// The plus is a control mark, so it takes the family's quiet
				// glyph ink rather than the table furniture's lighter tone
				// (which measures under the 3:1 non-text floor on the plate).
				ink := tabletheme.SidebarIconQuiet(dark)
				if shown {
					// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
					ctx.After(40 * time.Millisecond)
					el.Draw(func(p *ui.Painter, r ui.Rect) {
						p.Fill(r, background, min(r.W, r.H)/2)
					})
				}
				// The plus is the family's registered mark at 2.0, not two
				// hand-drawn rects: 12 DIP is Lucide's own weight on the grid.
				el.Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center)).IgnoreInput(true).Children(func() {
						icon := ui.Icon(icons.PlusMark()).Style(s.Width(12), s.Height(12), s.TextColor(ink))
						reveal.Control(icon, shown)
					})
				})
				el.OnClick(func() {
					kind := AddRow
					if column {
						kind = AddColumn
					}
					_, _ = c.host.EdgeAction(Action{Kind: kind, LineStart: lineStart})
					c.host.Focus()
				})
			})
		}
	}
}

// OverflowFade marks each wide table's cut side: the page's paper thins where
// more columns continue, and only there. The table scrolls sideways inside the
// page, so the fades are horizontal and the page's own scrollbar (which runs
// vertically) is never crossed.
func (c Component) OverflowFade(viewport ui.Rect, frame Frame, dark bool) {
	if c.host == nil {
		return
	}
	for _, table := range frame.Tables {
		if len(table.Columns) < 2 || table.Viewport.W <= 0 || table.Bounds.H <= 0 {
			continue
		}
		contentW := table.Columns[len(table.Columns)-1]
		overflow := contentW > table.Viewport.W+0.5
		left, right := edgefade.Cut(table.HorizontalOffset, contentW-table.Viewport.W, overflow)
		if !left && !right {
			continue
		}
		top := viewport.Y + table.Bounds.Y - frame.ScrollY
		bottom := min(top+table.Bounds.H, viewport.Y+viewport.H)
		top = max(top, viewport.Y)
		if bottom-top <= 0 {
			continue
		}
		box := ui.Rect{X: viewport.X + table.Bounds.X, Y: top, W: table.Viewport.W, H: bottom - top}
		fade := edgefade.Fade{
			Edges: edgefade.Edges{Left: left, Right: right},
			Reach: tableFadeReach,
			Tint:  tabletheme.Paper(dark),
		}
		// The band is content: clipping it inside the table's own edge is what
		// keeps the border and the rounded corners on the cut side.
		fade.Clip, fade.ClipRadius = render.ContentClip(box, render.TableRadius, render.TableBorder)
		zlayers.Build(zlayers.BlockScrollEdge, func() {
			edgefade.Show(box, fade)
		})
	}
}

// tableFadeReach is a shallow band: a table's own edge is close to the text it
// cuts, and a deeper fade would read as a shadow over the cells.
const tableFadeReach float32 = 16

type edgeKey struct {
	scopeID   uint64
	lineStart int
	column    bool
}

// Frame contains detached table geometry for one presentation pass. The Host
// creates the snapshot once and callers may borrow its slices until rendering
// and input dispatch for that pass finish. Pixel values are backend-neutral.
type Frame struct {
	Tables  []Table
	ScrollY float32
	ScopeID uint64
	Drag    *DragPreview
	// Sel is the editor's active table selection, canonical cell endpoints
	// included, as the axis toolbar reads it. Nil when no table selection
	// stands; a cell rectangle never promotes here — the toolbar is a row
	// and column affordance.
	Sel *tablemodel.Selection
}

// DragPreview is the value-only presentation of an active handle drag. The
// editor host owns the session and revision checks; tableui only paints it.
type DragPreview struct {
	// DragImage is the carried band's own pixels, taken once by the host, and the
	// size they show at. It rides beside the pointer, as a block drag's does.
	DragImage    *ui.Canvas
	DragW, DragH float32
	LineStart    int
	Axis         tablemodel.Axis
	First, Last  int
	Index, Gap   int
	Position     float32
	// StartX and StartY are where the press landed, in the component's own
	// coordinates: the ghost keeps that point under the pointer, so the band is
	// carried by the place it was grabbed.
	StartX, StartY float32
	Moving         bool
}

type Table struct {
	LineStart        int
	Bounds           Rect
	Viewport         Rect
	Columns          []float32
	Rows             []float32
	CellCounts       []int
	HorizontalOffset float32
	Alignments       []tablemodel.Alignment
}

type Rect struct{ X, Y, W, H float32 }

// CellAtPoint resolves a pointer within a table's local row/column grid.
// Columns and Rows contain ordered leading edges, including the trailing edge.
func CellAtPoint(frame Table, pointX, pointY float32) (tablemodel.Cell, bool) {
	if len(frame.Columns) < 2 || len(frame.Rows) < 2 {
		return tablemodel.Cell{}, false
	}
	x, y := pointX-frame.Bounds.X, pointY-frame.Bounds.Y
	if x < 0 || x >= frame.Viewport.W || y < 0 || y >= frame.Bounds.H {
		return tablemodel.Cell{}, false
	}
	x += frame.HorizontalOffset
	col := ColumnAtPoint(frame.Columns, x)
	row := RowAtPoint(frame.Rows, y)
	if row < 0 || col < 0 || row >= len(frame.CellCounts) || col >= frame.CellCounts[row] {
		return tablemodel.Cell{}, false
	}
	return tablemodel.Cell{Row: row, Col: col}, true
}

// RowAtPoint maps a local Y coordinate to the row whose vertical interval
// contains it. Edges include the trailing table boundary.
func RowAtPoint(edges []float32, y float32) int {
	for i := 0; i+1 < len(edges); i++ {
		if y < edges[i+1] {
			return i
		}
	}
	return max(len(edges)-2, 0)
}

// ColumnAtPoint maps a local X coordinate to the column whose horizontal
// interval contains it. Edges include the trailing table boundary.
func ColumnAtPoint(edges []float32, x float32) int {
	for i := 0; i+1 < len(edges); i++ {
		if x < edges[i+1] {
			return i
		}
	}
	return max(len(edges)-2, 0)
}

// HoverAxes reports the row/column handle at the exposed top and left edges.
func HoverAxes(frame Table, pointer ui.Point) (row, col int) {
	row, col = -1, -1
	cell, ok := CellAtPoint(frame, pointer.X, pointer.Y)
	if !ok {
		return row, col
	}
	if cell.Col == 0 && frame.HorizontalOffset == 0 {
		row = cell.Row
	}
	if cell.Row == 0 {
		col = cell.Col
	}
	return row, col
}

// CellMenus renders table-local alignment controls from immutable geometry.
// The callback surface only emits typed actions; it never receives an Editor.
func (c Component) CellMenus(viewport ui.Rect, pointer ui.Point, frame Frame, dark bool) {
	ctx := ui.Current()
	if c.host == nil {
		return
	}
	for _, table := range frame.Tables {
		if len(table.Rows) < 2 || len(table.Columns) < 2 {
			continue
		}
		for row := 0; row+1 < len(table.Rows); row++ {
			columns := len(table.Columns) - 1
			if row < len(table.CellCounts) && table.CellCounts[row] < columns {
				columns = table.CellCounts[row]
			}
			for col := 0; col < columns; col++ {
				right := table.Bounds.X - table.HorizontalOffset + table.Columns[col+1]
				if right > table.Bounds.X+table.Viewport.W || right-12 < table.Bounds.X {
					continue
				}
				top := table.Bounds.Y + table.Rows[row] - frame.ScrollY
				bottom := table.Bounds.Y + table.Rows[row+1] - frame.ScrollY
				r := ui.Rect{X: viewport.X + right - 12, Y: viewport.Y + (top+bottom)/2 - 12, W: 12, H: 24}
				if r.Y+r.H < viewport.Y || r.Y > viewport.Y+viewport.H {
					continue
				}
				zlayers.Build(zlayers.BlockToolbar, func() {
					// TODO(mygo 1.0): .Left(r.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Top(r.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Width(r.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Height(r.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					button := ui.ButtonBase().Key(cellMenuKey{frame.ScopeID, table.LineStart, row, col}).Style(s.Position(s.Absolute), s.Left(r.X), s.Top(r.Y), s.Width(r.W), s.Height(r.H), s.Padding(0), s.Radius(5)).
						Label(i18n.EditorTableCellAlignment(row+1, col+1)).Tooltip(i18n.EditorTableColumnAlignment())
					// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
					button.HandleInput(func(event ui.InputEvent) bool {
						return c.host.MenuInput(table.LineStart, r, viewport, event)
					})
					button.Menu(func(menu *ui.Menu) {
						alignment := tablemodel.AlignmentNone
						if col < len(table.Alignments) {
							alignment = table.Alignments[col]
						}
						items := []struct {
							label string
							value tablemodel.Alignment
						}{{i18n.EditorAlignLeftColumn(), tablemodel.AlignmentLeft}, {i18n.EditorAlignCenterColumn(), tablemodel.AlignmentCenter}, {i18n.EditorAlignRightColumn(), tablemodel.AlignmentRight}}
						for _, item := range items {
							checked := alignment == item.value || item.value == tablemodel.AlignmentLeft && alignment == tablemodel.AlignmentNone
							menu.Item(item.label).Checked(checked).OnClick(func() {
								_, _ = c.Dispatch(Action{Kind: AlignColumn, LineStart: table.LineStart, Focus: tablemodel.Cell{Row: row, Col: col}, Alignment: item.value})
							})
						}
					})
					hoverCell, inside := CellAtPoint(table, pointer.X, pointer.Y)
					hot := inside && hoverCell.Row == row && hoverCell.Col == col
					// The kebab is a proximity mark too, so a drag passing
					// takes the hover with it.
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					// TODO(mygo 1.0): c.HoverSuppressed is not in 1.0's *ui.Context
					if (button.Hovered() || hot) && !ctx.HoverSuppressed() {
						// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
						ctx.After(40 * time.Millisecond)
						button.Draw(func(p *ui.Painter, bounds ui.Rect) {
							background, ink := tableControlColors(dark)
							// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
							if button.Hovered() {
								p.Fill(bounds, background, 5)
							}
							cellMenuDots(p, bounds, ink)
						})
					}
				})
			}
		}
	}
}

type cellMenuKey struct {
	ScopeID                uint64
	LineStart, Row, Column int
}

// cellMenuDots paints the cell menu's kebab: three dots in a column. Six dots
// would read as the grip that drags a row or column; this button opens a menu,
// so it uses the same dot size on one axis instead of the grip's grid.
func cellMenuDots(p *ui.Painter, box ui.Rect, ink s.Color) {
	const (
		dot  float32 = 2
		step float32 = 4
	)
	cx, cy := box.X+box.W/2, box.Y+box.H/2
	for i := float32(-1); i <= 1; i++ {
		y := cy + i*step - dot/2
		p.Fill(ui.Rect{X: cx - dot/2, Y: y, W: dot, H: dot}, ink, dot/2)
	}
}

func tableControlColors(dark bool) (background, ink s.Color) {
	colors := tabletheme.MarkdownColors(dark)
	return s.RGBA(colors.TableControlBackground.R, colors.TableControlBackground.G, colors.TableControlBackground.B, float32(colors.TableControlBackground.A)/255),
		s.RGBA(colors.TableControlInk.R, colors.TableControlInk.G, colors.TableControlInk.B, float32(colors.TableControlInk.A)/255)
}

type ActionKind uint8

const (
	SelectCell ActionKind = iota + 1
	SelectAxis
	BeginHandleDrag
	MoveHandleDrag
	FinishHandleDrag
	AlignColumn
	AddRow
	AddColumn
	DeleteRows
	DeleteColumns
	ReorderRows
	ReorderColumns
	ClearRegion
	ReplaceRegion
	TypeColumnSelection
	TypeBlock
	PasteRows
	PasteColumns
	PasteBlock
	InsertRowAfter
	InsertColumnBefore
	DeleteTable
	BackspaceBlock
	ResetNavigation
	ReplayNavigation
	RecordNavigation
	InsertRowBefore
)

// Action is a typed request for one table operation. Fields irrelevant to
// Kind are ignored by the host.
type Action struct {
	Kind        ActionKind
	LineStart   int
	HandleIndex int
	Axis        tablemodel.Axis
	Anchor      tablemodel.Cell
	Focus       tablemodel.Cell
	Selection   *tablemodel.Selection
	First       int
	Last        int
	Gap         int
	Alignment   tablemodel.Alignment
	Matrix      tablemodel.Matrix
	Text        string
	Before      bool
	Whole       bool
	Change      bool
	Extend      bool
	Canceled    bool
	Pointer     Point
	RowDelta    int
	ColDelta    int
	BeforeState tablemodel.Snapshot
	AfterState  tablemodel.Snapshot
}

// Point uses editor-canvas coordinates: X is relative to the viewport's left
// edge and Y includes the vertical scroll offset. This matches source/leaf
// geometry consumed by the host adapter.
type Point struct{ X, Y float32 }

type Result struct {
	Changed   bool
	Insertion int
	Found     bool
	Snapshot  tablemodel.Snapshot
	Mapping   tablemodel.EditMapping
}

// ErrHostUnavailable is returned when a zero-value Component receives an
// action before a host is attached.
var ErrHostUnavailable = errHostUnavailable{}

type errHostUnavailable struct{}

func (errHostUnavailable) Error() string { return "table UI host is unavailable" }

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
	axis      tablemodel.Axis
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
func boundaryMarkAt(item Table, axis tablemodel.Axis, boundary int, viewport ui.Rect, scrollY float32) (ui.Point, bool) {
	if axis == tablemodel.Columns {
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
func boundaryButtonCenters(item Table, axis tablemodel.Axis, index int, viewport ui.Rect, scrollY float32) []ui.Point {
	first, ok := boundaryMarkAt(item, axis, index, viewport, scrollY)
	if !ok {
		return nil
	}
	second, ok := boundaryMarkAt(item, axis, index+1, viewport, scrollY)
	if ok && abs(second.X-first.X) >= buttonMinSpan || axis == tablemodel.Rows && ok {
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
func boundaryInsertAction(lineStart int, axis tablemodel.Axis, boundary int) Action {
	if axis == tablemodel.Columns {
		return Action{Kind: InsertColumnBefore, LineStart: lineStart, First: boundary}
	}
	return Action{Kind: InsertRowBefore, LineStart: lineStart, First: boundary}
}

// boundaryButtons draws one axis hover's pair. The marks share the
// selection handles' pass, so a drag already suppresses them by the time
// this runs.
func (c Component) boundaryButtons(viewport ui.Rect, pointer ui.Point, frame Frame, item Table, axis tablemodel.Axis, index int, accent s.Color) {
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
	c.boundaryPair(viewport, frame, item, axis, marks, accent)
}

// boundaryTrailing draws the trailing mark of the corner's two pairs: when
// the corner's pill stands, each pair still marks the boundary away from
// the corner.
func (c Component) boundaryTrailing(viewport ui.Rect, frame Frame, item Table, axis tablemodel.Axis, index int, accent s.Color) {
	centers := boundaryButtonCenters(item, axis, index, viewport, frame.ScrollY)
	if len(centers) < 2 {
		return
	}
	c.boundaryPair(viewport, frame, item, axis, []boundaryMark{{boundary: index + 1, center: centers[1]}}, accent)
}

// boundaryPair draws the given marks of one boundary axis.
func (c Component) boundaryPair(viewport ui.Rect, frame Frame, item Table, axis tablemodel.Axis, marks []boundaryMark, accent s.Color) {
	ctx := ui.Current()
	label, svg := i18n.EditorTableInsertVertical(), icons.BetweenVerticalStart()
	if axis == tablemodel.Rows {
		label, svg = i18n.EditorTableInsertHorizontal(), icons.BetweenHorizontalStart()
	}
	zlayers.Build(zlayers.BlockDecoration, func() {
		for _, mark := range marks {
			// The mark answers to its own circle: the hit area is the
			// grown button, not the table's trigger cell, so the pointer
			// keeps it from wherever on the button it stands.
			bounds := ui.Rect{X: mark.center.X - buttonSize/2, Y: mark.center.Y - buttonSize/2, W: buttonSize, H: buttonSize}
			// TODO(mygo 1.0): .Left(bounds.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(bounds.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(bounds.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(bounds.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			el := ui.Box().Key(boundaryButtonKey{frame.ScopeID, item.LineStart, axis, mark.boundary}).Style(s.Position(s.Absolute), s.Left(bounds.X), s.Top(bounds.Y), s.Width(bounds.W), s.Height(bounds.H), s.Cursor(s.CursorPointer)).Label(label).Tooltip(label).
				HandleInput(func(event ui.InputEvent) bool {
					// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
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
			// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
			_, _, over := el.PointerPosition()
			target := HandleRest
			// TODO(mygo 1.0): c.HoverSuppressed is not in 1.0's *ui.Context
			if over && !ctx.HoverSuppressed() {
				target = HandleExpanded
			}
			now := ctx.Now()
			key := boundaryButtonPhaseKey(frame.ScopeID, item.LineStart, axis, mark.boundary)
			since, from := c.host.HandlePhase(key, target, now)
			grow := handleGrow(since, from, target, now)
			// The strip's own pacing: a mark on its way somewhere asks for
			// the next frame; one at rest draws its one frame and stops.
			motion.Frame(target == HandleExpanded && grow < 1 || target == HandleRest && grow > 0)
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
					ink := s.RGBA(255, 255, 255, min((grow-handleGripAt)/(1-handleGripAt), 1))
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
func (c Component) boundaryCornerButton(viewport ui.Rect, frame Frame, item Table, accent s.Color) {
	ctx := ui.Current()
	if item.HorizontalOffset > 0 {
		return
	}
	pill := boundaryCornerRect(item, viewport, frame.ScrollY)
	cx := pill.X + pill.W - buttonSize/2
	leftCap, rightCap := cx-buttonSize, cx
	zlayers.Build(zlayers.BlockDecoration, func() {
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
			// TODO(mygo 1.0): .Left(bounds.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Top(bounds.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Width(bounds.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(bounds.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			el := ui.Box().Key(boundaryCornerKey{frame.ScopeID, item.LineStart, left}).Style(s.Position(s.Absolute), s.Left(bounds.X), s.Top(bounds.Y), s.Width(bounds.W), s.Height(bounds.H), s.Cursor(s.CursorPointer)).Label(label).Tooltip(label).
				HandleInput(func(event ui.InputEvent) bool {
					// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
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
			// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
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
		half(false, i18n.EditorTableInsertVertical(), boundaryInsertAction(item.LineStart, tablemodel.Columns, 0))

		target := HandleRest
		// TODO(mygo 1.0): c.HoverSuppressed is not in 1.0's *ui.Context
		if (hoverL || hoverR) && !ctx.HoverSuppressed() {
			target = HandleExpanded
		}
		now := ctx.Now()
		key := boundaryCornerPhaseKey(frame.ScopeID, item.LineStart)
		since, from := c.host.HandlePhase(key, target, now)
		grow := handleGrow(since, from, target, now)
		motion.Frame(target == HandleExpanded && grow < 1 || target == HandleRest && grow > 0)
		// The painter sits under the halves' input: it draws, they take
		// the presses.
		// TODO(mygo 1.0): .Left(pill.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(pill.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(pill.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(pill.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key(boundaryCornerPaintKey{frame.ScopeID, item.LineStart}).Style(s.Position(s.Absolute), s.Left(pill.X), s.Top(pill.Y), s.Width(pill.W), s.Height(pill.H)).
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
					inkL := s.RGBA(255, 255, 255, min(base+boolAlpha(hoverL), 1))
					inkR := s.RGBA(255, 255, 255, min(base+boolAlpha(hoverR), 1))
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
func (c Component) boundaryHeld(viewport ui.Rect, pointer ui.Point, frame Frame, item Table, accent s.Color) bool {
	if item.HorizontalOffset > 0 {
		return false
	}
	wx, wy := viewport.X+pointer.X, viewport.Y+pointer.Y-frame.ScrollY
	// The corner pill holds its own pointer.
	if pill := boundaryCornerRect(item, viewport, frame.ScrollY); pill.Contains(wx, wy) {
		c.boundaryCornerButton(viewport, frame, item, accent)
		return true
	}
	// A top-edge crossing holds the pointer: that one mark stands alone.
	if near(wy, viewport.Y+item.Bounds.Y-frame.ScrollY) {
		for b := 0; b+1 < len(item.Columns); b++ {
			if center, ok := boundaryMarkAt(item, tablemodel.Columns, b, viewport, frame.ScrollY); ok && near(wx, center.X) {
				c.boundaryPair(viewport, frame, item, tablemodel.Columns, []boundaryMark{{boundary: b, center: center}}, accent)
				return true
			}
		}
	}
	// A left-edge crossing likewise.
	if near(wx, viewport.X+item.Bounds.X) {
		for b := 0; b+1 < len(item.Rows); b++ {
			if center, ok := boundaryMarkAt(item, tablemodel.Rows, b, viewport, frame.ScrollY); ok && near(wy, center.Y) {
				c.boundaryPair(viewport, frame, item, tablemodel.Rows, []boundaryMark{{boundary: b, center: center}}, accent)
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
func boundaryButtonPhaseKey(scopeID uint64, lineStart int, axis tablemodel.Axis, boundary int) string {
	return handlePhaseKey(scopeID, lineStart, axis, boundary) + ":b" + strconv.Itoa(boundary)
}

// boundaryCornerPhaseKey names the corner mark's phase.
func boundaryCornerPhaseKey(scopeID uint64, lineStart int) string {
	return handlePhaseKey(scopeID, lineStart, tablemodel.Columns, 0) + ":corner"
}

// The axis toolbar is the floating toolbar family's first member: the long
// pill of actions that stands over a selected row or column. Alignment means
// something on a column selection, so the trio rides there; clear and delete
// ride on either axis. The bar reads the frame's selection snapshot, and its
// motion lives in the host's toolbar clock, as the handles' does in theirs.

// AxisToolbar draws the selection's floating toolbar from a detached frame.
func (c Component) AxisToolbar(viewport ui.Rect, frame Frame, dark bool) {
	ctx := ui.Current()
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
				w, h := floattoolbar.BarSize(buttons)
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
		floattoolbar.Render(drawn)
	}
	motion.Frame(moving)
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

// axisColumnCount is how many columns the frame describes: the boundary
// array runs one past the last column.
func axisColumnCount(item Table) int {
	return max(len(item.Columns)-1, 0)
}

// axisRowCount is how many rows the frame describes, the header included:
// the boundary array runs one past the last row.
func axisRowCount(item Table) int {
	return max(len(item.Rows)-1, 0)
}

// axisToolbarButtonCount is how many buttons the selection's bar carries:
// a column adds the alignment trio; a delete that would take every column
// of a table that has more than one is left out, because that table would
// have no cells left. The lone column, and a table with only its header row,
// keep their delete: there is no column or data row to preserve, so the
// button removes the table instead.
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

// axisDeleteGuarded reports whether the selection would clear every column
// of a table that has more than one: a zero-column table has no cells. The
// lone column is the exception — a table without it has no shape at all,
// so its delete removes the table (see axisToolbarButtons).
func axisDeleteGuarded(item Table, sel tablemodel.Selection) bool {
	if sel.Axis != tablemodel.Columns || sel.First != 0 {
		return false
	}
	if axisColumnCount(item) <= 1 {
		return false
	}
	return sel.Last >= axisColumnCount(item)-1
}

// axisToolbarButtons is the selection's toolbar, in row order.
func axisToolbarButtons(c Component, item Table, sel tablemodel.Selection) []floattoolbar.Button {
	buttons := []floattoolbar.Button{
		{
			ID: "clear", Icon: icons.Eraser(), Label: i18n.EditorTableClearCells(),
			Run: func() {
				selection := sel
				_, _ = c.Dispatch(Action{Kind: ClearRegion, LineStart: item.LineStart, Selection: &selection})
				c.host.Focus()
			},
		},
	}
	if !axisDeleteGuarded(item, sel) {
		label, kind := i18n.EditorDeleteColumn(), DeleteColumns
		switch {
		case sel.Axis == tablemodel.Rows && axisRowCount(item) <= 1:
			label, kind = i18n.EditorDeleteTable(), DeleteTable
		case sel.Axis == tablemodel.Rows:
			label, kind = i18n.EditorDeleteRow(), DeleteRows
		case axisColumnCount(item) <= 1:
			label, kind = i18n.EditorDeleteTable(), DeleteTable
		}
		buttons = append(buttons, floattoolbar.Button{
			ID: "delete", Icon: icons.Trash(), Label: label, Danger: true,
			Run: func() {
				// The lone column is the table: a zero-column table has no
				// shape, so its delete takes the table's structure out.
				if sel.Axis == tablemodel.Columns && axisColumnCount(item) <= 1 {
					_, _ = c.Dispatch(Action{Kind: DeleteTable, LineStart: item.LineStart})
					c.host.Focus()
					return
				}
				// The header is the only row: a zero-row table has no shape
				// either, so its row delete is the table delete too.
				if sel.Axis == tablemodel.Rows && axisRowCount(item) <= 1 {
					_, _ = c.Dispatch(Action{Kind: DeleteTable, LineStart: item.LineStart})
					c.host.Focus()
					return
				}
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
				// Rows have a header to keep, so a row selection clamps to
				// row one. Columns are all equal: column zero is an ordinary
				// column, and deleting it shifts the rest left. The guard
				// above is what keeps a whole-width selection from emptying
				// the table.
				first := sel.First
				if sel.Axis == tablemodel.Rows {
					first = max(sel.First, 1)
				}
				_, _ = c.Dispatch(Action{Kind: kind, LineStart: item.LineStart, First: first, Last: sel.Last})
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
		{"align-left", icons.AlignLeft(), i18n.EditorAlignLeft(), tablemodel.AlignmentLeft},
		{"align-center", icons.AlignCenter(), i18n.EditorAlignCenter(), tablemodel.AlignmentCenter},
		{"align-right", icons.AlignRight(), i18n.EditorAlignRight(), tablemodel.AlignmentRight},
	}
	// The state the selection holds now: the trio is a segmented control, so
	// the chip matching it lifts and the other two stay flat. Columns that
	// disagree name no state — the bar lights nothing until a press makes
	// them one.
	state, shared := sharedAlignment(item.Alignments, sel)
	trio := make([]floattoolbar.Button, 0, len(alignment))
	for _, a := range alignment {
		a := a
		trio = append(trio, floattoolbar.Button{
			ID: a.id, Icon: a.icon, Label: a.label,
			Active: shared && a.value == state,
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

// sharedAlignment is the alignment every selected column holds, in the
// parser's terms: a column with no marker reads as left, which is the same
// default the table's own context menu checks. The second answer is false
// when the columns disagree, and that selection names no state.
func sharedAlignment(alignments []tablemodel.Alignment, sel tablemodel.Selection) (tablemodel.Alignment, bool) {
	at := func(col int) tablemodel.Alignment {
		if col < 0 || col >= len(alignments) || alignments[col] == tablemodel.AlignmentNone {
			return tablemodel.AlignmentLeft
		}
		return alignments[col]
	}
	state := at(sel.First)
	for col := sel.First + 1; col <= sel.Last; col++ {
		if at(col) != state {
			return tablemodel.AlignmentNone, false
		}
	}
	return state, true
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

const (
	// handleReach is how far a handle's hit area reaches across the table's
	// edge: the strip is the target, and the pointer finds it from both sides.
	handleReach float32 = 9
	// handleOpen and handleClose time the strip growing into its plate and
	// shrinking back. The plate is mostly there before the grip dots arrive,
	// so the dots read as the mark's content, not as a second appearance.
	handleOpen    = 120 * time.Millisecond
	handleClose   = 180 * time.Millisecond
	handlePlateAt = 0.2
	handleGripAt  = 0.55
)

type tableHandleKey struct {
	scopeID   uint64
	lineStart int
	axis      tablemodel.Axis
	index     int
}

// SelectionHandles draws row and column selection affordances from an
// immutable frame. Pointer gestures are translated to typed actions; all
// editor/session state remains with the Host.
func (c Component) SelectionHandles(viewport ui.Rect, pointer ui.Point, frame Frame, textSize float32, accent s.Color, dark bool) {
	if c.host == nil {
		return
	}
	for _, item := range frame.Tables {
		if len(item.Rows) < 2 || len(item.Columns) < 2 {
			continue
		}
		if frame.Drag != nil {
			if frame.Drag.LineStart == item.LineStart {
				c.paintHandleDrag(viewport, Point{X: pointer.X, Y: pointer.Y}, item, *frame.Drag, frame.ScrollY, frame.ScopeID, dark)
				// The handle is held, not dismissed: it stays in the hand at
				// full size while the band it carries follows the pointer.
				c.paintHeldHandle(viewport, pointer, item, *frame.Drag, frame.ScrollY, frame.ScopeID, dark)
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
				c.selectionHandle(viewport, pointer, frame, item, tablemodel.Rows, row, r, i18n.EditorSelectRow(row+1), textSize, accent, dark)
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
				c.selectionHandle(viewport, pointer, frame, item, tablemodel.Columns, col, r, i18n.EditorSelectColumn(col+1), textSize, accent, dark)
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
				c.boundaryCornerButton(viewport, frame, item, accent)
				c.boundaryTrailing(viewport, frame, item, tablemodel.Columns, 0, accent)
				c.boundaryTrailing(viewport, frame, item, tablemodel.Rows, 0, accent)
			} else if hoverCol >= 0 {
				c.boundaryButtons(viewport, pointer, frame, item, tablemodel.Columns, hoverCol, accent)
			} else {
				c.boundaryButtons(viewport, pointer, frame, item, tablemodel.Rows, hoverRow, accent)
			}
		} else if c.boundaryHeld(viewport, pointer, frame, item, accent) {
			// The mark the pointer stands on was drawn; nothing else to
			// raise.
		}
	}
}

func (c Component) selectionHandle(viewport ui.Rect, pointer ui.Point, frame Frame, item Table, axis tablemodel.Axis, index int, bounds ui.Rect, label string, textSize float32, accent s.Color, dark bool) {
	ctx := ui.Current()
	zlayers.Build(zlayers.BlockDecoration, func() {
		// TODO(mygo 1.0): .Left(bounds.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(bounds.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(bounds.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(bounds.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		el := ui.Box().Key(tableHandleKey{frame.ScopeID, item.LineStart, axis, index}).Style(s.Position(s.Absolute), s.Left(bounds.X), s.Top(bounds.Y), s.Width(bounds.W), s.Height(bounds.H), s.Cursor(s.CursorPointer)).Label(label).
			HandleInput(func(event ui.InputEvent) bool {
				// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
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
		// TODO(mygo 1.0): PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent
		_, _, over := el.PointerPosition()
		// Two distances, two questions. The strip belongs to the pointer's
		// row or column and shows from anywhere in it, as it always did; the
		// plate it grows into is the pointer coming close to the strip itself.
		hoverRow, hoverCol := HoverAxes(item, pointer)
		// TODO(mygo 1.0): c.HoverSuppressed is not in 1.0's *ui.Context
		resting := (axis == tablemodel.Rows && hoverRow == index || axis == tablemodel.Columns && hoverCol == index) &&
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
		motion.Frame(target == HandleExpanded && grow < 1 || target == HandleRest && grow > 0)
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			// The mark is the strip's own colour: what grows is the accent
			// line, so the plate it becomes stays accent and only the dots
			// arrive on top of it.
			ink := s.RGBA(255, 255, 255, 1)
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			// The strip and the plate are the same mark at two sizes: the
			// strip lies along the table's edge, the plate is what it becomes.
			var strip, plate ui.Rect
			var orient grip.Axis
			if axis == tablemodel.Rows {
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
func handlePhaseKey(scopeID uint64, lineStart int, axis tablemodel.Axis, index int) string {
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

func (c Component) paintHandleDrag(viewport ui.Rect, pointer Point, item Table, drag DragPreview, scrollY float32, scopeID uint64, dark bool) {
	x, y := viewport.X+item.Bounds.X, viewport.Y+item.Bounds.Y-scrollY
	// The carried band follows the hand and its landing bar is a spring, so
	// the drag asks for display frames while it is in flight.
	motion.Frame(true)
	zlayers.Build(zlayers.BlockDecoration, func() {
		// TODO(mygo 1.0): .Left(viewport.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(viewport.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(viewport.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(viewport.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
		ui.Box().Key(tableHandleKey{scopeID, item.LineStart, drag.Axis, drag.Index}).Style(s.Position(s.Absolute), s.Left(viewport.X), s.Top(viewport.Y), s.Width(viewport.W), s.Height(viewport.H)).
			HandleInput(func(event ui.InputEvent) bool {
				// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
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
		// does: the pixels are the host's, the place is the framework's. The
		// pointer arrives in document space, so it passes through ToWin — the
		// scroll comes off there and nowhere else — and Place owns the grab.
		if drag.DragImage != nil && drag.DragW > 0 && drag.DragH > 0 {
			grabX, grabY := handleGhostOffsetX, handleGhostOffsetY
			if dx, dy, ok := dragGrabOffset(item, drag); ok {
				grabX, grabY = dx, dy
			}
			p := dragghost.ToWin(dragghost.DocPoint{X: viewport.X + pointer.X, Y: viewport.Y + pointer.Y}, scrollY)
			carried := dragghost.Carried{Box: ui.Rect{W: drag.DragW, H: drag.DragH}, Raster: drag.DragImage}
			box := carried.Place(p, dragghost.Point{X: -grabX, Y: -grabY}, viewport,
				dragghost.PolicyFor(dragghost.TableBand))
			ghost, gw, gh := drag.DragImage, box.W, box.H
			zlayers.Build(zlayers.BlockDecoration, func() {
				// TODO(mygo 1.0): .Left(box.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Top(box.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Width(gw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Height(gh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key(tableGhostKey{scopeID, item.LineStart}).Style(s.Position(s.Absolute), s.Left(box.X), s.Top(box.Y), s.Width(gw), s.Height(gh), s.Opacity(handleGhostAlpha)).IgnoreInput(true).
					Draw(func(p *ui.Painter, box ui.Rect) {
						p.ImageRegion(ghost.Bitmap(), ui.Rect{W: gw, H: gh}, box, ui.ImageOptions{})
					})
			})
		}
		// The landing bar is the block drag's bar, motion included: it slides
		// to the gap it would drop into and lights the page under it.
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if bar, ok := dragBarRect(item, drag, x, y); ok {
			// TODO(mygo 1.0): .Width(bar.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Height(bar.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			el := ui.Box().Key(tableDragBarKey{scopeID, item.LineStart, drag.Axis}).Style(s.Position(s.Absolute), s.Width(bar.W), s.Height(bar.H)).IgnoreInput(true)
			// TODO(mygo 1.0): .Left is an attribute now: put s.Left(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
			el.Left(el.AnimateTo("x", bar.X, grip.BarMotion))
			// TODO(mygo 1.0): .Top is an attribute now: put s.Top(…) in the element's Style, given a signal or a function of the state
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
func (c Component) paintHeldHandle(viewport ui.Rect, pointer ui.Point, item Table, drag DragPreview, scrollY float32, scopeID uint64, dark bool) {
	// The plate stays on the edge it grew from: it slides along the table's
	// own border with the hand instead of drifting to wherever inside the
	// strip the press happened to land. The pointer is in document space and
	// goes through ToWin, as the ghost's does.
	win := dragghost.ToWin(dragghost.DocPoint{X: viewport.X + pointer.X, Y: viewport.Y + pointer.Y}, scrollY)
	var plate ui.Rect
	axis := grip.Vertical
	if drag.Axis == tablemodel.Rows {
		x := viewport.X + item.Bounds.X
		plate = ui.Rect{X: x - 5, Y: win.Y - 12, W: 10, H: 24}
	} else {
		y := viewport.Y + dragghost.ToWin(dragghost.DocPoint{Y: item.Bounds.Y}, scrollY).Y
		plate = ui.Rect{X: win.X - 12, Y: y - 5, W: 24, H: 10}
		axis = grip.Horizontal
	}
	accent := s.Palette.Accent
	zlayers.Build(zlayers.BlockDecoration, func() {
		// TODO(mygo 1.0): .Left(plate.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(plate.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(plate.W) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(plate.H) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Key(tableHeldKey{scopeID, item.LineStart}).Style(s.Position(s.Absolute), s.Left(plate.X), s.Top(plate.Y), s.Width(plate.W), s.Height(plate.H)).IgnoreInput(true).
			Draw(func(p *ui.Painter, box ui.Rect) {
				p.Fill(box, accent, min(box.W, box.H)/2)
				grip.Grip(p, box, axis, s.RGBA(255, 255, 255, 1))
			})
	})
}

// dragGrabOffset is where the press landed inside the band, in the component's
// coordinates, so the ghost can keep it under the pointer.
func dragGrabOffset(item Table, drag DragPreview) (dx, dy float32, ok bool) {
	if drag.Axis == tablemodel.Rows {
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
	axis      tablemodel.Axis
}

// dragBand is the rows or columns a drag carries, in table coordinates.
func dragBand(item Table, drag DragPreview, x, y float32) (ui.Rect, bool) {
	if drag.First < 0 || drag.Last < drag.First {
		return ui.Rect{}, false
	}
	if drag.Axis == tablemodel.Rows {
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
	if drag.Axis == tablemodel.Rows && drag.Gap >= 0 && drag.Gap < len(item.Rows) {
		return ui.Rect{X: x - 1, Y: y + item.Rows[drag.Gap] - 2, W: item.Viewport.W + 2, H: 4}, true
	}
	if drag.Axis == tablemodel.Columns && drag.Gap >= 0 && drag.Gap < len(item.Columns) {
		return ui.Rect{X: x + item.Columns[drag.Gap] - item.HorizontalOffset - 2, Y: y - 1, W: 4, H: item.Bounds.H + 2}, true
	}
	return ui.Rect{}, false
}

func colorFromTheme(c color.RGBA) s.Color {
	return s.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// HandleTarget is the shape a table handle is heading for. A handle is only
// ever an expanded bar: when the pointer's resting position shows no bar, the
// target is HandleHidden and the plate goes in one step, rather than shrinking
// into an edge that will not be painted.
type HandleTarget uint8

const (
	// HandleRest is the bar at rest, the handle's home.
	HandleRest HandleTarget = iota
	// HandleExpanded is the bar grown into its plate, with the grip.
	HandleExpanded
	// HandleHidden is no handle at all.
	HandleHidden
)

// growth is where the target sits on the strip-to-plate scale.
func (t HandleTarget) growth() float32 {
	if t == HandleExpanded {
		return 1
	}
	return 0
}

// HandleGrowthAt reports how far a handle has travelled from one growth value
// towards another after elapsed, easing over the open or close time. The host
// owns the clock and uses this when a pointer reverses in the middle of a
// transition, so the opposite one starts from the growth the handle has
// reached and the mark never snaps back to its start.
func HandleGrowthAt(from, to float32, elapsed time.Duration) float32 {
	if from == to {
		return to
	}
	span := handleOpen
	if to < from {
		span = handleClose
	}
	progress := min(max(float32(elapsed)/float32(span), 0), 1)
	return lerp(from, to, ui.EaseOut(progress))
}

// handleGrow is how far a handle is grown this frame. A zero since means the
// phase has already reached its target, and from is the growth it settled at.
func handleGrow(since time.Time, from float32, target HandleTarget, now time.Time) float32 {
	if since.IsZero() {
		return from
	}
	return HandleGrowthAt(from, target.growth(), now.Sub(since))
}

// handleExit is what a handle does when the pointer is not on its plate. It is
// decided from the resting state before any animation starts.
type handleExit uint8

const (
	// handleNothing: the resting position shows no bar and the handle never
	// opened, so nothing is painted.
	handleNothing handleExit = iota
	// handleStay: the resting position shows the bar, and the handle is
	// already the bar; there is nothing to animate.
	handleStay
	// handleShrink: the resting position still shows the bar, so the plate
	// eases back into it.
	handleShrink
	// handleVanish: the resting position shows no bar at all. The plate was
	// only ever an expanded bar, so it goes in one step instead of shrinking
	// into an edge that will not be painted: the "extinguish" this rule
	// removes.
	handleVanish
)

// handleExitFor decides the transition from the resting state alone.
// restingHit says whether the pointer's position now still shows the bar;
// expanded says whether the handle is grown (or still in flight). A handle
// only shrinks when there will be a bar to receive it.
func handleExitFor(restingHit, expanded bool) handleExit {
	switch {
	case !restingHit && expanded:
		return handleVanish
	case !restingHit:
		return handleNothing
	case expanded:
		return handleShrink
	default:
		return handleStay
	}
}

// HandleClock is the phase bookkeeping behind a host's handle animation: the
// target each handle is heading for, when that phase began, and the growth it
// began from. The component keeps no state between frames, so a host embeds a
// clock and passes its own time in: the editor's frame clock, or a test's.
type HandleClock struct {
	phases map[string]handlePhase
}

// handlePhase is one handle's transition: where it is going, when it started,
// and the growth it started from.
type handlePhase struct {
	start  time.Time
	from   float32
	target HandleTarget
}

// Growth is how far a handle is grown right now, in [0,1], without changing
// where it is heading. The view reads it before choosing a transition: a
// handle that is already at the bar has nothing to shrink.
func (k *HandleClock) Growth(key string, now time.Time) float32 {
	p, ok := k.phases[key]
	if !ok {
		return 0
	}
	return HandleGrowthAt(p.from, p.target.growth(), now.Sub(p.start))
}

// Phase points a handle at target, keeping the growth it has at now as the
// start of the new phase, and reports when that phase began along with the
// growth it began from. A zero since means the target is already reached and
// from is its value. HandleHidden forgets the handle: there is nothing left
// to time.
func (k *HandleClock) Phase(key string, target HandleTarget, now time.Time) (time.Time, float32) {
	if target == HandleHidden {
		delete(k.phases, key)
		return time.Time{}, 0
	}
	if k.phases == nil {
		k.phases = make(map[string]handlePhase)
	}
	p, ok := k.phases[key]
	if !ok {
		// A bar at rest has no phase: it is already where it is going.
		if target == HandleRest {
			return time.Time{}, 0
		}
		p = handlePhase{start: now, target: target}
		k.phases[key] = p
		return p.start, p.from
	}
	if p.target != target {
		// The pointer turned around mid-transition. Start the other way from
		// where the mark is, not from the end it left.
		from := HandleGrowthAt(p.from, p.target.growth(), now.Sub(p.start))
		p = handlePhase{start: now, from: from, target: target}
		k.phases[key] = p
		return p.start, p.from
	}
	if target == HandleRest {
		// A bar that has finished returning has nothing left to time.
		if HandleGrowthAt(p.from, 0, now.Sub(p.start)) <= 0 {
			delete(k.phases, key)
			return time.Time{}, 0
		}
		return p.start, p.from
	}
	if HandleGrowthAt(p.from, 1, now.Sub(p.start)) >= 1 {
		return time.Time{}, 1
	}
	return p.start, p.from
}

// Clear forgets every handle's phase. A reorder moves the bands under the
// handles, so a phase kept across the drop can belong to another band.
func (k *HandleClock) Clear() { k.phases = nil }
