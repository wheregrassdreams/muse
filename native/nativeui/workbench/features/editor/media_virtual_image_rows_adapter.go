package editor

import (
	"time"

	"github.com/egoist/mygo/ui"
	helix "github.com/wheregrassdreams/muse-editor/text/helix"
	media "muse/nativeui/workbench/features/editor/blocks/media"
)

// vimImageRowMarkerW is how wide the walked row's gutter bar is: one short
// stroke, not a strip.
const vimImageRowMarkerW float32 = 2

// clearVimImageRow ends the walk of a picture. The picture it was walking grows
// back instead of snapping, from wherever the entry had reached.
func (e *Editor) clearVimImageRow() {
	if state, ok := e.vimImageRows.State(); ok {
		e.beginVimImageExit(state.LineStart, e.vimClock())
	}
	e.vimImageRows.Clear()
}

func (e *Editor) vimImageRowState() (media.VirtualImageRow, bool) { return e.vimImageRows.State() }

func (e *Editor) vimImageRowsActive() bool {
	return e.opts.VimBlockWalk == VimWalkLines && e.Keymap() == "vim" && e.vimController().Mode() != helix.ModeInsert
}

// vimImageGeometry returns the picture block's slot in document coordinates
// and its number of virtual rows. Only standalone image leaves participate;
// inline images keep their ordinary text-line navigation.
func (e *Editor) vimImageGeometry(l *leaf) (ui.Rect, int, bool) {
	host, ok := e.vimHostForLeaf(l)
	if !ok {
		return ui.Rect{}, 0, false
	}
	rows := max(host.Lines(), 1)
	_, slot, _, ok := e.pictureGeometry(l)
	if !ok || rows < 2 {
		return ui.Rect{}, 0, false
	}
	return slot, rows, true
}

// vimImageRowScrollRect is where a walked picture row stands in the document,
// for scrolling it into view. Only its vertical position is used: the row has
// no text and no caret of its own, and nothing paints this box.
func (e *Editor) vimImageRowScrollRect(l *leaf) (ui.Rect, bool) {
	state, active := e.vimImageRows.State()
	if !active || l == nil || l.lineStart != state.LineStart {
		return ui.Rect{}, false
	}
	if state.Row == 0 {
		// The block's first row is its Markdown line, real text: the caret
		// is the text's own, wherever on the line it stands.
		return ui.Rect{}, false
	}
	box, rows, ok := e.vimImageGeometry(l)
	if !ok {
		e.clearVimImageRow()
		return ui.Rect{}, false
	}
	lineHeight := max(e.lk.size*e.lk.lh, 1)
	_, offset, height, ok := e.vimImageRows.CaretY(rows, lineHeight)
	if !ok {
		return ui.Rect{}, false
	}
	y := box.Y + offset
	return ui.Rect{X: box.X, Y: y, W: 1, H: min(height, box.Y+box.H-y)}, true
}

// vimImageRowMarkerRect is the quiet mark of the picture row the cursor walks:
// a short bar in the gutter beside the slot, in the strip the block's grip
// stands in. A picture's rows below its Markdown line hold no text, so the bar
// must read as a position in the block rather than as something to type into;
// the picture's own edge stays clean, and a window too narrow for a grip has
// no gutter to put the bar in either.
func (e *Editor) vimImageRowMarkerRect(l *leaf) (ui.Rect, bool) {
	state, active := e.vimImageRows.State()
	if !active || l == nil || l.lineStart != state.LineStart || state.Row == 0 {
		return ui.Rect{}, false
	}
	slot, rows, ok := e.vimImageGeometry(l)
	if !ok {
		return ui.Rect{}, false
	}
	lineHeight := max(e.lk.size*e.lk.lh, 1)
	_, offset, height, ok := e.vimImageRows.CaretY(rows, lineHeight)
	if !ok {
		return ui.Rect{}, false
	}
	y := slot.Y + offset
	h := min(min(height, lineHeight), slot.Y+slot.H-y)
	grip, ok := e.blockGripRect(l)
	if !ok || h <= 0 {
		return ui.Rect{}, false
	}
	return ui.Rect{X: grip.X + (grip.W-vimImageRowMarkerW)/2, Y: y, W: vimImageRowMarkerW, H: h}, true
}

// moveVimImageRow consumes vertical movement while the virtual caret is
// inside a tall image. Crossing either image edge falls through to ordinary
// document navigation.
func (e *Editor) moveVimImageRow(dir int, extend bool) bool {
	state, active := e.vimImageRows.State()
	if !active || dir == 0 {
		return false
	}
	l := e.leafAt(state.LineStart)
	_, rows, ok := e.vimImageGeometry(l)
	if !ok {
		e.clearVimImageRow()
		return false
	}
	if !e.vimImageRows.Move(dir, rows) {
		// Crossing an edge leaves the block, and the walk's state is already
		// gone: start the picture's restore here, from where it was drawn.
		e.beginVimImageExit(state.LineStart, e.vimClock())
		return false
	}
	if extend {
		e.setSessionInclusive(false)
		e.setSessionLinewise(true)
	}
	e.wantReveal = true
	e.blinkStart = time.Now()
	e.invalidate()
	return true
}

func (e *Editor) enterVimImageRow(l *leaf, dir int, extend bool) bool {
	if !e.vimImageRowsActive() {
		return false
	}
	_, rows, ok := e.vimImageGeometry(l)
	if !ok {
		return false
	}
	if !e.vimImageRows.Enter(l.lineStart, rows, dir) {
		return false
	}
	// Vim's way in shows the block's Markdown line: it is the only text the
	// block has, and the row the walk starts on. The caret lands in the alt
	// text (the note that follows this move takes it there); a selection being
	// extended keeps its own head on the line instead.
	at := l.lineStart
	if !extend {
		at = pictureEntryOffset(l)
	}
	e.enterPicture(l, enteredForVim, time.Now(), false)
	e.setCaretKeepGoal(at, extend)
	if extend {
		e.setSessionInclusive(false)
		e.setSessionLinewise(true)
	}
	return true
}

func (e *Editor) vimVirtualImageLineRange() (int, int, bool) {
	state, active := e.vimImageRows.State()
	if !active || !e.vimImageRowsActive() || state.Row == 0 {
		// Row 0 is the block's Markdown line, real text: an edit there is the
		// ordinary one, character by character. Only the picture's rows
		// below it stand for the line as a whole.
		return 0, 0, false
	}
	l := e.leafAt(state.LineStart)
	if _, _, ok := e.vimImageGeometry(l); !ok {
		return 0, 0, false
	}
	a, z := e.sourceLineRange(state.LineStart)
	if z < len(e.Source()) {
		z++
	}
	return a, z, z > a
}
