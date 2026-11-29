package editor

import (
	"github.com/wheregrassdreams/muse-editor/markdown/paragraph"
	"github.com/wheregrassdreams/muse-editor/text/helix"
)

// Place is the editor's whole remembered position for one document. It is the
// unit navigation history and the place cache store: a caret alone would lose
// a selection, and a scroll alone would lose the folds and each block's
// horizontal offset.
type Place struct {
	Caret      int
	Selection  TextRange
	Scroll     float32
	Horizontal []BlockScroll
	Folds      []TextRange
	Mode       string
}

// TextRange is a source interval. In a Place.Selection Start is the anchor
// and End the focus, so a backwards selection comes back backwards.
type TextRange struct{ Start, End int }

// BlockScroll is one block's horizontal scroll, keyed by the source offset of
// the block's first line rather than a leaf index.
type BlockScroll struct {
	Offset int
	X      float32
}

// Place captures what the editor would need to show the same view again. It
// reads state only: folds and block scroll are not changed, and a document
// that has not been laid out still reports its caret and selection.
func (e *Editor) Place() Place {
	if e == nil || e.closed {
		return Place{}
	}
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	caret := e.Caret()
	anchor, head := e.Session.Selection().Anchor, e.Session.Selection().Head
	switch {
	case e.tableSelection != nil || e.block != nil:
		// A table or block selection has one text envelope; that is the
		// closest thing to it a plain selection restore can reproduce.
		anchor, head = e.selection()
		caret = head
	case anchor == head:
		// Vim's characterwise visual selection is the caret plus one
		// grapheme, with Inclusive set; an inclusive normal selection is the
		// same. Store the highlighted range, not the collapsed state.
		if start, end := e.selection(); end > start {
			anchor, head, caret = start, end, end
		}
	case e.Session.Selection().Inclusive:
		// Widen the focus by the grapheme visual mode includes, keeping the
		// selection's direction.
		if anchor < head {
			head = e.nextGraphemeBoundary(head)
		} else {
			anchor = e.nextGraphemeBoundary(anchor)
		}
		caret = head
	}
	mode := ""
	if e.Keymap() == "vim" {
		switch e.vimController().Mode() {
		case helix.ModeInsert:
			mode = "insert"
		case helix.ModeVisual:
			if anchor != head {
				mode = "visual"
			}
		}
	}
	return Place{
		Caret:      caret,
		Selection:  TextRange{Start: anchor, End: head},
		Scroll:     e.scroll.Y,
		Horizontal: e.horizontalScrolls(),
		Folds:      e.foldRanges(),
		Mode:       mode,
	}
}

// RestorePlace installs a whole place in one application. It reports false
// until the document has been laid out, like RestorePosition, so a pending
// restore can retry on a later frame. On success the editor leaves no reveal
// or page-jump state behind: the remembered scroll is the authority, and
// later frames must not move the view again.
func (e *Editor) RestorePlace(place Place) bool {
	if e == nil || e.closed {
		return false
	}
	e.finishBlockInput()
	e.paintMu.Lock()
	defer e.paintMu.Unlock()
	if e.elemW <= 0 || e.viewH <= 0 {
		return false
	}
	e.clearTableSelectionSession()
	e.dropPhantom()

	sourceLength := len(e.Source())
	caret := max(0, min(place.Caret, sourceLength))
	anchor := max(0, min(place.Selection.Start, sourceLength))
	head := max(0, min(place.Selection.End, sourceLength))
	if anchor == head && head == 0 && caret != 0 {
		// A place from before selections were stored carries only a caret.
		anchor, head = caret, caret
	}
	if anchor == head {
		head = e.normalize(head, 1)
		anchor, caret = head, head
	} else {
		caret = head
	}

	// A selection is only visible if the folds that covered it while it was
	// made open first; the stored fold state is installed afterwards, so a
	// place with both a selection and a collapsed section comes back with
	// both.
	e.expandFoldsForRange(min(anchor, head), max(anchor, head))
	e.setSessionSelection(anchor, head)
	e.block, e.blockInput = nil, nil
	e.setSessionInclusive(false)
	e.setSessionLinewise(false)
	e.restoreFolds(place.Folds)
	// Folds change the document height, so lay out before clamping the scroll
	// and each block's horizontal range against the restored shape.
	e.layoutIfNeeded()

	// Opening reveals the caret and may schedule a page jump; neither may
	// move the view after the place lands.
	e.wantReveal = false
	e.revealFirstLine = false
	e.centerReveal = false
	e.hasScrollTo = false
	e.pageJump = false
	e.scrollCenter = false
	e.scrollPlacement = 0
	e.hasGoal = false
	e.cancelPageJump()

	scroll := max(0, place.Scroll)
	maxScroll := e.scroll.MaxY
	if e.docH > 0 {
		maxScroll = max(e.docH-e.viewH, 0)
	}
	if maxScroll > 0 && scroll > maxScroll {
		scroll = maxScroll
	}
	e.scroll.Y = scroll
	e.restoreHorizontalScrolls(place.Horizontal)
	e.restoreVimMode(place.Mode, anchor != head)
	e.invalidate()
	return true
}

// foldRanges returns the collapsed sections as source ranges: the heading's
// first line and the end of the section it hides. Storing ranges rather than a
// count lets a restore find the headings again by position.
func (e *Editor) foldRanges() []TextRange {
	sections := e.foldSections()
	if len(e.folded) == 0 || len(sections) == 0 {
		return nil
	}
	ranges := make([]TextRange, 0, len(sections))
	for _, section := range sections {
		if e.folded[section.heading.lineStart] {
			ranges = append(ranges, TextRange{Start: section.model.HeadingStart, End: section.model.To})
		}
	}
	return ranges
}

// restoreFolds installs the stored collapsed sections. A range whose heading
// no longer starts where it did is dropped: the file changed, and guessing
// which section it became would collapse the wrong part of the note.
func (e *Editor) restoreFolds(ranges []TextRange) {
	if len(ranges) == 0 {
		e.applyFoldResult(paragraph.FoldResult{Folded: nil, Handled: true, Changed: true})
		return
	}
	sections := e.foldSections()
	byStart := make(map[int]struct{}, len(sections))
	for _, section := range sections {
		if section.model.HasContent {
			byStart[section.model.HeadingStart] = struct{}{}
		}
	}
	starts := make([]int, 0, len(ranges))
	for _, r := range ranges {
		if _, ok := byStart[r.Start]; ok {
			starts = append(starts, r.Start)
		}
	}
	e.applyFoldResult(paragraph.FoldResult{Folded: starts, Handled: true, Changed: true})
}

// horizontalScrolls returns every block whose horizontal offset is non-zero,
// keyed by the block's first source line. Diagrams keep their own pan offset
// in the view; both are recorded the same way.
func (e *Editor) horizontalScrolls() []BlockScroll {
	var scrolls []BlockScroll
	for _, l := range e.leaves {
		if l == nil {
			continue
		}
		if l.view != nil && l.view.diagramModel != nil {
			if l.view.diagX != 0 {
				scrolls = append(scrolls, BlockScroll{Offset: l.lineStart, X: l.view.diagX})
			}
			continue
		}
		if l.horizontal.Offset != 0 {
			scrolls = append(scrolls, BlockScroll{Offset: l.lineStart, X: l.horizontal.Offset})
		}
	}
	return scrolls
}

// restoreHorizontalScrolls puts each block's horizontal offset back. Offsets
// clamp to the block's current content width, so a note whose longest line
// shrank does not leave its block scrolled past the end.
func (e *Editor) restoreHorizontalScrolls(scrolls []BlockScroll) {
	if len(scrolls) == 0 {
		return
	}
	for _, entry := range scrolls {
		l := e.leafAtLineStart(entry.Offset)
		if l == nil || e.foldHidden(l) {
			continue
		}
		if l.view != nil && l.view.diagramModel != nil {
			box, contentW := e.diagramBox(l, l.view, 0, 0)
			maxOffset := max(contentW-box.W, 0)
			l.view.diagX = min(max(entry.X, 0), maxOffset)
			continue
		}
		e.setBlockHorizontal(l, entry.X)
	}
}

// leafAtLineStart finds the block whose first line is at off. A block's
// horizontal offset belongs to the block, not to any caret inside it, so a
// lookup by source offset alone would land in the wrong leaf.
func (e *Editor) leafAtLineStart(off int) *leaf {
	for _, l := range e.leaves {
		if l != nil && l.lineStart == off {
			return l
		}
	}
	return nil
}

// restoreVimMode returns the modal state after a place lands. Only Vim is
// restored: the default and Helix keymaps do not remember a mode. Visual is
// applied only when the restored selection is non-empty, because a visual mode
// over a collapsed caret would begin an operator on nothing.
func (e *Editor) restoreVimMode(mode string, hasSelection bool) {
	if e.Keymap() != "vim" {
		return
	}
	switch mode {
	case "insert":
		e.modalSetMode(helix.ModeInsert)
	case "visual":
		if hasSelection {
			e.modalSetMode(helix.ModeVisual)
			return
		}
		e.modalSetMode(helix.ModeNormal)
	default:
		e.modalSetMode(helix.ModeNormal)
	}
}
