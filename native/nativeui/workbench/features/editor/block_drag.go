package editor

import (
	"math"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"

	"muse/locales"
	paragraphui "muse/nativeui/workbench/features/editor/blocks/paragraph"
	render "muse/nativeui/workbench/features/editor/render"
	"muse/nativeui/workbench/framework/components/grip"
	"muse/nativeui/workbench/framework/dnd"
	"muse/nativeui/workbench/framework/zlayers"
	"muse/theme"
)

// A block is dragged by the grip in its gutter: a press holds it, a drag
// carries it to the boundary between two top-level blocks, the bar says where
// it will land, and the release moves its source lines there.
//
// The grip is a drag source of its own, one small element over the gutter, so
// a press on the block's text still places the caret. It exists only for the
// block under the pointer, and only while the pointer is on the document.
const (
	// blockGripW and blockGripH are the grip's hit box: the table's 10×24
	// handle grown enough for dots a size up, with the ink centred in it.
	blockGripW float32 = 12
	blockGripH float32 = 26
	// blockGripScale draws the gutter's dots a touch bigger than the table's:
	// the old 6×10 read too small beside Craft's, anything past ~1.4 too big.
	// The ink is 7–8 × 13–14 DIP at this scale. Below 1.35 lucide's dots touch
	// on some half-pixel positions, so the handle reads as three shapes.
	blockGripScale float32 = 1.35
	// blockDragFadeAlpha is how much of the page covers the block a drag
	// carries: enough that it reads as a pale copy, little enough that its
	// shape stays legible.
	blockDragFadeAlpha float32 = 0.55
)

// The block drag's floating piece: the block's own pixels, ghosted, at the
// pointer. It is cut from the block rather than drawn again, so what follows
// the hand is the thing being carried.
const (
	// blockGhostAlpha is how much of the block's pixels the ghost shows: at
	// once plainly the block and plainly a copy of it, as Craft's is.
	blockGhostAlpha float32 = 0.6
	// blockGhostOffsetX and blockGhostOffsetY put the ghost just clear of the
	// pointer, down and to the right, so the hand does not cover its text.
	blockGhostOffsetX float32 = 12
	blockGhostOffsetY float32 = 8
	// blockGhostMargin is the least room the ghost keeps from the window's
	// edge when it is clamped.
	blockGhostMargin float32 = 8
	// blockGhostFadeH is the band where a block taller than the window fades
	// out, and blockGhostFadeSteps how many steps the band is done in: the
	// painter has no alpha ramp, so the last rows of the bitmap are drawn in
	// slices that thin out.
	blockGhostFadeH     float32 = 24
	blockGhostFadeSteps int     = 8
	// A ghost is capped by what the window can show, not by a fixed size: a
	// paragraph is as wide as the column and must drag at its own size, while
	// a code block taller than the window has to shrink to stay legible as a
	// whole. A table is the exception and never shrinks (blockGhostOverflows).
	blockGhostShareW float32 = 0.9  // of the window's width
	blockGhostShareH float32 = 0.85 // of the window's height
	// blockGhostRasterCap is the most a bitmap's larger axis may be, in
	// pixels: a thumbnail loses nothing below that, and a huge table would
	// otherwise cost a texture of tens of megabytes.
	blockGhostRasterCap float32 = 1600
)

// blockGripDrag is the value a grip drags: the block's first line. A block
// moves within its own document, so no other surface asks for the value and
// the editor is both its source and its one target.
type blockGripDrag struct{ lineStart int }

// blockDragState is the block move in flight, from the frame the grip is
// pressed to the frame the release ends it. The session is what keeps it
// across frames: a grip nothing reported has let go, so a released handle
// cannot leave a bar behind.
//
// Nothing here is set by a pointer-up, because a release is not something the
// grip can be sure to hear: it may land on the drop zone, outside the window,
// or on another surface's chrome. held and dragging are read from the grip
// element every frame it is built (Dragged, Dragging); from is the block the
// press named, which no later event could recover; and bar is the boundary the
// bar marks, in document coordinates — the nearest one, whether or not the drop
// would take it. endBlockDrag is the one place any of it is cleared.
//
// barSeeded says the bar's fade was started this drag: its first frame comes
// in from nothing rather than appearing whole, and every drag starts over.
type blockDragState struct {
	session   dnd.Session
	from      int
	held      bool
	dragging  bool
	bar       ui.Rect
	barSeeded bool
	ghost     blockGhost
}

// blockGhost is the block a drag carries, taken once: the block's own painted
// pixels in a bitmap, and the box they show in. The bitmap is what the
// document's own paint pass drew for the block, not a second drawing of its
// source, so a paragraph goes as its whole text, a picture as its pixels and a
// table as its grid.
//
// w and h are the size the ghost shows: the block's own, or smaller when the
// block is over the window's share, so that a block too large to carry is a
// thumbnail of itself. A table is never shrunk, so its w and h are always its
// own. scale is what the block's box was multiplied by to get there, 1 for a
// block under the share and 1 for a table. rasterW and rasterH are the
// bitmap's size, never smaller than what shows so that the thumbnail is not
// drawn from a crop.
//
// cutH says the window itself is smaller than the capped ghost, which is then
// cut as it always was and its end fades out; a table is never cut either, and
// is simply allowed to run past the window. rect is where the last frame put
// it in the window, which for a table may be outside the window.
type blockGhost struct {
	lineStart int
	canvas    *ui.Canvas
	rasterW   float32
	rasterH   float32
	w, h      float32
	scale     float32
	cutH      bool
	rect      ui.Rect
}

// blockGripKey keys one block's grip, so its hover state follows the block and
// not the position it has among its siblings.
type blockGripKey struct{ lineStart int }

// blockDragZoneKey keys the editor-wide target of a grip drag, apart from the
// grip it serves.
const blockDragZoneKey = "block-drag-zone"

// blockDragFadeKey, blockDragBarKey and blockGhostKey key the three pieces a
// drag shows: the page over the block it carries, the boundary bar, and the
// block's own pixels at the pointer.
const (
	blockDragFadeKey = "block-drag-fade"
	blockDragBarKey  = "block-drag-bar"
	blockGhostKey    = "block-drag-ghost"
)

// blockGrip returns the grip of the block under the pointer: its box in
// document coordinates and the block's first leaf. pointer is the pointer as
// the document reads it; X below zero says it is not on the document.
func (e *Editor) blockGrip(pointer ui.Point) (ui.Rect, *leaf, bool) {
	l := e.gripBlock(pointer)
	if l == nil {
		return ui.Rect{}, nil, false
	}
	r, ok := e.blockGripRect(l)
	if !ok {
		return ui.Rect{}, nil, false
	}
	return r, l, true
}

// gripBlock returns the block the gutter marks: the block a drag in flight
// carries, so the handle the press started on stands still under the pointer,
// and the block under the pointer otherwise.
//
// A line between blocks belongs to no block, and a drag of text or of a table
// row takes the pointer for itself: neither shows a grip. A table does: its
// row and column handles sit on its own edges, inside it, and the page's
// handle column stands outside the text column, so the two keep out of each
// other's way.
func (e *Editor) gripBlock(pointer ui.Point) *leaf {
	if e.dragging || e.tableHandleDrag != nil {
		return nil
	}
	if e.blockDrag.held || e.blockDrag.session.Active() {
		if e.blockDrag.from < 0 {
			return nil
		}
		// The last leaf at or above the block's first line: a fence's own
		// text begins below its opening line, so leafAt alone would lose the
		// block a press picked when the pointer leaves the handle.
		return e.blockLeafAt(e.blockDrag.from)
	}
	if pointer.X < 0 && pointer.Y < 0 {
		return nil
	}
	if _, task := e.taskBoxAt(pointer.X, pointer.Y); task || e.foldChevronAt(pointer.X, pointer.Y) != nil {
		// A block's own gutter controls keep the pointer they are under: the
		// grip steps aside rather than swallow their press.
		return nil
	}
	l := e.leafAtPoint(pointer.Y)
	if l == nil || l.isLine() || l.frontMatter || e.foldHidden(l) {
		return nil
	}
	// A block's grip belongs to the whole block: a list's handle sits on the
	// list's first line and carries every item with it.
	if b, ok := e.topBlockAt(l.lineStart); ok {
		if first := e.leafAt(b.Start); first != nil {
			return first
		}
	}
	return l
}

// blockGripRect returns the grip's box in document coordinates: in the page's
// shared handle column, level with what the block starts with. ok is false
// when the window leaves no column to put it in.
//
// The block decides only the anchor line; the column decides x. A block of
// text anchors on its first line, while a block that draws as a box — a
// picture, a fence, a formula, an embed — has no caret on its first line (a
// picture's caret stands below the picture), so it anchors on the middle of
// its box instead. A table keeps the head anchor of a paragraph, on its first
// line, even though its own row handles stand level with the rows.
func (e *Editor) blockGripRect(l *leaf) (ui.Rect, bool) {
	line, ok := e.caretRect(l.start)
	if !ok {
		return ui.Rect{}, false
	}
	y := line.Y + line.H/2
	if e.blockObject(l) && l.kind != kTable {
		y = l.y + l.h/2
		if l.h < blockGripH {
			// Too short to centre the handle in: the first line is all there
			// is to mark.
			y = line.Y + line.H/2
		}
	}
	// However the block is laid out, the grip never sits below its middle: it
	// marks the block, not whatever follows the text.
	y = min(y, l.y+l.h/2)
	column := e.gutterColumn()
	if column.W < blockGripW {
		// A narrow window leaves no room for even the handle: a mark clamped
		// into the text would cover the very block it belongs to, so the
		// block has none.
		return ui.Rect{}, false
	}
	if column.Compact {
		// With no room for both slots the fold owns the column. A foldable
		// block yields its handle rather than drawing it over the fold.
		if _, foldable := e.foldSectionAtHeading(l); foldable {
			return ui.Rect{}, false
		}
	}
	return column.slots(y, paragraphui.ChevronSize(e.lk.size)).Handle, true
}

// blockObject reports whether a block draws as one thing the caret does not
// stand inside of: a table, a fence of code or math, a block of HTML, a rule, a
// picture in a paragraph of its own, or a block embed. Those have no caret on
// what they show, so the grip marks the box rather than a line.
func (e *Editor) blockObject(l *leaf) bool {
	if l == nil {
		return false
	}
	if e.wholeBlock(l) {
		return true
	}
	if v := l.view; v != nil {
		for _, pc := range v.disp.pieces {
			if pc.obj != nil && pc.obj.block {
				return true
			}
		}
	}
	return false
}

// blockGripView builds one block's grip: the drag source of a block move and,
// on a plain press, the block's whole source as the selection. The element
// keeps the keyboard focus, so taking a block by its handle does not end the
// editing the pointer started elsewhere.
func (e *Editor) blockGripView(c *ui.Context, l *leaf, r ui.Rect) {
	label := locales.EditorDragBlock()
	el := ui.Box(c.Key(blockGripKey{lineStart: l.lineStart})).Absolute().Left(r.X).Top(r.Y).Width(r.W).Height(r.H).
		KeepFocus().Label(label).Tooltip(label).Cursor(ui.CursorGrab).
		// The dots ride above the page a drag lays over its block.
		ZIndex(zlayers.BlockDecoration.Stack()).
		Drag(blockGripDrag{lineStart: l.lineStart}).
		OnClick(func() { e.selectBlock(l) })
	_, _, over := el.PointerPosition()
	dark := c.Theme().Dark
	// The press and the drag are read from the element every frame it is
	// built, never from the events that would have to end them: a release the
	// handle never hears cannot leave either stuck.
	_, _, pressing := el.Dragged()
	e.blockDrag.held = pressing || e.blockDrag.session.Active()
	if e.blockDrag.session.TrackLive(el) {
		e.blockDrag.dragging, e.blockDrag.held = true, true
	}
	// The dots follow the pointer and the hand on the shared ramp, so the
	// gutter and the drawer's handle read the same: barely there at rest,
	// louder under the pointer, loudest in the hand. No plate: the motion is
	// what says the handle, and a plate over the page would hide the cue.
	state := grip.Rest
	if e.blockDrag.held {
		state = grip.Held
	} else if over {
		state = grip.Hover
	}
	alpha := el.AnimateTo("ink", grip.Alpha(state), grip.InkMotion)
	el.Draw(func(p *ui.Painter, box ui.Rect) {
		ink := grip.Ink(p.Theme(), dark).Alpha(alpha)
		grip.GripScaled(p, box, grip.Vertical, ink, blockGripScale)
	})
	el.HandleInput(func(ev ui.InputEvent) bool {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			// The press names the block: the pointer leaves the handle before
			// the drag starts, and the handle has to stay where the press took
			// it. The handler takes nothing, so the press is still the grip's
			// drag source and a press that does not move is still its click.
			e.blockDrag.from = l.lineStart
			e.focusWithoutScroll()
		case ui.InputPointerMove:
			// The handle stands over the document and takes the moves the text
			// beside it would: the editor's hover — a link's, a wiki preview's
			// — follows the pointer instead of staying where the handle began.
			e.hover(r.X+ev.X, r.Y+ev.Y)
		}
		return false
	})
}

// endBlockDrag ends the block move when no grip reported one in this frame. It
// is the one place the drag's state is cleared, so no release has to remember
// to: a release over the drop zone, outside the window or on another surface's
// chrome, and a press that never became a drag, all leave the same clean
// state — the grip follows the pointer again, the bar and the ghost are gone,
// and the drop zone dies with the session.
func (e *Editor) endBlockDrag() {
	if e.blockDrag.held || e.blockDrag.dragging {
		return
	}
	e.blockDrag.from = -1
	e.blockDrag.held = false
	e.blockDrag.dragging = false
	e.blockDrag.bar = ui.Rect{}
	e.blockDrag.barSeeded = false
	// The bitmap is the block's, so it dies with the drag: the next one takes
	// its own, and a block left behind holds no pixels.
	e.blockDrag.ghost = blockGhost{}
}

// blockDragLive reports whether a grip drag is genuinely in flight: the one
// condition the editor-wide drop zone is built on. The session only lives for
// frames a grip reported, so the frame after a release builds no zone at all.
func (e *Editor) blockDragLive() bool {
	return e.blockDrag.session.Active()
}

// blockDragView is the target of a grip drag: while one is in flight the whole
// document takes the block, so a release anywhere over it moves the block, and
// a release anywhere else moves nothing. The element takes only the grip's
// value, so it cannot take a link or a file dragged from another surface.
func (e *Editor) blockDragView(c *ui.Context) {
	if !e.blockDragLive() {
		return
	}
	// Drop is what makes the element ask for the grip's value: the bar follows
	// the pointer already, and this is only where a release lands.
	zone := ui.Box(c.Key(blockDragZoneKey)).Absolute().Left(0).Top(0).Width(e.elemW).Height(max(e.docH, e.viewH))
	if drop, ok := ui.Drop[blockGripDrag](zone); ok {
		// The release decides: the pointer may have moved since the frame
		// that drew the bar.
		if _, y, inside := zone.PointerPosition(); inside {
			if _, place, ok := e.blockDragTarget(y, drop.lineStart); ok {
				e.moveBlockTo(drop.lineStart, place)
			}
		}
	}
}

// blockDragFrame follows a grip drag for the frame being built: the page under
// the pointer says which boundary the bar marks, and the bar element, the page
// over the block and the ghost at the pointer are built from it. They are built
// here, after the grip, because a grip is what reports the drag in the frame
// they first appear in.
//
// A frame no grip reported builds none of them, and endBlockDrag clears what
// they left at the close of that frame.
func (e *Editor) blockDragFrame(c *ui.Context, page ui.Element) {
	if !e.blockDrag.dragging || e.blockDrag.from < 0 {
		return
	}
	px, py, inside := page.PointerPosition()
	if inside {
		// The bar marks the nearest boundary, clamped to the document's ends
		// when the pointer is above the first block or below the last. The
		// block's own place still refuses the drop, but the bar shows where
		// the nearest boundary is: a drag always has one.
		if bar, ok := e.blockDragBar(py + e.scroll.Y); ok {
			e.blockDrag.bar = bar
		}
	}
	e.blockDragFadeView(c)
	e.blockDragBarView(c)
	if inside {
		e.blockGhostView(c, page, px, py)
	}
}

// blockDragFadeView lays the page over the block a drag carries, so it reads
// as a pale copy of itself while the rest of the document stays as it is. The
// scroll content clips it to the viewport, so a block taller than the window
// fades only where it shows.
func (e *Editor) blockDragFadeView(c *ui.Context) {
	box, ok := e.blockDragBox()
	if !ok {
		return
	}
	ui.Box(c.Key(blockDragFadeKey)).Absolute().Left(box.X).Top(box.Y).Width(box.W).Height(box.H).
		Background(theme.Paper(e.lk.dark).Alpha(blockDragFadeAlpha)).
		IgnoreInput(true)
}

// blockDragBox is the box of the block the drag carries, in document
// coordinates: the column it occupies, from its first line to its last.
func (e *Editor) blockDragBox() (ui.Rect, bool) {
	for _, b := range e.visibleBlocks() {
		if e.blockDrag.from >= b.start && e.blockDrag.from <= b.end {
			return ui.Rect{X: e.colX, Y: b.top, W: e.colW, H: b.bottom - b.top}, true
		}
	}
	return ui.Rect{}, false
}

// blockDragBarView shows where the block would land: the accent bar across the
// text column, a real element in the scroll content so it travels with the
// document, slides between boundaries and glows.
func (e *Editor) blockDragBarView(c *ui.Context) {
	bar := e.blockDrag.bar
	if bar.W <= 0 || bar.H <= 0 {
		return
	}
	el := ui.Box(c.Key(blockDragBarKey)).Absolute().Left(bar.X).Width(bar.W).Height(bar.H).IgnoreInput(true)
	if !e.blockDrag.barSeeded {
		// First frame of the drag: the bar comes in from nothing rather than
		// appearing whole. Jump seeds the fade; AnimateTo then runs it.
		el.Jump("fade", 0)
		e.blockDrag.barSeeded = true
	}
	el.Top(el.AnimateTo("top", bar.Y, grip.BarMotion)).Opacity(el.AnimateTo("fade", 1, grip.InkMotion))
	el.Draw(func(p *ui.Painter, box ui.Rect) {
		accent := grip.Accent(p.Theme())
		line := ui.Rect{X: box.X, Y: box.Y + (box.H-grip.BarThickness)/2, W: box.W, H: grip.BarThickness}
		// A faint accent glow under the line, as Craft's reads: the bar is lit
		// rather than ruled across the page.
		p.Shadow(line, grip.BarThickness/2, 0, 0, 10, 0, accent.Alpha(0.45))
		grip.Bar(p, box, accent)
	})
}

// blockGhostView shows the block beside the pointer: its own pixels, ghosted,
// in the window's overlay so they ride above everything. It is placed from the
// pointer, never from the block's own corner, and it takes no input: what is
// under it is still the document.
//
// The size starts at the block's own, so a ghost is the block and not a card
// about it. A block over the cap is scaled down to it, keeping its shape: a
// code block too tall to carry follows the hand as a thumbnail. Only a window
// too small for even the capped ghost cuts it, and its end then fades out (see
// paintBlockGhost).
//
// A table is the one block that keeps its own size whatever the window: rows
// and columns are its meaning, so a thumbnail of it would say less about where
// the block lands than the grid does. Its ghost is neither scaled to the
// window's share nor kept inside the window: it follows the pointer past the
// page column and the window's edge, which is where a wide table is read
// anyway. This is an exception, not the rule; see
// docs/block-drag-confinement.md.
func (e *Editor) blockGhostView(c *ui.Context, page ui.Element, px, py float32) {
	box, ok := e.blockGhostBox()
	if !ok {
		return
	}
	winW, winH := c.Size()
	free := e.blockGhostOverflows()
	w, h, scale, cutH := box.W, box.H, float32(1), false
	if !free {
		w, h, scale, cutH = blockGhostSize(box.W, box.H, winW, winH)
	}
	if w <= 0 || h <= 0 {
		return
	}
	g := &e.blockDrag.ghost
	if g.lineStart != e.blockDrag.from || g.w != w || g.h != h || g.cutH != cutH {
		// A new block, or a window that changed under the drag: the old bitmap
		// is the wrong size for the box the ghost shows, so the paint takes a
		// new one before the overlay draws it.
		*g = blockGhost{lineStart: e.blockDrag.from, w: w, h: h, scale: scale, cutH: cutH}
	}
	// The ghost follows the pointer, down and to the right. Every block but a
	// table is kept inside the window.
	bounds := page.Bounds()
	x := bounds.X + px + blockGhostOffsetX
	y := bounds.Y + py + blockGhostOffsetY
	if !free {
		x = max(min(x, winW-w-blockGhostMargin), blockGhostMargin)
		y = max(min(y, winH-h-blockGhostMargin), blockGhostMargin)
	}
	g.rect = ui.Rect{X: x, Y: y, W: w, H: h}
	zlayers.Build(c, zlayers.BlockToolbar, func() {
		ui.Box(c.Key(blockGhostKey)).Absolute().Left(x).Top(y).Width(w).Height(h).
			// The block's own pixels, so no border, no radius and no card: at
			// this alpha the shape of the block is what says it is lifted.
			Opacity(blockGhostAlpha).IgnoreInput(true).
			Draw(func(p *ui.Painter, box ui.Rect) { e.paintBlockGhost(p, box) })
	})
}

// blockGhostOverflows reports whether the dragged block's ghost may keep its
// own size and leave the window: true for a table, and only for a table. A
// table is a structure, and where its rows and columns fall is what a reader
// judges the drop by; a scaled-down grid would lose exactly that. Every other
// block is still capped by the window's share and kept inside its margin (see
// blockGhostView and docs/block-drag-confinement.md).
func (e *Editor) blockGhostOverflows() bool {
	return e.blockGhostTable() != nil
}

// blockGhostTable returns the table the drag carries, or nil. A table's ghost
// is the table and not the slice its slot shows: its box is the whole grid, so
// a table wider than its column keeps every column, and one taller than the
// window keeps every row.
func (e *Editor) blockGhostTable() *leaf {
	l := e.blockLeafAt(e.blockDrag.from)
	if l == nil || l.kind != kTable || l.geom == nil {
		return nil
	}
	return l
}

// blockGhostSize returns the size a block of w×h shows at as a drag's ghost,
// the scale its box is shrunk by, and whether the window still cuts it. The
// cap is the window's share, so a column-wide block keeps its own size in a
// normal window and only a block too large for the window shrinks; the scale is
// never more than 1, so a small block is never blown up.
func blockGhostSize(w, h, winW, winH float32) (gw, gh, scale float32, cutH bool) {
	if w <= 0 || h <= 0 {
		return 0, 0, 0, false
	}
	maxW, maxH := blockGhostShareW*winW, blockGhostShareH*winH
	if maxW <= 0 || maxH <= 0 {
		return 0, 0, 0, false
	}
	scale = min(1, min(maxW/w, maxH/h))
	gw, gh = w*scale, h*scale
	// The cap leaves the window's margin on its own; only a window too small
	// for the cap itself has to cut what it shows.
	fitW, fitH := winW-2*blockGhostMargin, winH-2*blockGhostMargin
	if gw > fitW || gh > fitH {
		gw, gh = min(gw, fitW), min(gh, fitH)
		cutH = true
	}
	return gw, gh, scale, cutH
}

// blockGhostRaster returns the size a block's bitmap is taken at: the block's
// own, scaled down so that neither axis passes blockGhostRasterCap. The whole
// block is kept, since what is drawn is a thumbnail of it, not a crop.
func blockGhostRaster(w, h float32) (float32, float32) {
	r := min(1, min(blockGhostRasterCap/w, blockGhostRasterCap/h))
	return w * r, h * r
}

// blockGhostBox is the box of the block a drag carries, in document
// coordinates: its leaves' own boxes and the quotation bars of the containers
// around them, which are part of what the block paints. Its width is the
// block's, not the column's, so a narrow table or a picture keeps its size.
//
// A table is the one case where the box is not taken from a viewport at all:
// it is the whole grid, from the table's content origin, at l.geom.w by l.h.
// A table wider than its column has more columns than the slot shows, and a
// table taller than the window has more rows than it shows; both are part of
// the thing the drag carries, and both must be in the ghost
// (docs/block-drag-confinement.md).
func (e *Editor) blockGhostBox() (ui.Rect, bool) {
	if e.blockDrag.from < 0 {
		return ui.Rect{}, false
	}
	if t := e.blockGhostTable(); t != nil {
		// tableContentX is the origin the grid is laid out from: l.x minus the
		// table's horizontal scroll. The viewport's X would move the ghost
		// with the scroll and cut the columns scrolled off to the left.
		return ui.Rect{X: tableContentX(t), Y: t.y, W: t.geom.w, H: t.h}, true
	}
	for _, b := range e.visibleBlocks() {
		if e.blockDrag.from < b.start || e.blockDrag.from > b.end {
			continue
		}
		var x0, x1 float32
		found := false
		for _, l := range e.visibleLeaves {
			if l.lineStart < b.start || l.lineStart > b.end {
				continue
			}
			vp := blockViewport(l)
			right := vp.X + min(blockContentWidth(l), vp.W)
			if !found {
				x0, x1, found = vp.X, right, true
			} else {
				x0, x1 = min(x0, vp.X), max(x1, right)
			}
			// A quotation's bar stands in the column, left of the text it
			// opens: the block paints it, so the block's box holds it.
			cx := e.colX
			for _, c := range l.conts {
				if c.kind == cQuote && !isCalloutContainer(c) {
					x0 = min(x0, cx)
				}
				cx += e.indentOf([]cont{c})
			}
		}
		if !found || x1 <= x0 {
			return ui.Rect{}, false
		}
		return ui.Rect{X: x0, Y: b.top, W: x1 - x0, H: b.bottom - b.top}, true
	}
	return ui.Rect{}, false
}

// blockGhostSnapshot takes the block a drag carries into a bitmap, once for
// the drag: the frame this paint pass just built holds exactly what the block
// paints, so the ghost is a copy of the block rather than a second drawing of
// its source. The frame's part over the block's box is filtered out of it and
// moved to the bitmap's corner; the drag's own chrome, the caret and the bars
// are not in it, because the pass adds them after this point.
func (e *Editor) blockGhostSnapshot(p *ui.Painter, ox, oy float32) {
	g := &e.blockDrag.ghost
	if g.canvas != nil || g.lineStart != e.blockDrag.from || g.w <= 0 || g.h <= 0 {
		return
	}
	box, ok := e.blockGhostBox()
	if !ok || box.W <= 0 || box.H <= 0 {
		return
	}
	s := &e.renderScratch
	// The bitmap is the block at raster size, taken from the box the frame
	// holds. A ghost the window cuts is taken at the size it shows, from the
	// block's corner, as it always was; a scaled ghost is taken whole, at the
	// block's own size capped for memory, and painted at that scale, so what
	// shrinks is the bitmap and not what it holds.
	area := ui.Rect{X: ox + box.X, Y: oy + box.Y, W: g.w, H: g.h}
	rw, rh, paintScale := g.w, g.h, float32(1)
	if !g.cutH {
		area.W, area.H = box.W, box.H
		rw, rh = blockGhostRaster(box.W, box.H)
		paintScale = rw / box.W
	}
	frame := render.Frame{
		Revision: e.Session.Revision(),
		Viewport: ui.Rect{W: area.W, H: area.H},
		Style:    e.renderStyle(),
		Behind:   blockGhostOverlays(s.behind, area),
		Blocks:   blockGhostBlocks(s.blocks, area),
		InFront:  blockGhostOverlays(s.inFront, area),
	}
	if e.blockGhostOverflows() {
		// A table's grid paints inside the slot that scrolls it, and every
		// block and rule carries that slot's clip. The ghost is the whole
		// grid, so the clip must not travel with it into the bitmap: what the
		// slot cut away is exactly what the table's ghost has to show.
		unclipBlockGhost(frame.Blocks, frame.Behind, frame.InFront)
	}
	cv := ui.NewCanvas(int(math.Ceil(float64(rw))), int(math.Ceil(float64(rh))))
	cv.Draw(p, func(cp *ui.Painter) {
		if paintScale == 1 {
			render.Paint(cp, frame, s.resources.ports())
			return
		}
		// The block is laid out at its own size, so a bitmap capped for
		// memory is painted through a scale that fits the whole of it.
		cp.Transform(ui.Scaling(paintScale, paintScale), 0, 0, func() {
			render.Paint(cp, frame, s.resources.ports())
		})
	})
	g.canvas = cv
	g.rasterW, g.rasterH = rw, rh
}

// blockGhostBlocks copies the blocks of a painted frame that lie in area, moved
// so that the area's corner is the copy's origin. A block's children keep
// their place inside it: an embed places them from its own box when it paints.
func blockGhostBlocks(blocks []render.Block, area ui.Rect) []render.Block {
	var out []render.Block
	for _, b := range blocks {
		if !overlapsArea(b.Bounds, area) {
			continue
		}
		b.Bounds.X, b.Bounds.Y = b.Bounds.X-area.X, b.Bounds.Y-area.Y
		if b.Clip.W > 0 && b.Clip.H > 0 {
			b.Clip.X, b.Clip.Y = b.Clip.X-area.X, b.Clip.Y-area.Y
		}
		b.TextX, b.TextY = b.TextX-area.X, b.TextY-area.Y
		out = append(out, b)
	}
	return out
}

// blockGhostOverlays is blockGhostBlocks for the overlays a frame paints: the
// quotation bars, the callout cards, the markers and the pictures' panels.
func blockGhostOverlays(overlays []render.Overlay, area ui.Rect) []render.Overlay {
	var out []render.Overlay
	for _, o := range overlays {
		bounds := o.Bounds
		if o.Kind == render.PolylineOverlay && (bounds.W <= 0 || bounds.H <= 0) {
			// A stroke has its points, not a box: a task's tick is one.
			for _, pt := range o.Points {
				bounds = unionRect(bounds, ui.Rect{X: pt[0], Y: pt[1]})
			}
		}
		if o.Kind == render.LayoutOverlay {
			bounds = unionRect(bounds, ui.Rect{X: o.X, Y: o.Y, W: 1, H: 1})
		}
		if !overlapsArea(bounds, area) {
			continue
		}
		o.Bounds.X, o.Bounds.Y = o.Bounds.X-area.X, o.Bounds.Y-area.Y
		if o.Clip.W > 0 && o.Clip.H > 0 {
			o.Clip.X, o.Clip.Y = o.Clip.X-area.X, o.Clip.Y-area.Y
		}
		o.X, o.Y = o.X-area.X, o.Y-area.Y
		if len(o.Points) > 0 {
			pts := make([][2]float32, len(o.Points))
			for i, pt := range o.Points {
				pts[i] = [2]float32{pt[0] - area.X, pt[1] - area.Y}
			}
			o.Points = pts
		}
		out = append(out, o)
	}
	return out
}

// unclipBlockGhost drops the clips a painted frame imposed on what a ghost
// copies. A table's grid and its cells are painted inside the slot that scrolls
// it, so every one of them carries the slot's clip; the ghost is the whole grid
// and must not inherit the crop that the slot exists to make. The ghost's own
// element still clips it to the window while it shows.
func unclipBlockGhost(blocks []render.Block, overlays ...[]render.Overlay) {
	for i := range blocks {
		blocks[i].Clip, blocks[i].ClipRadius = ui.Rect{}, 0
	}
	for _, group := range overlays {
		for i := range group {
			group[i].Clip, group[i].ClipRadius = ui.Rect{}, 0
		}
	}
}

// overlapsArea reports whether a painted box lies at all in area. A box with
// no extent is the point it is at.
func overlapsArea(r, area ui.Rect) bool {
	if r.W <= 0 || r.H <= 0 {
		return r.X >= area.X && r.X <= area.X+area.W && r.Y >= area.Y && r.Y <= area.Y+area.H
	}
	return r.X < area.X+area.W && r.X+r.W > area.X && r.Y < area.Y+area.H && r.Y+r.H > area.Y
}

// unionRect grows r to hold b.
func unionRect(r, b ui.Rect) ui.Rect {
	if b.W <= 0 || b.H <= 0 {
		return r
	}
	if r.W <= 0 || r.H <= 0 {
		return b
	}
	x0, y0 := min(r.X, b.X), min(r.Y, b.Y)
	x1, y1 := max(r.X+r.W, b.X+b.W), max(r.Y+r.H, b.Y+b.H)
	return ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// paintBlockGhost shows the block's bitmap in the ghost's box. The bitmap is
// the block at rasterW×rasterH, and the box is what it shows at, so a scaled
// ghost is the whole block drawn down to the thumbnail's size, while a ghost
// the window cut shows only the part that fits, at the block's own scale.
func (e *Editor) paintBlockGhost(p *ui.Painter, box ui.Rect) {
	g := &e.blockDrag.ghost
	if g.canvas == nil || box.W <= 0 || box.H <= 0 {
		return
	}
	img := g.canvas.Bitmap()
	// The bitmap is the block at rasterW×rasterH; the box is the size that
	// shows, so ImageRegion stretches the whole block down into a scaled
	// ghost's box and leaves it alone in a cut one, whose bitmap is already
	// the size it shows.
	src := ui.Rect{W: g.rasterW, H: g.rasterH}
	shownH := box.H
	if g.cutH {
		// The block goes on below the window: its last band thins out instead
		// of ending on a line the eye would read as its end.
		src.H = max(box.H-blockGhostFadeH, 0)
		shownH = src.H
	}
	p.ImageRegion(img, src, ui.Rect{X: box.X, Y: box.Y, W: box.W, H: shownH}, ui.ImageOptions{})
	if fade := box.H - shownH; fade > 0 {
		for i := 0; i < blockGhostFadeSteps; i++ {
			t0 := float32(i) / float32(blockGhostFadeSteps)
			t1 := float32(i+1) / float32(blockGhostFadeSteps)
			p.ImageRegion(img,
				ui.Rect{X: 0, Y: src.H + fade*t0, W: src.W, H: fade * (t1 - t0)},
				ui.Rect{X: box.X, Y: box.Y + shownH + fade*t0, W: src.W, H: fade * (t1 - t0)},
				ui.ImageOptions{Tint: ui.RGBA(255, 255, 255, 1-t1)})
		}
	}
}

// paintBlockBar draws one block-boundary bar. box is in document coordinates
// and bounds is where the document's origin sits in the window, so the bar
// travels with the scroll whoever paints it: a block drag and a dropped link
// point at a boundary with the same 2 DIP line.
func (e *Editor) paintBlockBar(p *ui.Painter, box, bounds ui.Rect, color ui.Color) {
	grip.Bar(p, ui.Rect{X: bounds.X + box.X, Y: bounds.Y + box.Y, W: box.W, H: box.H}, color)
}

// blockBox is one top-level block as a move sees it: the source lines it
// holds, and its box in document coordinates.
type blockBox struct {
	start, end  int
	top, bottom float32
}

// visibleBlocks lists the document's top-level blocks in order, with the box
// each one's lines occupy. A block inside a folded section has no box and no
// boundary: the pointer cannot mark what the layout does not show.
func (e *Editor) visibleBlocks() []blockBox {
	e.layoutIfNeeded()
	leaves := e.visibleLeaves
	boxes := make([]blockBox, 0, len(leaves))
	li := 0
	e.eachTopBlock(func(b syntax.IncrementalBlock) bool {
		for li < len(leaves) && leaves[li].lineStart < b.Start {
			li++
		}
		first := li
		for li < len(leaves) && leaves[li].lineStart <= b.End {
			li++
		}
		if first == li {
			return true
		}
		last := leaves[li-1]
		boxes = append(boxes, blockBox{
			start: b.Start, end: b.End,
			top:    e.virtualYFor(leaves[first]),
			bottom: e.virtualYFor(last) + last.h,
		})
		return true
	})
	return boxes
}

// blockDragTarget returns where the block starting at from would land at
// document y: the bar's box and the place the block's lines are written to.
// The boundary nearest the pointer wins; the one above or below the block
// itself is that block's own place, so it offers nothing — the move would
// write the block back where it was.
func (e *Editor) blockDragTarget(y float32, from int) (ui.Rect, linkDropPlace, bool) {
	blocks := e.visibleBlocks()
	if len(blocks) == 0 {
		return ui.Rect{}, linkDropPlace{}, false
	}
	own := -1
	for i, b := range blocks {
		if from >= b.start && from <= b.end {
			own = i
			break
		}
	}
	best, place := e.nearestBoundary(blocks, y)
	if own >= 0 && (best == own || best == own+1) {
		return ui.Rect{}, linkDropPlace{}, false
	}
	return e.boundaryBar(blocks, best), place, true
}

// blockDragBar returns the bar's box at the boundary nearest document y,
// whether or not the drop would take it. A drag in flight always marks a
// boundary: the block's own place refuses the move, and the bar still shows
// where the nearest boundary is; above the first block or below the last it
// sits at that end.
func (e *Editor) blockDragBar(y float32) (ui.Rect, bool) {
	blocks := e.visibleBlocks()
	if len(blocks) == 0 {
		return ui.Rect{}, false
	}
	best, _ := e.nearestBoundary(blocks, y)
	return e.boundaryBar(blocks, best), true
}

// nearestBoundary returns the index of the boundary nearest y and its place:
// the boundary above blocks[j] is the next block's first line, and the last
// boundary is the end of the document, where the document's own rule puts a
// block after the one above it.
func (e *Editor) nearestBoundary(blocks []blockBox, y float32) (int, linkDropPlace) {
	gap := func(j int) (float32, linkDropPlace) {
		if j == len(blocks) {
			last := blocks[j-1]
			return last.bottom, e.linkPlaceAfter(last.end)
		}
		return blocks[j].top, blockPlaceBefore(blocks[j].start)
	}
	best, bestD := -1, float32(0)
	for j := 0; j <= len(blocks); j++ {
		gapY, _ := gap(j)
		if d := abs(gapY - y); best < 0 || d < bestD {
			best, bestD = j, d
		}
	}
	_, place := gap(best)
	return best, place
}

// boundaryBar is the bar's box on boundary j of blocks: across the text
// column, two DIP of accent centred in the band the caller fills.
func (e *Editor) boundaryBar(blocks []blockBox, j int) ui.Rect {
	y := blocks[len(blocks)-1].bottom
	if j < len(blocks) {
		y = blocks[j].top
	}
	return ui.Rect{X: e.colX, Y: y - 1, W: e.colW, H: grip.BarThickness + 2}
}

// blockPlaceBefore is where a block moved above the block starting at start
// goes: on that line, with the blank line after it that keeps it from joining
// the block it now follows. It is the place linkPlaceAtStart gives the
// document's first block, for any block.
func blockPlaceBefore(start int) linkDropPlace {
	return linkDropPlace{offset: start, after: "\n\n", block: true}
}

// selectBlock takes a block whole, as a plain press on its handle does: its
// lines are the selection, so the next copy, cut or edit is about all of it,
// and the caret does not move into the text.
func (e *Editor) selectBlock(l *leaf) {
	span, ok := e.blockSpanAt(l.lineStart)
	if !ok {
		return
	}
	e.finishBlockInput()
	e.block = nil
	e.clearTableSelectionSession()
	e.tableHandleDrag = nil
	e.dropPhantom()
	e.clearVimImageRow()
	e.vimOneStop.active = false
	e.vimImageEnter.active = false
	e.vimBlockSlide.active = false
	e.setSessionSelection(span.start, span.end)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.wantReveal = false
	// The session selection is the state the next edit acts on; this marker
	// only lets the block paint the selection it shares with the gutter grip,
	// without opening its Markdown source.
	e.selectedBlockLine, e.selectedBlockSet = l.lineStart, true
	e.invalidate()
	if !e.focused {
		// Taking a block whole is a press's doing, not a move: the view keeps
		// the place the person was reading (see focusWithoutScroll).
		e.focusWithoutScroll()
	}
}

// blockSelected reports whether a plain press picked this block, by the gutter
// grip or by a click on a picture. Setting it is selectBlock's job, so both
// entry points share one state.
func (e *Editor) blockSelected(l *leaf) bool {
	return l != nil && e.selectedBlockSet && e.selectedBlockLine == l.lineStart
}

// blockSpan is a block as a move sees it: the lines that carry it, and the
// range a move takes out of the source, the blank separator included so the
// file keeps the blank lines it has.
type blockSpan struct {
	start, end       int
	cutStart, cutEnd int
}

// blockSpanAt returns the top-level block holding off as a move sees it. A
// move is about whole lines — a list or a quotation goes as one piece — so the
// span runs from the first line's start to the end of the last one.
func (e *Editor) blockSpanAt(off int) (blockSpan, bool) {
	if e == nil {
		return blockSpan{}, false
	}
	e.layoutIfNeeded()
	src := e.Source()
	var start, end int
	if b, ok := e.topBlockAt(off); ok {
		start, end = b.Start, b.End
	} else if l := e.leafAt(off); l != nil && !l.frontMatter {
		// Source no block holds — a link reference definition — is a block of
		// its own on the top level, as the link drop reads it.
		start, end = l.lineStart, e.topBlockEnd(l)
	} else {
		return blockSpan{}, false
	}
	start = max(0, min(start, len(src)))
	span := blockSpan{start: start, end: lineEndAt(src, max(start, min(end, len(src))))}
	span.cutStart, span.cutEnd = span.start, min(len(src), span.end+1)
	// One blank separator travels with the block: the one below it, so a move
	// leaves the same number of blank lines behind. At the end of the
	// document there is none below, and the one above is the separator.
	if span.cutEnd < len(src) && blankLineAt(src, span.cutEnd) {
		span.cutEnd = min(len(src), lineEndAt(src, span.cutEnd)+1)
	} else if span.cutEnd >= len(src) && span.cutStart > 0 {
		if above := lineStartAt(src, span.cutStart-1); above < span.cutStart && blankLineAt(src, above) {
			span.cutStart = above
		}
	}
	return span, true
}

// moveBlockTo moves the block starting at lineStart into place, as one step of
// undo, and leaves the caret at the moved block's new start. It reports
// whether the source changed: a place that is the block's own writes it back
// unchanged, and changes nothing.
func (e *Editor) moveBlockTo(lineStart int, place linkDropPlace) bool {
	span, ok := e.blockSpanAt(lineStart)
	if !ok || place.offset < 0 {
		return false
	}
	own := place.offset >= span.cutStart && place.offset <= span.cutEnd
	if own {
		return false
	}
	e.layoutIfNeeded()
	src := e.Source()
	text := place.before + src[span.start:span.end] + place.after
	caret := place.offset + len(place.before)
	e.dropPhantom()
	e.breakCoalescing()
	e.begin(stepEdit)
	// A move is a cut and a write, and each moves the other's offsets: the
	// later one goes first, so both keep the offsets the source had when they
	// were computed.
	if place.offset >= span.cutEnd {
		caret -= span.cutEnd - span.cutStart
		e.replace(place.offset, place.offset, text)
		e.replace(span.cutStart, span.cutEnd, "")
	} else {
		e.replace(span.cutStart, span.cutEnd, "")
		e.replace(place.offset, place.offset, text)
	}
	e.commit(caret, caret)
	e.breakCoalescing()
	e.invalidate()
	return e.Source() != src
}
