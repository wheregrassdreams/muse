package editor

import (
	"strings"

	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
)

// The app edits the document through these, as an AI tool or a command
// does: each is one step of undo, so the user takes it back as their own.

// ReplaceAll makes src the document, as an edit of what changed rather
// than a new document: the caret stays where it was, around the change,
// and undo brings the old text back.
func (e *Editor) ReplaceAll(src string) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if src == e.Source() {
		return
	}
	p := 0
	for p < len(e.Source()) && p < len(src) && e.Source()[p] == src[p] {
		p++
	}
	s := 0
	for s < len(e.Source())-p && s < len(src)-p && e.Source()[len(e.Source())-1-s] == src[len(src)-1-s] {
		s++
	}
	// Keep the change on whole runes.
	for p > 0 && p < len(e.Source()) && !runeStart(e.Source()[p]) {
		p--
	}
	for s > 0 && len(e.Source())-s < len(e.Source()) && !runeStart(e.Source()[len(e.Source())-s]) {
		s--
	}
	e.replaceRange(p, len(e.Source())-s, src[p:len(src)-s])
}

// Replace replaces the source's bytes [from, to) with text, as one step of
// undo.
func (e *Editor) Replace(from, to int, text string) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	e.replaceRange(from, to, text)
}

func (e *Editor) replaceRange(from, to int, text string) {
	e.dropPhantom()
	from = max(0, min(from, len(e.Source())))
	to = max(from, min(to, len(e.Source())))
	e.breakCoalescing()
	e.begin(stepEdit)
	e.replace(from, to, text)
	e.commit(e.Session.Selection().Anchor, e.Caret())
	e.breakCoalescing()
	e.invalidate()
}

// AppendBlock adds Markdown as a block of its own at the end of the
// document, and puts the caret at its end.
func (e *Editor) AppendBlock(md string) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	md = strings.Trim(md, "\n")
	if md == "" {
		return
	}
	body := strings.TrimRight(e.Source(), "\n")
	sep := "\n\n"
	if body == "" {
		sep = ""
	}
	e.dropPhantom()
	e.breakCoalescing()
	e.begin(stepEdit)
	e.replace(len(body), len(e.Source()), sep+md+"\n")
	end := len(body) + len(sep) + len(md)
	e.commit(end, end)
	e.breakCoalescing()
	e.invalidate()
}

// PrependBlock adds Markdown as a block of its own at the start of the
// document.
func (e *Editor) PrependBlock(md string) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	md = strings.Trim(md, "\n")
	if md == "" {
		return
	}
	rest := strings.TrimLeft(e.Source(), "\n")
	sep := "\n\n"
	if rest == "" {
		sep = "\n"
	}
	e.dropPhantom()
	e.breakCoalescing()
	e.begin(stepEdit)
	e.replace(0, len(e.Source())-len(rest), md+sep)
	e.commit(len(md), len(md))
	e.breakCoalescing()
	e.invalidate()
}

// InsertAtCaret types Markdown at the caret, as pasted.
func (e *Editor) InsertAtCaret(md string) {
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	e.insertText(md)
}

// Caret returns the caret's offset in the source.
func (e *Editor) Caret() int { return e.Session.Selection().Head }

// InitialCaretOffsetAt returns the first editable source position at or after
// sourceOffset, respecting hidden content and Markdown syntax.
func (e *Editor) InitialCaretOffsetAt(sourceOffset int) int {
	for _, leaf := range e.leaves {
		if e.foldHidden(leaf) || leaf.end <= sourceOffset {
			continue
		}
		if leaf.lineStart > sourceOffset {
			if stop, ok := e.edgeStop(leaf, false); ok {
				return stop
			}
		}
		if stop, ok := e.edgeStop(leaf, false); ok && stop >= sourceOffset {
			return stop
		}
		return sourceOffset
	}
	return e.firstStop()
}

func runeStart(b byte) bool { return b&0xC0 != 0x80 }

// WindowPoint returns where the caret at source offset off shows in the
// window, at the middle of its line, as of the last frame: for an app's
// popover by the caret, or a test's click.
func (e *Editor) WindowPoint(off int) (x, y float32, ok bool) {
	r, ok := e.caretRect(off)
	if !ok {
		return 0, 0, false
	}
	return e.elemRect.X + r.X, e.elemRect.Y + r.Y + r.H/2, true
}

// setSessionSelection updates the Session-owned text selection. Callers keep
// table/visual structure state in their own subsystem and pass only the
// document range here.
func (e *Editor) setSessionSelection(anchor, head int) {
	anchor, head = e.clampRange(anchor, head)
	selection := e.Session.Selection()
	selection.Anchor, selection.Head = anchor, head
	e.updateSessionSelection(selection)
}

func (e *Editor) setSessionAnchor(anchor int) {
	anchor = e.clampToBody(anchor)
	selection := e.Session.Selection()
	selection.Anchor = anchor
	e.updateSessionSelection(selection)
}

func (e *Editor) setSessionHead(head int) {
	head = e.clampToBody(head)
	selection := e.Session.Selection()
	selection.Head = head
	e.updateSessionSelection(selection)
}

func (e *Editor) setSessionSelectionMode(inclusive, linewise bool) {
	selection := e.Session.Selection()
	selection.Inclusive, selection.Linewise = inclusive, linewise
	e.updateSessionSelection(selection)
}

func (e *Editor) setSessionInclusive(inclusive bool) {
	selection := e.Session.Selection()
	selection.Inclusive = inclusive
	e.updateSessionSelection(selection)
}

func (e *Editor) setSessionLinewise(linewise bool) {
	selection := e.Session.Selection()
	selection.Linewise = linewise
	e.updateSessionSelection(selection)
}

func (e *Editor) updateSessionSelection(selection editormodel.Selection) {
	// A selection change after a block was picked by its grip or by a click
	// dismisses that presentation; the session range itself already moved.
	e.selectedBlockSet = false
	// A picture's Markdown line belongs to its block: a selection that moves
	// out of the block closes it, as clicking away from it does. A call that
	// only repeats the range (a modifier of a press, say) moves nothing — and
	// is not a caret move either, so a real change is what restarts the rest
	// clock. This is the one place selection moves funnel through.
	if old := e.Session.Selection(); old.Anchor != selection.Anchor || old.Head != selection.Head {
		e.dismissPictureEnteredOutside(selection.Head)
		e.restartCaretStill(e.vimClock())
	}
	if e.editBatch != nil {
		_ = e.Session.UpdateTransactionSelection(e.editBatch, selection)
		return
	}
	_ = e.Session.SetSelection(selection)
}
