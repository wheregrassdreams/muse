package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"

	"muse/locales"
	"muse/nativeui/workbench/framework/components/grip"
	"muse/nativeui/workbench/framework/dnd"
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
	// blockGripGap is the room the grip keeps from the text it belongs to: it
	// sits wholly in the gutter, where no word is under it, 8 DIP clear of the
	// first column as the table's handle is.
	blockGripGap float32 = 20
	// blockDragFadeAlpha is how much of the page covers the block a drag
	// carries: enough that it reads as a pale copy, little enough that its
	// shape stays legible.
	blockDragFadeAlpha float32 = 0.55
)

// The block drag's floating pieces: the card that follows the pointer and the
// paper it is cut from. It reads as a lifted tab, the way the app's block
// action buttons do.
const (
	blockGhostFont   float32 = 13
	blockGhostPadX   float32 = 10
	blockGhostPadY   float32 = 6
	blockGhostMaxW   float32 = 260
	blockGhostRadius float32 = 8
	// blockGhostOffsetX and blockGhostOffsetY put the card just clear of the
	// pointer, down and to the right, so the hand does not cover its text.
	blockGhostOffsetX float32 = 12
	blockGhostOffsetY float32 = 8
	// blockGhostMargin is the least room the card keeps from the window's edge
	// when it is clamped.
	blockGhostMargin float32 = 8
	blockGhostLift   float32 = 0.06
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
}

// blockGripKey keys one block's grip, so its hover state follows the block and
// not the position it has among its siblings.
type blockGripKey struct{ lineStart int }

// blockDragZoneKey keys the editor-wide target of a grip drag, apart from the
// grip it serves.
const blockDragZoneKey = "block-drag-zone"

// blockDragFadeKey, blockDragBarKey and blockGhostKey key the three pieces a
// drag shows: the page over the block it carries, the boundary bar, and the
// card at the pointer.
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
// A line between blocks belongs to no block, a table has its own edge handles,
// and a drag of text or of a table row takes the pointer for itself: none of
// them shows a grip.
func (e *Editor) gripBlock(pointer ui.Point) *leaf {
	if e.dragging || e.tableHandleDrag != nil {
		return nil
	}
	if e.blockDrag.held || e.blockDrag.session.Active() {
		if e.blockDrag.from < 0 {
			return nil
		}
		return e.leafAt(e.blockDrag.from)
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
	if l == nil || l.isLine() || l.frontMatter || l.kind == kTable || e.foldHidden(l) {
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

// blockGripRect returns the grip's box in document coordinates: in the gutter
// left of the block's text, level with what the block starts with. ok is false
// when the window leaves no gutter to put it in.
//
// A block of text takes the grip on its first line. A block that draws as a
// box — a picture, a table, a fence, a formula, an embed — has no caret on its
// first line (a picture's caret stands below the picture), so its grip sits in
// the middle of the box instead of hanging under it.
func (e *Editor) blockGripRect(l *leaf) (ui.Rect, bool) {
	line, ok := e.caretRect(l.start)
	if !ok {
		return ui.Rect{}, false
	}
	y := line.Y + line.H/2
	if e.blockObject(l) {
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
	x := max(l.x-blockGripGap, 0)
	if x+blockGripW > l.x {
		// A narrow window leaves no gutter: the grip would cover the very
		// text it belongs to, so the block has none.
		return ui.Rect{}, false
	}
	return ui.Rect{X: x, Y: y - blockGripH/2, W: blockGripW, H: blockGripH}, true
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
		ZIndex(1).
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
			e.Focus()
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
// state — the grip follows the pointer again, the bar and the card are gone,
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
// over the block and the card at the pointer are built from it. They are built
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

// blockGhostView draws the block beside the pointer: its first line on a card
// of paper, in the window's overlay so it rides above everything. It is placed
// from the pointer on the first dragged frame, never from the block's own
// corner, and it takes no input: what is under it is still the document.
func (e *Editor) blockGhostView(c *ui.Context, page ui.Element, px, py float32) {
	line := e.blockDragLine()
	if line == "" {
		return
	}
	dark := e.lk.dark
	span := ui.Span{Text: line, Font: e.lk.font, Size: blockGhostFont, Color: e.lk.text}
	tw, th := c.MeasureText(0, span)
	w := min(blockGhostMaxW, tw+2*blockGhostPadX)
	h := th + 2*blockGhostPadY
	// The card follows the pointer, down and to the right, and is kept inside
	// the window.
	bounds := page.Bounds()
	winW, winH := c.Size()
	x := max(min(bounds.X+px+blockGhostOffsetX, winW-w-blockGhostMargin), blockGhostMargin)
	y := max(min(bounds.Y+py+blockGhostOffsetY, winH-h-blockGhostMargin), blockGhostMargin)
	paper := theme.Paper(dark)
	if dark {
		// As the block action buttons lift their paper in the dark: on a #202020
		// page a card of the same colour would not read as raised.
		paper = paper.Mix(ui.RGB(255, 255, 255), blockGhostLift)
	}
	shade := ui.RGBA(0, 0, 0, 0.12)
	if dark {
		shade = ui.RGBA(0, 0, 0, 0.35)
	}
	ui.Overlay(c, func() {
		ui.Box(c.Key(blockGhostKey)).Absolute().Left(x).Top(y).Width(w).Height(h).
			Radius(blockGhostRadius).Background(paper.Alpha(0.96)).
			Border(1, theme.PaperBorder(dark)).
			Shadow(0, 6, 18, 0, shade).
			IgnoreInput(true).Padding(blockGhostPadY, blockGhostPadX).
			Children(func() {
				ui.Text(c, line).FontSize(blockGhostFont).TextColor(e.lk.text).
					Font(e.lk.font).MaxLines(1).Ellipsis("…")
			})
	})
}

// blockDragLine returns the first line of the dragged block's source as the
// card shows it: trimmed, so a list's marker or a heading's hashes still read
// as the block's own first words.
func (e *Editor) blockDragLine() string {
	src := e.Source()
	if e.blockDrag.from < 0 || len(src) == 0 {
		return ""
	}
	start := lineStartAt(src, min(e.blockDrag.from, len(src)))
	return strings.TrimSpace(src[start:lineEndAt(src, start)])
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
		e.Focus()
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
