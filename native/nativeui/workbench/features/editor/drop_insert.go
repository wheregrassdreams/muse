package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
)

// linkDropPlace is where a dropped link lands. block says the link is a block
// of its own, written between before and after at offset; otherwise it is
// written inline into a table cell and both separators are empty. atStart says
// the block comes before the first block of the document, rather than after
// the one under the pointer.
type linkDropPlace struct {
	offset        int
	before, after string
	block         bool
	atStart       bool
}

// CellInsertion reports where a link dropped at point would land: the caret
// offset inside the table cell under it. ok is false when the point is not in
// a cell's text — a drop on a table's pipes or its delimiter row is a drop on
// its structure, not on a cell.
//
// The cell is a byte range of the document source, so writing inside it is an
// ordinary text edit that the ordinary parse picks up.
func (e *Editor) CellInsertion(point ui.Point) (offset int, ok bool) {
	if e == nil {
		return 0, false
	}
	offset = e.hitTest(point.X, point.Y)
	return offset, e.OffsetInCell(offset)
}

// OffsetInCell reports whether a source offset sits inside the text of a table
// cell. The pipes and the delimiter row are the table's structure: a link
// written there would land between two cells rather than in one.
func (e *Editor) OffsetInCell(offset int) bool {
	if e == nil {
		return false
	}
	for _, t := range e.leaves {
		if t.kind != kTable || t.tab == nil {
			continue
		}
		for _, row := range t.tab.rows {
			for _, cell := range row {
				if offset >= cell.start && offset <= cell.end {
					return true
				}
			}
		}
	}
	return false
}

// linkDropPlaceAt reports where a link dropped at point lands, and whether it
// can land at all. It is the drop's one rule: a table cell takes the link
// inline, and every other safe place takes it as a block of its own right
// after the top-level block under the pointer.
//
// A line inside a list or a quotation belongs to that container, so the link
// goes after the container whole rather than splitting it in two. A fence of
// code or math, a block of HTML and the frontmatter are read as the exact
// lines they are written as: a block put at one of their lines would change
// what they mean, so those refuse the drop, as does a table's structure
// outside a cell.
func (e *Editor) linkDropPlaceAt(point ui.Point) (linkDropPlace, bool) {
	if e == nil {
		return linkDropPlace{}, false
	}
	e.layoutIfNeeded()
	if offset, ok := e.CellInsertion(point); ok {
		return linkDropPlace{offset: offset}, true
	}
	l := e.leafAtPoint(point.Y)
	if l == nil {
		return linkDropPlace{}, false
	}
	switch l.kind {
	case kTable, kCode, kMath, kHTML:
		return linkDropPlace{}, false
	}
	if l.frontMatter {
		return linkDropPlace{}, false
	}
	if l.isLine() {
		// A line owns no block: the link goes after the block before it, or
		// before the first block when the line is at the top. A line inside
		// a container is still inside the container's block.
		if b, ok := e.topBlockAt(l.start); ok {
			if openVerbatim(b) {
				return linkDropPlace{}, false
			}
			return e.linkPlaceAfter(b.End), true
		}
		if prev := e.blockLeafBefore(l.start); prev != nil {
			// A fence or a block of HTML without its closing line runs to the
			// end of the source: the line after its last one is still inside
			// it, and a block written there would be part of it.
			if b, ok := e.topBlockAt(prev.lineStart); ok && openVerbatim(b) {
				return linkDropPlace{}, false
			}
			return e.linkPlaceAfter(e.topBlockEnd(prev)), true
		}
		return e.linkPlaceAtStart(), true
	}
	// A line of text takes the link where the pointer is: a link inside a
	// paragraph, a heading or a list item is ordinary Markdown, and the caret
	// says exactly which character it follows. What lies left of the text is
	// the block's gutter, where a drop means the whole block, so it keeps the
	// block rule.
	if start, ok := e.caretRect(l.start); ok && point.X >= start.X {
		return linkDropPlace{offset: e.hitTest(point.X, point.Y)}, true
	}
	// Source no block holds — a link reference definition — is a block of
	// its own on the top level of the document.
	return e.linkPlaceAfter(e.topBlockEnd(l)), true
}

// eachTopBlock visits the document's top-level blocks in order, until visit
// returns false. A block's Next skips the lines it holds, so the lines of a
// list or a quotation are one visit and not one block each.
func (e *Editor) eachTopBlock(visit func(syntax.IncrementalBlock) bool) {
	if e == nil || e.p == nil {
		return
	}
	p := e.p.Parser()
	if p == nil {
		return
	}
	for i := 1; i < p.Len(); {
		b := p.Block(i)
		if !visit(b) {
			return
		}
		if b.Next <= i {
			return
		}
		i = b.Next
	}
}

// topBlockAt returns the top-level block holding off, from the parse: the
// block whose source span contains it. Source no block holds, as a blank line
// or a link reference definition, has none.
func (e *Editor) topBlockAt(off int) (syntax.IncrementalBlock, bool) {
	var found syntax.IncrementalBlock
	ok := false
	e.eachTopBlock(func(b syntax.IncrementalBlock) bool {
		if off >= b.Start && off <= b.End {
			found, ok = b, true
			return false
		}
		return true
	})
	return found, ok
}

// openVerbatim reports whether b is a verbatim block still open at the end of
// the source: a code fence, a block of math or HTML without its closing line
// runs on, so every line after it is still part of it.
func openVerbatim(b syntax.IncrementalBlock) bool {
	if !b.Open {
		return false
	}
	switch b.Kind {
	case syntax.IncrementalCodeBlock, syntax.IncrementalMathBlock, syntax.IncrementalHTMLBlock:
		return true
	}
	return false
}

// topBlockEnd returns where the top-level block holding l ends: the end of its
// last line, which is the whole list or quotation around a leaf, or the raw
// lines no block holds.
func (e *Editor) topBlockEnd(l *leaf) int {
	if b, ok := e.topBlockAt(l.lineStart); ok {
		return b.End
	}
	return lineEndAt(e.Source(), l.end)
}

// blockLeafBefore returns the last block leaf above off: the block a blank
// line at off follows.
func (e *Editor) blockLeafBefore(off int) *leaf {
	var before *leaf
	for _, l := range e.leaves {
		if l.lineStart >= off {
			break
		}
		if !l.isLine() && !e.foldHidden(l) {
			before = l
		}
	}
	return before
}

// linkPlaceAfter is the block after the line ending at offset. Two breaks open
// the block; a third keeps the block coming next from reading as the link's
// continuation when it starts on the very next line.
func (e *Editor) linkPlaceAfter(offset int) linkDropPlace {
	src := e.Source()
	offset = max(0, min(offset, len(src)))
	end := lineEndAt(src, offset)
	after := ""
	if end+1 < len(src) && src[end] == '\n' && !blankLineAt(src, end+1) {
		after = "\n"
	}
	return linkDropPlace{offset: end, before: "\n\n", after: after, block: true}
}

// linkPlaceAtStart is the block before the first block of the document: a
// blank line at the top has no block above it to follow.
func (e *Editor) linkPlaceAtStart() linkDropPlace {
	at := 0
	for _, l := range e.leaves {
		if !l.isLine() {
			at = l.lineStart
			break
		}
	}
	if at == 0 {
		// Nothing but lines: the link is the first line, and there is no
		// block below for it to run into.
		return linkDropPlace{offset: 0, block: true, atStart: true}
	}
	return linkDropPlace{offset: at, after: "\n\n", block: true, atStart: true}
}

// blankLineAt reports whether the line at off holds only whitespace, which
// Markdown reads as an empty line.
func blankLineAt(src string, off int) bool {
	if off < 0 || off >= len(src) {
		return true
	}
	return strings.TrimSpace(src[off:lineEndAt(src, off)]) == ""
}

// insertLink writes a dropped link at place, as one undoable edit, and leaves
// the caret after the link. The place already decided that writing there is
// safe — a cell's text, or a character boundary of a line of text — so this
// only writes what linkfmt formatted.
func (e *Editor) insertLink(place linkDropPlace, link string) bool {
	if e == nil || link == "" || place.offset < 0 {
		return false
	}
	caret := place.offset + len(place.before) + len(link)
	return e.writeAt(place.offset, place.before+link+place.after, caret)
}

// writeAt replaces the empty range at offset with text and puts the caret at
// caret, as one step the user takes back with one undo.
func (e *Editor) writeAt(offset int, text string, caret int) bool {
	e.layoutIfNeeded()
	before := e.Source()
	if offset < 0 || offset > len(before) {
		return false
	}
	e.setCaret(offset, false)
	e.begin(stepEdit)
	e.replace(offset, offset, text)
	e.commit(offset+len(text), offset+len(text))
	// A hidden closing delimiter — a link's ]] — is no stop of the display,
	// so the commit's normalization pulls the caret back inside the link.
	// Put it after what was written, where typing continues the line.
	if e.Caret() != caret {
		e.setCaret(caret, false)
	}
	return e.Source() != before
}
