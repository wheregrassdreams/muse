package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	tablemodel "github.com/wheregrassdreams/tarn/editor/core/markdown/table"
	helix "github.com/wheregrassdreams/tarn/editor/core/text/helix"
	editorinput "github.com/wheregrassdreams/tarn/editor/core/text/input"
	"github.com/wheregrassdreams/tarn/editor/core/text/layout"
	"github.com/wheregrassdreams/tarn/internal/editor/blockcaps"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	tableui "github.com/wheregrassdreams/tarn/internal/editor/blocks/table"
	mygoinputadapter "github.com/wheregrassdreams/tarn/internal/editor/inputadapter"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"strings"
)

// tableCellDragState exists only for the lifetime of a pointer gesture.
type tableCellDragState struct {
	lineStart            int
	anchorRow, anchorCol int
	crossed              bool
}

const inputPointerMove ui.InputKind = 100

// keyInput maps v1's key event to the editor's key path.
func (e *Editor) keyInput(ev ui.KeyEvent) bool {
	return e.input(ui.InputEvent{Kind: ui.InputKeyDown, Key: ev.Key, Physical: ev.Physical, Code: ev.Code, Mods: ev.Mods, Repeat: ev.Repeat})
}

func pointerFromInput(ev ui.InputEvent) ui.PointerEvent {
	return ui.PointerEvent{X: ev.X, Y: ev.Y, Button: ev.Button, Clicks: ev.Clicks, Mods: ev.Mods, Pointer: ev.Pointer, Pressure: ev.Pressure}
}

// pointerInput maps v1's pointer event to the editor's press, drag and release
// path. Moves of a press carry the button pressing, as the old kind did.
func (e *Editor) pointerInput(ev ui.PointerEvent) bool {
	kind := inputPointerMove
	switch ev.Kind {
	case ui.PointerPress:
		kind = ui.InputPointerDown
	case ui.PointerRelease, ui.PointerCancel:
		kind = ui.InputPointerUp
	}
	return e.input(ui.InputEvent{
		Kind: kind, X: ev.X, Y: ev.Y, Button: ev.Button, Clicks: ev.Clicks,
		Mods: ev.Mods, Pointer: ev.Pointer, Pressure: ev.Pressure,
		Canceled: ev.Kind == ui.PointerCancel,
	})
}

// pointerHover feeds the unpressed pointer to the editor's hover path.
func (e *Editor) pointerHover(x, y float32) bool {
	return e.input(ui.InputEvent{Kind: inputPointerMove, X: x, Y: y})
}

// scrollEvent is the v1 wheel and touchpad path: the editor's own scrolling
// wins where it can take it, and the scroll view scrolls the page otherwise.
func (e *Editor) scrollEvent(ev ui.ScrollEvent) bool {
	// A wheel can arrive before the first draw callback measured the page.
	// The scroll handle's committed bounds are the last frame's truth.
	if e.viewH <= 0 && !!e.scrollHandle.Valid() {
		e.viewH = e.scrollHandle.Bounds().H
	}
	before := e.scroll.Y()
	handled := e.scrollBlock(ev)
	notch := !handled && takeWheelNotch(ev)
	if notch {
		// A mouse wheel's notch is the hand: scroll the page in this event
		// instead of handing it to the scroll container, which glides a notch
		// for 150 ms and would leave the content behind the wheel. A
		// touchpad's precise moves already follow the fingers and are left to
		// the container, as is Shift, which turns the wheel sideways.
		e.scrollDocumentBy(ev.DY)
		handled = true
	}
	// A notch belongs to the reader even where the page has nowhere to go:
	// the coming frame is the hand's, not a reveal's.
	if e.scroll.Y() != before || notch || !handled {
		e.claimReaderScroll()
	}
	// A precise wheel is applied by the scroll container after this handler
	// returns, without marking the editor's own drawings: the smooth caret
	// overlay is a stable viewport sibling and must repaint in this frame at
	// the live document origin.
	e.repaintCaretOverlay()
	return handled
}

// takeWheelNotch reports whether ev is a mouse wheel notch the page should
// apply itself. Touchpads send Precise moves, which the scroll container
// already applies without a glide; Shift turns the wheel sideways, which the
// block and page scroll paths handle.
func takeWheelNotch(ev ui.ScrollEvent) bool {
	return !ev.Precise && ev.DY != 0 && ev.Mods&ui.Shift == 0
}

// input takes the editor's input as it comes: keys, text typed, the edit
// commands of the menus, and the pointer.
func (e *Editor) input(ev ui.InputEvent) bool {
	defer func() {
		e.finishInputTransaction()
		e.invalidate()
	}()
	// The event kind is the editor's own input model; element handlers
	// (OnKey, OnPointer, OnScroll, TextInputClient) feed it.
	switch ev.Kind {
	case ui.InputKeyDown:
		key, ok := mygoinputadapter.KeyEvent(ev)
		return ok && e.DispatchKey(key)
	case ui.InputText:
		event, ok := mygoinputadapter.TextEvent(ev)
		if !ok {
			return false
		}
		if e.Keymap() == "vim" && e.vimController().Mode() == helix.ModeInsert {
			intent, handled := e.Session.HandleVimKey(event)
			if !handled {
				return false
			}
			if intent.Name != "" {
				_, err := e.Session.ExecuteVimIntent(intent)
				return err == nil
			}
			return true
		}
		result, err := e.Session.Dispatch(editorinput.Event{Kind: editorinput.InsertText, Text: event.Text})
		return err == nil && result.Handled
	case ui.InputCompose:
		if !e.ModalAcceptsText() {
			return true
		}
		n := ui.UTF16Len(ev.Text)
		c := min(ui.UTF16Len(string([]rune(ev.Text)[:min(ev.Caret, len([]rune(ev.Text)))])), n)
		e.setComposition(ev.Text, ui.TextInputRange{Start: c, End: c})
		return true
	case ui.InputCommand:
		if !e.ModalAcceptsText() {
			switch ev.Text {
			case "copy", "undo", "redo", "selectAll":
			default:
				return true
			}
		}
		return e.command(ev.Text)
	case ui.InputPointerDown:
		e.pointerX, e.pointerY = ev.X, ev.Y
		if ev.Button == 1 {
			e.layoutIfNeeded()
			e.contextDiagramSource = ""
			e.contextImageAt = -1
			if hit, ok := e.imageAt(ev.X, ev.Y); ok && hit.obj != nil {
				e.contextImagePath = hit.obj.imagePath
				if hit.leaf != nil {
					e.contextImageAt = hit.leaf.lineStart
				}
			} else {
				e.contextImagePath = ""
				if leaf, _, ok := e.diagramBodyAt(ev.X, ev.Y); ok && isMermaid(leaf) {
					e.contextDiagramSource = e.codeText(leaf)
				}
			}
		}
		if ev.Button == 0 {
			if i, ok := e.wikiSuggestionIndexAt(ev.X, ev.Y); ok {
				// The create state's one row has no candidate at index 0:
				// the frame's query names the note to make instead.
				if frame := e.wikiPopup.Frame(); frame.CreateTarget() != "" {
					e.createWikiSuggestion()
				} else {
					e.acceptWikiSuggestion(i)
				}
				return true
			}
			e.layoutIfNeeded()
			if e.scrollbarPointerDown(pointerFromInput(ev)) {
				return true
			}
		}
		// A visible block scrollbar is an overlay interaction, not a text
		// press. Route it before finishing block input or clearing its state so
		// dragging the thumb preserves selections, source mode and caret.
		if ev.Button == 0 {
			e.layoutIfNeeded()
			if l, ok := e.horizontalBarAt(ev.X, ev.Y); ok {
				e.pressBlockHorizontal(l, ev.X)
				return true
			}
		}
		e.finishBlockInput()
		e.block = nil
		handled := e.press(ev)
		e.updateWikiSuggestions()
		return handled
	case inputPointerMove:
		if e.dragScrollbarThumb(pointerFromInput(ev)) {
			return true
		}
		return e.drag(ev)
	case ui.InputPointerUp:
		if e.scrollbarThumb.dragging {
			e.scrollbarThumb.dragging = false
			e.scrollbarThumb.holdUntil = ui.Current().Now().Add(scrollbar.VisibleFor)
			return true
		}
		if e.horizontalDrag != nil {
			e.horizontalDrag = nil
			return true
		}
		if e.imageDrag != nil {
			d := e.imageDrag
			e.imageDrag = nil
			e.resizeImageSource(d.hit, d.gesture.PreviewWidth())
			e.assetGen.Add(1)
			e.invalidate()
			return true
		}
		if e.diagPan != nil {
			e.diagPan = nil
			return true
		}
		if e.diagDrag != nil {
			e.diagDrag = nil
			return true
		}
		if e.pointerDrag.active {
			e.pointerDrag.active = false
			e.pointerDrag.table = nil
			if e.frozen {
				e.frozen = false
				e.setSessionHead(e.normalize(e.Caret(), 1))
			}
			return true
		}
		return false
	}
	return false
}

// DispatchKey sends a backend-neutral key through the editor's keymap and
// requests a frame when the command changes its state. Native adapters should
// translate toolkit keys into editor/input.KeyEvent before calling it.
func (e *Editor) DispatchKey(event editorinput.KeyEvent) bool {
	defer func() {
		e.finishInputTransaction()
		e.invalidate()
	}()
	return e.Session.DispatchKey(event)
}

// finishInputTransaction closes a Session-owned edit batch at the boundary of
// one native input event. A command may apply several source edits internally,
// but an unfinished batch must never escape to the next event and retain the
// Session's transaction lock.
func (e *Editor) finishInputTransaction() {
	if e.editBatch != nil {
		selection := e.Session.Selection()
		e.commit(selection.Anchor, selection.Head)
	}
}

func (e *Editor) page(down, extend bool) {
	r, ok := e.caretRect(e.Caret())
	if !ok {
		return
	}
	if !e.hasGoal {
		e.goalX, e.hasGoal = r.X, true
	}
	h := max(e.viewH-e.lk.size*3, e.lk.size*3)
	target := e.scroll.Y() + h
	if !down {
		target = e.scroll.Y() - h
	}
	target = min(max(target, 0), max(e.docH-e.viewH, e.scroll.MaxY()))
	// The page is the keyboard's own move: it owns the coming frame, so the
	// anchor and a stale reveal cannot pull it back to where the reader was.
	e.claimReaderScroll()
	// Put the caret where the same screen line lands after the page: one page
	// on, at the same place in the viewport. The page then carries it; a
	// follow-up reveal would scroll back to the caret's margin and undo the
	// jump, which used to land a page short.
	screen := max(r.Y-e.scroll.Y(), 0)
	y := target + screen + r.H/2
	off := e.hitTest(e.goalX, y)
	g := e.goalX
	e.setCaretAtPoint(off, y, extend)
	e.wantReveal = false
	// Line rounding can leave the caret's line a fraction above the new
	// viewport top. Put it on the first line that the page really shows.
	if rr, ok := e.caretRect(e.Caret()); ok && rr.Y < target && target > 0 {
		if visible := e.hitTest(e.goalX, target+rr.H*1.5); visible != e.Caret() {
			e.setCaretAtPoint(visible, target+rr.H*1.5, extend)
			e.wantReveal = false
		}
	}
	e.goalX, e.hasGoal = g, true
	e.scroll.ScrollTo(e.scroll.X(), target)
	e.invalidate()
}

func (e *Editor) press(ev ui.InputEvent) bool {
	if ev.Button != 0 {
		return false
	}
	e.layoutIfNeeded()
	x, y := ev.X, ev.Y
	e.pointerX, e.pointerY = x, y
	e.pointerDrag.table, e.tableDocumentRegion = nil, nil
	if h := e.foldChevronAt(x, y); h != nil {
		e.toggleFold(h)
		return true
	}
	if hit, ok := e.imageAt(x, y); ok {
		// The image's preview and source actions are block chrome now, built
		// above the text, so only the resize handle is the text's own hit.
		if media.GripRect(hit.box, e.lk.size).Contains(ui.Point{X: x, Y: y}) {
			e.imageDrag = &imageResizeDrag{hit: hit, gesture: media.NewImageResizeGesture(x, y, hit.obj.w)}
			return true
		}
		// The block says what a press on it means: a picture block selects,
		// whatever its pixels. A pending decode (an animated GIF composes its
		// first frame late), a failed asset, a missing file and a format
		// nothing decodes are all still the block's face, and the press that
		// picks it must not be taken by the preview. A double-click opens the
		// preview; an image in running text, which is not a block of its own,
		// keeps a single press for it.
		selects := hit.leaf != nil && e.clickActionAt(hit.leaf.lineStart) == blockcaps.ClickSelect
		previews := hit.obj != nil && e.opts.OnImagePreview != nil &&
			((!selects && hit.obj.bmp == nil) || (selects && ev.Clicks >= 2))
		if previews {
			e.opts.OnImagePreview(hit.obj.imagePath)
			return true
		}
		// A click on an image body brings it to the middle of the view.
		// A picture block, though, is picked as a block: the press selects it
		// the way the gutter grip does and stops there, so the Markdown source
		// stays closed. The source action still opens it.
		if hit.obj != nil && hit.obj.imageSource.From >= 0 {
			e.centerReveal, e.centerBox = true, hit.box
			// The block says what a press on it means; a picture selects, and
			// any block with no opinion falls through to the caret.
			if selects {
				// A press on the picture itself is the way back from its
				// Markdown line: the picture is the block's face.
				e.dismissPictureEntered(e.vimClock())
				e.selectBlock(hit.leaf)
				return true
			}
		}
	}
	if l, v, box, width, ok := e.diagramBarAt(x, y); ok {
		e.pressDiagramBar(l, v, box, width, x, y)
		return true
	}
	if it, ok := e.taskBoxAt(x, y); ok {
		e.toggleTaskAt(it)
		return true
	}
	if l, v, ok := e.diagramBodyAt(x, y); ok {
		e.diagPan = &diagPan{leaf: l, start: x, from: v.diagX}
		e.cursor = style.CursorGrabbing
		e.invalidate()
		return true
	}
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	off := e.hitTest(x, y)
	if ev.Clicks <= 1 && ev.Mods&(ui.Shift|ui.Cmd|ui.Ctrl|ui.Alt) == 0 {
		if target, ok := e.footnoteTargetAt(off); ok {
			e.NavigateToOffset(target, layout.PageJumpNearest)
			return true
		}
	}
	if target, link := e.wikiLinkHoverAt(x, y, off); target != "" || e.opts.OnWikiLinkHover != nil && e.wikiHover != "" {
		e.setWikiHover(target, link, x, y)
	}
	link := e.linkAt(off)
	if strings.HasPrefix(link, "wiki:") && ev.Mods&ui.Shift == 0 {
		// The block says whether a press on this anchor opens it; the pointer
		// geometry says whether the press is on the visible text.
		if r, ok := e.linkRangeAt(off); ok && e.pointInLink(x, y, r) &&
			e.clickActionAt(off) == blockcaps.ClickOpen {
			// Cmd always follows the link. Otherwise the app's policy decides:
			// a link to the note being edited (or one that does not resolve)
			// must not eat the press, so the caret and a drag selection still
			// work on its text.
			if ev.Mods&ui.Cmd != 0 || e.opts.LinkNavigates == nil || e.opts.LinkNavigates(link) {
				if e.opts.OnLink != nil {
					e.opts.OnLink(link)
				}
				return true
			}
		}
	}
	if ev.Mods&ui.Cmd != 0 && link != "" {
		if e.opts.OnLink != nil {
			e.opts.OnLink(link)
		}
		return true
	}
	if e.Keymap() == "vim" && e.vimController().Mode() != helix.ModeInsert && ev.Mods&ui.Shift == 0 {
		e.modalSetMode(helix.ModeNormal)
		if ev.Clicks <= 1 {
			if _, _, object := e.objectAt(off); !object {
				off = e.vimPointerOffset(off, x, y)
			}
		}
	}
	if len(e.leaves) > 0 && ev.Clicks <= 1 && ev.Mods&ui.Shift == 0 {
		last := e.leaves[len(e.leaves)-1]
		if y > last.y+last.h+e.lk.size*0.5 && e.phantomAtEdge(len(e.leaves)-1, 1) {
			return true
		}
	}
	if ev.Clicks <= 1 && ev.Mods&ui.Shift == 0 && len(e.p.Comments()) > 0 {
		if at, ok := e.gapPhantomAt(y); ok {
			for _, comment := range e.p.Comments() {
				if at >= comment.Start && at <= comment.End {
					e.setCaret(at, false)
					return true
				}
			}
		}
	}
	if ev.Clicks <= 1 && ev.Mods&ui.Shift == 0 && !e.onALine(y) {
		if at, ok := e.gapPhantomAt(y); ok {
			e.setPhantom(&phantom{at: at})
			return true
		}
	}
	e.pointerDrag.active, e.hasGoal = true, false
	if row, col, table := e.tableCellAtPoint(x, y); table != nil && ev.Clicks <= 1 {
		e.pointerDrag.table = &tableCellDragState{lineStart: table.lineStart, anchorRow: row, anchorCol: col}
	}
	if ev.Mods&ui.Shift == 0 {
		e.clearTableSelection()
	}
	switch {
	case ev.Clicks >= 3:
		a, z := e.blockRangeAt(off)
		e.dropPhantom()
		e.setSessionSelection(a, z)
		e.pointerDrag.unit, e.pointerDrag.from = 2, [2]int{a, z}
	case ev.Clicks == 2:
		a, z := e.wordRangeAt(off)
		e.dropPhantom()
		e.setSessionSelection(a, z)
		e.pointerDrag.unit, e.pointerDrag.from = 1, [2]int{a, z}
	default:
		extend := ev.Mods&ui.Shift != 0
		if a, z, object := e.objectAt(off); object && !extend {
			if e.isInlineMathRange(a, z) {
				e.setSessionSelection(a+1, a+1)
				break
			}
			e.dropPhantom()
			e.setSessionSelection(a, z)
			e.pointerDrag.unit, e.pointerDrag.from = 0, [2]int{a, z}
			break
		}
		e.setCaretAtPoint(off, y, extend)
		e.pointerDrag.unit, e.pointerDrag.from = 0, [2]int{e.Session.Selection().Anchor, e.Session.Selection().Anchor}
	}
	e.frozen, e.frozenAt = true, e.Caret()
	// A press is a fresh placement even when it lands on the caret's own
	// offset, which the frame comparison alone cannot see.
	e.restartCaretStill(e.vimClock())
	return true
}

func (e *Editor) drag(ev ui.InputEvent) bool {
	e.pointerX, e.pointerY = ev.X, ev.Y
	if e.horizontalDrag != nil {
		e.dragBlockHorizontal(ev.X)
		return true
	}
	if e.imageDrag != nil {
		if ev.Button != 0 {
			return false
		}
		e.imageDrag.gesture.Drag(ev.X, ev.Y)
		e.assetGen.Add(1)
		e.invalidate()
		return true
	}
	if e.diagPan != nil {
		if ev.Button != 0 {
			e.diagPan = nil
			return false
		}
		e.dragDiagramPan(ev.X)
		return true
	}
	if e.diagDrag != nil {
		if ev.Button != 0 {
			return false
		}
		e.dragDiagramBar(ev.X)
		return true
	}
	if !e.pointerDrag.active || ev.Button != 0 {
		e.hover(ev.X, ev.Y)
		return false
	}
	e.dragTo(ev.X, ev.Y)
	return true
}

func (e *Editor) dragTo(x, y float32) {
	off := e.hitTest(x, y)
	if capture := e.pointerDrag.table; capture != nil {
		if t := e.tableByLineStart(capture.lineStart); t != nil {
			row, col, inside := tableCellIndexAt(t, x, y)
			if inside {
				if row != capture.anchorRow || col != capture.anchorCol {
					capture.crossed = true
				}
				if capture.crossed {
					e.selectTableCellRegion(t, capture.anchorRow, capture.anchorCol, row, col)
					return
				}
			} else if capture.crossed {
				if s := e.tableSelection; s != nil && s.cellRegion {
					v := *s
					e.tableDocumentRegion = &v
				}
				e.pointerDrag.table = nil
			}
		}
	}
	if e.Keymap() == "vim" && (e.vimController().Mode() == helix.ModeNormal || e.vimController().Mode() == helix.ModeVisual) && e.pointerDrag.unit == 0 {
		off = e.vimPointerOffset(off, x, y)
		e.modalSetMode(helix.ModeVisual)
		e.setSessionSelectionMode(true, false)
	}
	e.clearTableSelection()
	a, z := off, off
	switch e.pointerDrag.unit {
	case 1:
		a, z = e.wordRangeAt(off)
	case 2:
		a, z = e.blockRangeAt(off)
	}
	if a < e.pointerDrag.from[0] {
		e.setSessionSelection(e.pointerDrag.from[1], a)
	} else {
		head := max(z, e.pointerDrag.from[1])
		if e.pointerDrag.unit == 0 {
			head = off
		}
		e.setSessionSelection(e.pointerDrag.from[0], head)
	}
	e.structuralSelectionForRange()
}

func (e *Editor) tableCellAtPoint(x, y float32) (row, col int, table *leaf) {
	for _, candidate := range e.leaves {
		if candidate.kind == kTable && candidate.tab != nil && candidate.geom != nil {
			if row, col, ok := tableCellIndexAt(candidate, x, y); ok {
				return row, col, candidate
			}
		}
	}
	return 0, 0, nil
}

func (e *Editor) autoScroll() bool {
	if !e.pointerDrag.active || e.viewH <= 0 {
		return false
	}
	top, bottom := e.scroll.Y(), e.scroll.Y()+e.viewH
	var d float32
	switch {
	case e.pointerY < top:
		d = max((e.pointerY-top)/3, -40)
	case e.pointerY > bottom:
		d = min((e.pointerY-bottom)/3, 40)
	default:
		return false
	}
	y := max(min(e.scroll.Y()+d, e.scroll.MaxY()), 0)
	if y == e.scroll.Y() {
		return false
	}
	e.pointerY += y - e.scroll.Y()
	e.scroll.ScrollTo(e.scroll.X(), y)
	e.dragTo(e.pointerX, e.pointerY)
	return true
}

func (e *Editor) hover(x, y float32) {
	upstream := e.upstream
	defer func() { e.upstream = upstream }()
	e.pointerX, e.pointerY = x, y
	target, link := e.wikiLinkHoverAt(x, y, e.hitTest(x, y))
	e.setWikiHover(target, link, x, y)
	foldHover := -1
	if h := e.foldHeadingAt(x, y); h != nil {
		foldHover = h.lineStart
	}
	if foldHover != e.foldHover {
		e.foldHover = foldHover
		e.invalidate()
	}
	if e.foldChevronAt(x, y) != nil {
		e.cursor = style.CursorPointer
		e.invalidate()
		return
	}
	if _, ok := e.horizontalBarAt(x, y); ok {
		e.cursor = style.CursorDefault
		e.invalidate()
		return
	}
	var hoverLink Range
	off := e.hitTest(x, y)
	if r, ok := e.linkRangeAt(off); ok && e.pointInLink(x, y, r) {
		hoverLink = r
	}
	if hoverLink != e.hoverLink {
		e.hoverLink = hoverLink
		e.leavesLaid = false
		e.invalidate()
	}
	if hit, ok := e.imageAt(x, y); ok {
		// The action buttons are their own elements and set the pointer cursor
		// themselves; the picture below them keeps the text's, but its resize
		// handle says resize and a missing picture says it will open.
		switch {
		case media.GripRect(hit.box, e.lk.size).Contains(ui.Point{X: x, Y: y}):
			e.cursor = style.CursorResizeNWSE
		case hit.obj != nil && hit.obj.bmp == nil && e.opts.OnImagePreview != nil:
			e.cursor = style.CursorPointer
		default:
			e.cursor = style.CursorText
		}
		e.invalidate()
		return
	}
	block := -1
	if l := e.leafAtPoint(y); l != nil && e.gridBlock(l) {
		block = l.lineStart
	}
	if block != e.hoverBlock {
		e.hoverBlock = block
		e.invalidate()
	}
	cursor := style.CursorText
	if _, _, _, _, ok := e.diagramBarAt(x, y); ok {
		cursor = style.CursorDefault
	} else if _, ok := e.taskBoxAt(x, y); ok {
		cursor = style.CursorPointer
	} else if _, _, ok := e.diagramBodyAt(x, y); ok {
		cursor = style.CursorGrab
	} else if e.linkAt(e.hitTest(x, y)) != "" {
		cursor = style.CursorPointer
	}
	if cursor != e.cursor {
		e.cursor = cursor
		e.invalidate()
	}
}

func (e *Editor) diagramBodyAt(x, y float32) (*leaf, *leafView, bool) {
	for _, l := range e.leaves {
		v := l.view
		if v != nil && v.diagramModel != nil {
			if box, _ := e.diagramBox(l, v, 0, 0); box.Contains(ui.Point{X: x, Y: y}) {
				return l, v, true
			}
		}
	}
	return nil, nil, false
}

func (e *Editor) toggleDiagramSource(l *leaf) { e.toggleSource(l) }

func (e *Editor) diagramBarAt(x, y float32) (*leaf, *leafView, ui.Rect, float32, bool) {
	for _, l := range e.leaves {
		v := l.view
		if v == nil || v.diagramModel == nil || !v.diagBarShown {
			continue
		}
		box, width := e.diagramBox(l, v, 0, 0)
		if width > box.W {
			if track, _ := diagramBarRects(box, width, v.diagX); track.Contains(ui.Point{X: x, Y: y}) {
				return l, v, box, width, true
			}
		}
	}
	return nil, nil, ui.Rect{}, 0, false
}

func (e *Editor) taskBoxAt(x, y float32) (cont, bool) {
	for _, l := range e.leaves {
		if y < l.y-4 || y > l.y+e.lk.size*e.lk.lh+4 {
			continue
		}
		for _, k := range l.firstOf {
			c := l.conts[k]
			if c.kind != cItem || c.task == syntax.IncrementalNoTask || e.itemPrefixOpen(l) {
				continue
			}
			x0, width := e.colX+e.indentOf(l.conts[:k]), e.indentOf(l.conts[k:k+1])
			if x >= x0 && x <= x0+width {
				return c, true
			}
		}
	}
	return cont{}, false
}

func (e *Editor) pressDiagramBar(l *leaf, v *leafView, box ui.Rect, contentW float32, x, y float32) {
	track, thumb := diagramBarRects(box, contentW, v.diagX)
	if !thumb.Contains(ui.Point{X: x, Y: y}) {
		if travel := track.W - thumb.W; travel > 0 {
			at := min(max((x-track.X-thumb.W/2)/travel, 0), 1)
			v.diagX = at * (contentW - box.W)
		}
	}
	e.diagDrag = &diagDrag{leaf: l, start: x, from: v.diagX}
	e.invalidate()
}

func (e *Editor) dragDiagramPan(x float32) {
	d := e.diagPan
	if d == nil || d.leaf.view == nil || d.leaf.view.diagramModel == nil {
		return
	}
	v := d.leaf.view
	box, contentW := e.diagramBox(d.leaf, v, 0, 0)
	v.diagX = min(max(d.from-(x-d.start), 0), max(contentW-box.W, 0))
	e.invalidate()
}

func (e *Editor) dragDiagramBar(x float32) {
	d := e.diagDrag
	if d == nil || d.leaf.view == nil || d.leaf.view.diagramModel == nil {
		return
	}
	v := d.leaf.view
	box, contentW := e.diagramBox(d.leaf, v, 0, 0)
	maxOff := contentW - box.W
	if maxOff <= 0 {
		return
	}
	track, thumb := diagramBarRects(box, contentW, v.diagX)
	if travel := track.W - thumb.W; travel > 0 {
		v.diagX = min(max(d.from+(x-d.start)*maxOff/travel, 0), maxOff)
	}
	e.invalidate()
}

func (e *Editor) footnoteTargetAt(off int) (int, bool) {
	u := e.unitAt(off)
	if u == nil || u.id < 0 {
		return 0, false
	}
	for _, in := range e.p.Parser().Inlines(u.id) {
		if in.Kind == syntax.IncrementalFootnoteRef && in.Start <= off && off <= in.End {
			if block, ok := e.p.Parser().Footnote(in.Text); ok {
				return e.p.Parser().Block(block).Start, true
			}
			return 0, false
		}
	}
	return 0, false
}

// nativeCommands maps the toolkit's edit-menu identifiers to one editor
// action each. The map is the complete contract: an identifier not listed here
// is not an editor command.
var nativeCommands = map[string]commandID{
	"copy":               commandCopy,
	"cut":                commandCut,
	"paste":              commandPaste,
	"pasteAndMatchStyle": commandPastePlain,
	"selectAll":          commandSelectAll,
	"undo":               commandUndo,
	"redo":               commandRedo,
	"delete":             commandDelete,
	"bold":               commandBold,
	"italic":             commandItalic,
	"underline":          commandUnderline,
	"strikethrough":      commandStrike,
}

func (e *Editor) command(cmd string) bool {
	id, ok := nativeCommands[cmd]
	if !ok {
		return false
	}
	return e.Execute(id)
}

// SelectAll selects the whole document.
func (e *Editor) SelectAll() {
	e.finishBlockInput()
	e.block = nil
	e.clearTableSelectionSession()
	e.tableHandleDrag = nil
	e.dropPhantom()
	e.setSessionSelection(e.clampToBody(0), len(e.Source()))
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.wantReveal = false
	e.invalidate()
}

// key handles a key pressed, and reports whether it took it.
func (e *Editor) key(event editorinput.KeyEvent) bool {
	key, mods := event.Key, event.Modifiers
	shift := mods&editorinput.ModShift != 0
	m := mods &^ editorinput.ModShift
	word := (isMac && m == editorinput.ModAlt) || (!isMac && m == editorinput.ModCtrl)
	if m == editorinput.ModCommand || m == editorinput.ModCommand|editorinput.ModAlt {
		if e.shortcut(event) {
			return true
		}
	}
	switch key {
	case editorinput.KeyLeft, editorinput.KeyRight:
		dir := 1
		if key == editorinput.KeyLeft {
			dir = -1
		}
		if m == 0 && (shift || e.tableSelection != nil || e.tableBridge != nil) {
			e.nativeHorizontal(dir, shift)
			return true
		}
		switch {
		case isMac && m == editorinput.ModCommand:
			s, z := e.lineEdges(e.Caret())
			if dir < 0 {
				e.setCaret(s, shift)
			} else {
				e.setCaret(z, shift)
			}
		case word:
			e.setCaret(e.step(e.Caret(), dir, true), shift)
		case m != 0:
			return false
		case e.Session.Selection().Anchor != e.Caret() && !shift:
			a, z := e.selection()
			if dir < 0 {
				e.setCaret(a, false)
			} else {
				e.setCaret(z, false)
			}
		default:
			if e.Session.Selection().Anchor == e.Caret() {
				e.nativeHorizontal(dir, shift)
			} else {
				e.setCaret(e.step(e.Caret(), dir, false), shift)
			}
		}
		e.hasGoal = false
		e.upstream = false
		return true
	case editorinput.KeyUp, editorinput.KeyDown:
		dir := 1
		if key == editorinput.KeyUp {
			dir = -1
		}
		if m == 0 && e.moveStructuralRow(dir, shift) {
			return true
		}
		if isMac && m == editorinput.ModCommand {
			if dir < 0 {
				e.setCaret(e.firstStop(), shift)
				e.armFirstLineReveal()
			} else {
				e.setCaret(e.lastStop(), shift)
			}
			return true
		}
		if m != 0 {
			return false
		}
		e.nativeVertical(dir, shift)
		return true
	case editorinput.KeyHome, editorinput.KeyEnd:
		if m == editorinput.ModCtrl || m == editorinput.ModCommand {
			if key == editorinput.KeyHome {
				e.setCaret(e.firstStop(), shift)
				e.armFirstLineReveal()
			} else {
				e.setCaret(e.lastStop(), shift)
			}
			return true
		}
		s, z := e.lineEdges(e.Caret())
		if key == editorinput.KeyHome {
			e.setCaret(s, shift)
			e.upstream = false
		} else {
			e.setCaret(z, shift)
			e.upstream = true
		}
		e.hasGoal = false
		return true
	case editorinput.KeyPageUp, editorinput.KeyPageDown:
		e.page(key == editorinput.KeyPageDown, shift)
		return true
	case editorinput.KeyBackspace:
		if isMac && m == editorinput.ModCommand {
			s, _ := e.lineEdges(e.Caret())
			if s < e.Caret() {
				e.setSessionAnchor(s)
				e.deleteSelection()
			}
			return true
		}
		e.backspace(word)
		return true
	case editorinput.KeyDelete:
		e.deleteForward(word)
		return true
	case editorinput.KeyEnter:
		if m != 0 {
			return false
		}
		e.enter(shift)
		return true
	case editorinput.KeyTab:
		if m != 0 {
			return false
		}
		return e.tab(shift)
	case editorinput.KeyEscape:
		if e.dismissPictureEntered(e.vimClock()) {
			// The picture's Markdown line goes first: it is the thing the
			// last action opened, and Escape undoes it before anything else.
			return true
		}
		if e.imageDrag != nil {
			e.imageDrag = nil
			e.assetGen.Add(1)
			e.invalidate()
			return true
		}
		if _, _, _, ok := e.activeInlineMath(); ok && !e.inlineMath.PreviewHidden() {
			e.inlineMath.SetPreviewHidden(true)
			return true
		}
		if e.Session.Selection().Anchor != e.Caret() {
			e.setSessionAnchor(e.Caret())
			return true
		}
		return false
	}
	return false
}

// shortcutHandlers maps every reusable toolkit shortcut to one editor action.
// A shortcut absent from the table is not an editor command.
func runCommand(id commandID) func(*Editor, editorinput.KeyEvent) bool {
	return func(e *Editor, _ editorinput.KeyEvent) bool {
		e.Execute(id)
		return true
	}
}

var shortcutHandlers map[mygoinputadapter.ShortcutCommand]func(*Editor, editorinput.KeyEvent) bool

func init() {
	shortcutHandlers = map[mygoinputadapter.ShortcutCommand]func(*Editor, editorinput.KeyEvent) bool{
		mygoinputadapter.ShortcutToggleTask: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandTaskList)
			return true
		},
		mygoinputadapter.ShortcutInsertCodeBlock: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandInsertCodeBlock)
			return true
		},
		mygoinputadapter.ShortcutInsertTable: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandInsertTable)
			return true
		},
		mygoinputadapter.ShortcutToggleStrike: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandStrike)
			return true
		},
		mygoinputadapter.ShortcutUndo: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandUndo)
			return true
		},
		mygoinputadapter.ShortcutRedo: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandRedo)
			return true
		},
		mygoinputadapter.ShortcutSelectAll: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandSelectAll)
			return true
		},
		mygoinputadapter.ShortcutCopy: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandCopy)
			return true
		},
		mygoinputadapter.ShortcutCut: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandCut)
			return true
		},
		mygoinputadapter.ShortcutPaste: func(e *Editor, ev editorinput.KeyEvent) bool {
			e.Paste(ev.Modifiers&editorinput.ModShift != 0)
			return true
		},
		mygoinputadapter.ShortcutToggleBold: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandBold)
			return true
		},
		mygoinputadapter.ShortcutToggleItalic: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandItalic)
			return true
		},
		mygoinputadapter.ShortcutToggleUnderline: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandUnderline)
			return true
		},
		mygoinputadapter.ShortcutToggleCode: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandCode)
			return true
		},
		mygoinputadapter.ShortcutToggleHighlight: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandHighlight)
			return true
		},
		mygoinputadapter.ShortcutInsertLink: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandLink)
			return true
		},
		mygoinputadapter.ShortcutSelectWord: func(e *Editor, _ editorinput.KeyEvent) bool {
			a, z := e.wordRangeAt(e.Caret())
			e.Select(a, z)
			return true
		},
		mygoinputadapter.ShortcutSetHeading: func(e *Editor, ev editorinput.KeyEvent) bool {
			e.execute(command{id: commandHeading, level: int(ev.Key[0] - '0')})
			return true
		},
		mygoinputadapter.ShortcutShiftHeadingUp: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.execute(command{id: commandHeadingUp})
			return true
		},
		mygoinputadapter.ShortcutShiftHeadingDown: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.execute(command{id: commandHeadingDown})
			return true
		},
		mygoinputadapter.ShortcutToggleQuote: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandToggleQuote)
			return true
		},
		mygoinputadapter.ShortcutToggleOrderedList: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandOrderedList)
			return true
		},
		mygoinputadapter.ShortcutToggleUnorderedList: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandUnorderedList)
			return true
		},
		mygoinputadapter.ShortcutInsertMathBlock: func(e *Editor, _ editorinput.KeyEvent) bool {
			e.Execute(commandInsertMathBlock)
			return true
		},
		mygoinputadapter.ShortcutInsertTableRow: func(e *Editor, _ editorinput.KeyEvent) bool {
			t, r, c := e.cellPos(e.Caret())
			if t == nil {
				return false
			}
			_, _ = e.tableUI().Dispatch(tableui.Action{Kind: tableui.InsertRowAfter, LineStart: t.lineStart, First: r, Focus: tablemodel.Cell{Col: c}})
			return true
		},
	}
}

// shortcut runs the editor's own shortcut of Cmd (Ctrl) with key.
func (e *Editor) shortcut(event editorinput.KeyEvent) bool {
	cmd := mygoinputadapter.Shortcut(event, isMac)
	run, ok := shortcutHandlers[cmd]
	if !ok {
		return false
	}
	return run(e, event)
}

// modalState retains host-only state for table transactions and prompt focus.
type modalState struct {
	registerTable      *tablemodel.Register
	registerBlock      []string
	blockInsert        *tableBlockInsert
	searchInputFocused bool
}

func (e *Editor) startTableVisualLine(focus int) bool {
	e.layoutIfNeeded()
	cell := e.unitAt(focus)
	if cell == nil || cell.table == nil {
		return false
	}
	t := cell.table
	_, row, _ := cellAt(t, focus)
	if row < 0 || row >= len(t.tab.rows) {
		return false
	}
	e.block = nil
	e.blockInput = nil
	e.selectTableAxis(t, tableRows, row, row, false)
	e.setSessionSelection(focus, focus)
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.finishNativeLineSelection()
	return true
}

func (e *Editor) tableVisualLineActive() bool {
	return e.vimController().Mode() == helix.ModeVisual && e.vimController().View().Linewise && e.tableSelection != nil && e.tableSelection.axis == tableRows
}

func (e *Editor) tableVisualLineMode() bool {
	return e.vimController().Mode() == helix.ModeVisual && e.vimController().View().Linewise
}

func (e *Editor) moveTableVisualLineHorizontal(dir int) {
	if e.tableSelection == nil || dir == 0 {
		return
	}
	e.tableSelection.right = dir > 0
	e.hasGoal = false
	e.upstream = false
	e.wantReveal = true
	e.invalidate()
}

func (e *Editor) tableVisualCaretAtRow(t *leaf, row, off int) int {
	if t == nil || row < 0 || row >= len(t.tab.rows) || len(t.tab.rows[row]) == 0 {
		return off
	}
	col, relative := 0, 0
	if cell := e.unitAt(off); cell != nil && cell.table == t {
		if sourceCell, oldRow, oldCol := cellAt(t, off); sourceCell != nil && oldRow >= 0 && oldCol >= 0 {
			col = min(oldCol, len(t.tab.rows[row])-1)
			relative = max(0, off-sourceCell.start)
		}
	}
	target := t.tab.rows[row][col]
	return min(target.end, target.start+relative)
}

// moveTableVisualLineCaret applies a source/word motion to the selected row:
// targets inside the table select their rendered row, and targets outside turn
// the structure into a mixed linewise document selection.
func (e *Editor) moveTableVisualLineCaret(off int) bool {
	s := e.tableSelection
	t := e.tableSelectionLeaf()
	if s == nil {
		return e.restoreTableVisualLineTarget(off)
	}
	if t == nil || s.axis != tableRows {
		return false
	}
	row := e.tableVisualRowAtOffset(t, off)
	if row >= 0 && row < len(t.tab.rows) {
		right := s.right
		e.selectTableAxis(t, tableRows, s.anchorIndex(), row, false)
		e.tableSelection.right = right
		e.setSessionHead(off)
		e.setSessionInclusive(false)
		e.setSessionLinewise(false)
		e.upstream = false
		e.wantReveal = true
		e.invalidate()
		return true
	}
	anchorRow := s.anchorIndex()
	e.tableSelection = nil
	e.tableBridge = nil
	e.setSessionInclusive(false)
	e.setSessionLinewise(true)
	e.setSessionAnchor(e.tableRowBoundary(t, anchorRow, false))
	e.setSessionHead(max(0, min(off, len(e.Source()))))
	e.hasGoal = false
	e.upstream = false
	e.wantReveal = true
	e.invalidate()
	return true
}

func (e *Editor) restoreTableVisualLineTarget(off int) bool {
	if !e.tableVisualLineMode() || !e.Session.Selection().Linewise || e.tableSelection != nil {
		return false
	}
	a, z := e.selection()
	for _, t := range e.leaves {
		if t.kind != kTable || t.tab == nil {
			continue
		}
		row := e.tableVisualRowAtOffset(t, off)
		if row < 0 {
			continue
		}
		mixed := e.tableStructureInRange(t, a, z)
		if mixed == nil || mixed.axis != tableRows && mixed.axis != tableWhole {
			continue
		}
		anchor := mixed.anchorIndex()
		if mixed.axis == tableWhole {
			if mixed.right {
				anchor = 0
			} else {
				anchor = len(t.tab.rows) - 1
			}
		}
		right := mixed.right
		e.selectTableAxis(t, tableRows, anchor, row, false)
		e.tableSelection.right = right
		e.setSessionHead(off)
		e.setSessionLinewise(false)
		e.setSessionInclusive(false)
		e.wantReveal = true
		e.invalidate()
		return true
	}
	return false
}

func (e *Editor) tableVisualRowAtOffset(t *leaf, off int) int {
	if hit, row, _, ok := e.tableBoundaryAtOffset(off); ok && hit == t {
		return row
	}
	if cell := e.unitAt(off); cell != nil && cell.table == t {
		_, row, _ := cellAt(t, off)
		return row
	}
	if t == nil || t.tab == nil || off < t.lineStart || off > blockEnd(e.Source(), t) {
		return -1
	}
	lineStart := lineStartAt(e.Source(), off)
	for line, span := range e.tableLines(t) {
		if lineStart < span[0] || lineStart > span[1] {
			continue
		}
		switch {
		case line == 0 || line == 1:
			return 0
		default:
			return line - 1
		}
	}
	return -1
}

// restoreTableVisualLineFromMixed brings a linewise selection back into its
// structural table rows when j/k reverses a one-row exit from that table.
func (e *Editor) restoreTableVisualLineFromMixed(dir int) bool {
	if e.vimController().Mode() != helix.ModeVisual || !e.vimController().View().Linewise || !e.Session.Selection().Linewise || e.tableSelection != nil || dir == 0 {
		return false
	}
	a, z := e.selection()
	for _, t := range e.leaves {
		if t.kind != kTable || t.tab == nil {
			continue
		}
		end := blockEnd(e.Source(), t)
		adjacent := dir > 0 && e.Caret() < t.lineStart && lineEndAt(e.Source(), e.Caret())+1 >= t.lineStart ||
			dir < 0 && e.Caret() > end && lineStartAt(e.Source(), e.Caret())-1 <= end
		if !adjacent {
			continue
		}
		s := e.tableStructureInRange(t, a, z)
		if s == nil || s.axis != tableRows && s.axis != tableWhole {
			continue
		}
		if s.axis == tableWhole {
			s.axis = tableRows
			first, last := 0, len(t.tab.rows)-1
			if s.right {
				s.anchorRow, s.focusRow = first, last
			} else {
				s.anchorRow, s.focusRow = last, first
			}
			s.activeRow = s.focusRow
		}
		e.tableSelection = s
		e.tableBridge = nil
		e.setSessionLinewise(false)
		e.setSessionInclusive(false)
		e.hasGoal = false
		e.wantReveal = true
		e.invalidate()
		return true
	}
	return false
}

// nativeStartTableColumnVisual enters the table's structural column mode at
// the current cell. It lets Ctrl+V keep the table-specific column contract.
func (e *Editor) nativeStartTableColumnVisual(focus int) bool {
	e.layoutIfNeeded()
	cell := e.unitAt(focus)
	if cell == nil || cell.table == nil {
		return false
	}
	t := cell.table
	_, row, col := cellAt(t, focus)
	if row < 0 || col < 0 {
		return false
	}
	e.block = nil
	e.blockInput = nil
	e.selectTableAxis(t, tableColumns, col, col, false)
	e.tableSelection.activeRow = row
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.finishNativeLineSelection()
	return true
}

// moveTableVisualColumn moves the active focus by rendered table row while
// preserving the selected column. Leaving the table collapses the structural
// selection and transfers focus to the adjacent visible document leaf.
func (e *Editor) moveTableVisualColumn(dir, count int) bool {
	if e.vimController().Mode() != helix.ModeBlockVisual || e.tableSelection == nil || e.tableSelection.axis != tableColumns || dir == 0 {
		return false
	}
	if count < 1 {
		count = 1
	}
	t := e.tableSelectionLeaf()
	if t == nil || len(t.tab.rows) == 0 {
		return false
	}
	for range count {
		next := e.tableSelection.activeRow + dir
		if next < 0 || next >= len(t.tab.rows) {
			focus := e.selectionFocus()
			e.tableSelection = nil
			e.tableBridge = nil
			e.resetTableNavigation()
			e.block = nil
			e.modalSetMode(helix.ModeNormal)
			e.vimController().SetLinewise(false)
			e.setSessionInclusive(false)
			e.setSessionLinewise(false)
			e.setSessionSelection(focus, focus)
			e.leaveTableBoundary(t, dir, false)
			return true
		}
		e.tableSelection.activeRow = next
		e.hasGoal = false
		e.wantReveal = true
		e.invalidate()
	}
	return true
}
