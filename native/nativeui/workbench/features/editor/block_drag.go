package editor

import (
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
	// blockGripW and blockGripH are the grip's box: the table's row handle
	// box, so a block affordance has one shape wherever it is dragged from.
	blockGripW float32 = 10
	blockGripH float32 = 24
	// blockGripGap is the room the grip keeps from the text it belongs to: it
	// sits wholly in the gutter, where no word is under it.
	blockGripGap float32 = 18
)

// blockGripDrag is the value a grip drags: the block's first line. A block
// moves within its own document, so no other surface asks for the value and
// the editor is both its source and its one target.
type blockGripDrag struct{ lineStart int }

// blockDragState is the block move in flight, from the frame the grip is
// pressed to the frame the release ends it. The session is what keeps it
// across frames: a grip nothing reported has let go, so a released handle
// cannot leave a bar behind. held says the press is still on a handle, so that
// handle stays under the pointer instead of following it; from is the block's
// first line, which the press named; dragging says a grip reported the drag in
// the frame being built, and bar is the boundary the move would land in, in
// document coordinates.
type blockDragState struct {
	session  dnd.Session
	from     int
	held     bool
	dragging bool
	bar      ui.Rect
}

// blockGripKey keys one block's grip, so its hover state follows the block and
// not the position it has among its siblings.
type blockGripKey struct{ lineStart int }

// blockDragZoneKey keys the editor-wide target of a grip drag, apart from the
// grip it serves.
const blockDragZoneKey = "block-drag-zone"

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

// blockGripRect returns the grip's box in document coordinates: centred on the
// block's first line, in the gutter left of the block's text. ok is false when
// the window leaves no gutter to put it in.
func (e *Editor) blockGripRect(l *leaf) (ui.Rect, bool) {
	r, ok := e.caretRect(l.start)
	if !ok {
		return ui.Rect{}, false
	}
	x := max(l.x-blockGripGap, 0)
	if x+blockGripW > l.x {
		// A narrow window leaves no gutter: the grip would cover the very
		// text it belongs to, so the block has none.
		return ui.Rect{}, false
	}
	return ui.Rect{X: x, Y: r.Y + r.H/2 - blockGripH/2, W: blockGripW, H: blockGripH}, true
}

// blockGripView builds one block's grip: the drag source of a block move and,
// on a plain press, the block's whole source as the selection. The element
// keeps the keyboard focus, so taking a block by its handle does not end the
// editing the pointer started elsewhere.
func (e *Editor) blockGripView(c *ui.Context, l *leaf, r ui.Rect) {
	label := locales.EditorDragBlock()
	el := ui.Box(c.Key(blockGripKey{lineStart: l.lineStart})).Absolute().Left(r.X).Top(r.Y).Width(r.W).Height(r.H).
		KeepFocus().Label(label).Tooltip(label).Cursor(ui.CursorGrab).
		Drag(blockGripDrag{lineStart: l.lineStart}).
		OnClick(func() { e.selectBlock(l) })
	_, _, over := el.PointerPosition()
	dark := c.Theme().Dark
	el.Draw(func(p *ui.Painter, box ui.Rect) {
		if over {
			// Over the handle itself the dots sit on a soft plate, as the
			// table's handle does: the plate is what says where a drag starts.
			p.Fill(box, uiMarkdownColor(theme.MarkdownColors(dark).TableControlBackground), 5)
		}
		grip.Grip(p, box, grip.Vertical, grip.Ink(p.Theme(), dark))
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
			e.blockDrag.from, e.blockDrag.held = l.lineStart, true
			e.Focus()
		case ui.InputPointerMove:
			// The handle stands over the document and takes the moves the text
			// beside it would: the editor's hover — a link's, a wiki preview's
			// — follows the pointer instead of staying where the handle began.
			e.hover(r.X+ev.X, r.Y+ev.Y)
		case ui.InputPointerUp:
			e.blockDrag.held = false
		}
		return false
	})
	if e.blockDrag.session.TrackLive(el) {
		e.blockDrag.dragging = true
	}
}

// blockDragView is the target of a grip drag: while one is in flight the whole
// document takes the block, so a release anywhere over it moves the block, and
// a release anywhere else moves nothing. The element takes only the grip's
// value, so it cannot take a link or a file dragged from another surface.
func (e *Editor) blockDragView(c *ui.Context) {
	if !e.blockDrag.session.Active() {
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
// the pointer says which boundary the block would land in, and the bar is kept
// for the draw that shows it. A frame no grip reported has no bar, so the
// handle and the bar always go together.
func (e *Editor) blockDragFrame(page ui.Element) {
	e.blockDrag.bar = ui.Rect{}
	if !e.blockDrag.dragging || e.blockDrag.from < 0 {
		return
	}
	_, y, inside := page.PointerPosition()
	if !inside {
		return
	}
	if bar, _, ok := e.blockDragTarget(y+e.scroll.Y, e.blockDrag.from); ok {
		e.blockDrag.bar = bar
	}
}

// paintBlockDrag draws the bar a grip drag shows, above the text it would
// change: the boundary the block lands in, across the text column, in the
// colour the table's insertion bar uses.
func (e *Editor) paintBlockDrag(p *ui.Painter, bounds ui.Rect) {
	bar := e.blockDrag.bar
	if bar.W <= 0 || bar.H <= 0 {
		return
	}
	e.paintBlockBar(p, bar, bounds, grip.Accent(p.Theme()))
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
	// gap returns the boundary above blocks[j]: the next block's first line,
	// and its place. The last boundary is the end of the document, where the
	// document's own rule puts a block after the one above it.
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
	if own >= 0 && (best == own || best == own+1) {
		return ui.Rect{}, linkDropPlace{}, false
	}
	gapY, place := gap(best)
	return ui.Rect{X: e.colX, Y: gapY - 1, W: e.colW, H: grip.BarThickness + 2}, place, true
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
	e.setSessionSelection(span.start, span.end)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.wantReveal = false
	e.invalidate()
	if !e.focused {
		e.Focus()
	}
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
