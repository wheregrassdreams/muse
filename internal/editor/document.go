package editor

import (
	"github.com/egoist/mygo/ui"
	editorprojection "github.com/wheregrassdreams/muse-editor/markdown/render"
	sourceview "github.com/wheregrassdreams/muse-editor/markdown/source"
	"github.com/wheregrassdreams/muse-editor/markdown/syntax"
	tablemodel "github.com/wheregrassdreams/muse-editor/markdown/table"
	"github.com/wheregrassdreams/muse-editor/text/input"
	editormodel "github.com/wheregrassdreams/muse-editor/text/session"
	"github.com/wheregrassdreams/tarn/document/frontmatter"
	"github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
	"slices"
	"strings"
	"sync"
)

// The hidden frontmatter is a range the page does not paint, so it is also a
// range no caret, selection, search hit or replace range may enter. This file
// is the one clamp: the Session setters, Select, SelectAll and the navigation
// entry points ask bodyStart, and the vim adapter asks firstStop for "first
// line". Search reads the span's mask instead of filtering afterwards.
//
// The clamp is conditional: when the frontmatter is visible (source mode, or a
// caller that asked not to hide it) every offset is addressable as before.

// bodyStart is where the body begins while the frontmatter is hidden, or 0
// when it is visible or absent. e.frontmatter is refreshed by sync, so the
// clamp costs no scan.
func (e *Editor) bodyStart() int {
	if e == nil || !e.opts.HideFrontmatter {
		return 0
	}
	return e.frontmatter.BodyStart
}

// BodyStart is the first offset of the body while the frontmatter is hidden,
// and 0 when the frontmatter is visible or absent. Hosts use it to keep search
// and replace out of a range the page does not paint.
func (e *Editor) BodyStart() int { return e.bodyStart() }

// clampToBody keeps off out of the hidden frontmatter.
func (e *Editor) clampToBody(off int) int {
	if start := e.bodyStart(); start > 0 && off < start {
		return start
	}
	return off
}

// clampRange keeps both edges of a selection out of the hidden frontmatter.
// A range that would collapse clamps to the body's first offset.
func (e *Editor) clampRange(anchor, head int) (int, int) {
	start := e.bodyStart()
	if start <= 0 {
		return anchor, head
	}
	if anchor < start {
		anchor = start
	}
	if head < start {
		head = start
	}
	return anchor, head
}

// searchSource is what vim search and its highlights read: the note with the
// hidden YAML masked, so a match can never point inside it while every match
// after it keeps its real byte offset.
func (e *Editor) searchSource() string {
	src := e.Source()
	if e.bodyStart() == 0 {
		return src
	}
	return e.frontmatter.Mask(src)
}

// The external mark is Lucide's external-link, line set: a rounded box with an
// arrow leaving its top-right corner. Lucide draws it in a 24-unit box at 2.0
// stroke; the path's ink reaches from 3 to 21, plus one unit of half stroke, so
// 20 units. At the type's optical size (0.75 em, 11.25 DIP at 15) the stroke is
// about 1.1 DIP, which is the weight the user's crop asked for and still reads
// on a 1x display.
//
// The mark is type, not a glyph: 0.75 em tall, 0.18 em after the label, its box
// centred on the x-height's centre so the arrow's tip reaches about cap height,
// and drawn in the link ink at 85%. It is an inline object, so the following
// text keeps the gap instead of the mark overprinting it.
const (
	externalMarkEm      = 0.75
	externalMarkGapEm   = 0.18
	externalMarkXHeight = 0.53
	// externalMarkInkSpan is the part of the viewBox the stroke covers: 3..21
	// plus half the 2.0 stroke on each side. A mark that draws `mark` DIP of
	// ink is therefore a 24/20 icon.
	externalMarkInkSpan = 20.0
	externalMarkViewBox = 24.0
	externalMarkStroke  = 2.0
)

// externalMarkPath is Lucide's external-link geometry as one path, the three
// subpaths the set draws separately in its SVG: the arrow's corner, the
// diagonal that leaves the box, and the box itself, open at its top-right.
//
// The diagonal's `m-11 5` is a relative moveto from the arrow's corner (21,9),
// which puts its tail at (10,14). Tracing the path by hand once put it at
// (10,8), and the short shaft read as a tick on the box's top edge instead of
// an arrow rising out of it; keeping the path data, parsed, keeps the moveto
// honest.
const externalMarkPath = "M15 3h6v6m-11 5L21 3m-3 10v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"

// externalMarkSVG is that path as the set's own asset: a 24-unit viewBox,
// 2.0 stroke, round caps and joins, no fill.
const externalMarkSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="` + externalMarkPath + `"/></svg>`

var (
	externalMarkOnce sync.Once
	externalMarkIcon *ui.SVG
)

// externalMarkGlyph parses the mark's SVG once. The painter shows it as a
// mask in the link ink, as the rest of the app shows its icons, so every
// subpath, the relative moveto and the arcs reach the screen as the set drew
// them rather than as a trace of them.
func externalMarkGlyph() *ui.SVG {
	externalMarkOnce.Do(func() {
		externalMarkIcon = ui.MustParseSVG([]byte(externalMarkSVG))
	})
	return externalMarkIcon
}

// ExternalMarkBox returns the room the mark takes after a link label: the gap
// plus the mark, its height, and how far its box reaches below the baseline so
// that the mark is centred on the x-height.
func ExternalMarkBox(size float32) (width, height, descent float32) {
	mark := size * externalMarkEm
	return ExternalMarkGap(size) + mark, mark, (externalMarkEm - externalMarkXHeight) / 2 * size
}

// ExternalMarkGap is the space between the label's last glyph and the mark.
func ExternalMarkGap(size float32) float32 { return size * externalMarkGapEm }

// externalMarkGlyphRect is the room the 24-unit icon needs when its ink fills
// the mark's own box: the ink spans 2..22 of the viewBox, so the icon is 24/20
// of the ink box and begins two units before it.
func externalMarkGlyphRect(box ui.Rect) ui.Rect {
	unit := box.W / externalMarkInkSpan
	side := externalMarkViewBox * unit
	return ui.Rect{X: box.X - 2*unit, Y: box.Y - 2*unit, W: side, H: side}
}

// externalMarkBox is the mark's own box inside the inline object's room.
//
// The object's width is the gap before the mark and then the mark, except at
// the end of a block, where only the gap takes width and the mark hangs past
// the last word into the margin; taking the lesser side of the object would
// draw a gap-width dot exactly where a block ends, which is where most links
// that leave the app sit.
//
// Its reach is the mark plus its descent: the layout holds ObjectHeight above
// the baseline and ObjectDescent below, so the mark's box starts descent below
// the object's top and is the mark tall. Drawing the whole reach would make
// the mark 15% too large at 15 DIP and lift it off the x-height's centre.
func externalMarkBox(r ui.Rect, descent float32) (ui.Rect, bool) {
	mark := r.H - descent
	if mark <= 0 || r.W <= 0 {
		return ui.Rect{}, false
	}
	gap := r.W - mark
	if gap < 0 {
		gap = r.W
	}
	return ui.Rect{X: r.X + gap, Y: r.Y + descent, W: mark, H: mark}, true
}

// paintExternalLinkMark draws the mark in the link's ink at 85%: quiet enough
// to stay beside the label, solid enough that the 2.0 stroke survives the
// scaling. It lifts with the label on hover.
func (e *Editor) paintExternalLinkMark(o *object, r ui.Rect) {
	if o == nil {
		return
	}
	box, ok := externalMarkBox(r, o.descent)
	if !ok {
		return
	}
	ink := e.linkInkAt(o.linkRange).Alpha(externalMarkInkAlpha)
	e.addRenderOverlay(render.Overlay{
		Kind:   render.IconOverlay,
		Icon:   externalMarkGlyph(),
		Bounds: externalMarkGlyphRect(box),
		Color:  ink,
	}, true)
}

// bindSessionAdapters connects the production presentation layer to the
// backend-neutral Session. The Session remains the only owner of source,
// selection, revision and undo history; callbacks here read state or provide
// block-aware effects only.
func (e *Editor) bindSessionAdapters() {
	e.Session.BindPresentationAdapter(editormodel.PresentationAdapter{
		DispatchKey: func(event input.KeyEvent) bool {
			if e.wikiSuggestionKey(event) {
				return true
			}
			if e.tableHandleDrag != nil {
				if event.Key == input.KeyEscape {
					e.finishTableHandleDrag(true)
				}
				return true
			}
			if e.modalKeyEvent(event) {
				if event.Key == input.KeyEscape {
					e.inlineMath.SetPreviewHidden(true)
				}
				return true
			}
			if e.key(event) {
				e.updateWikiSuggestions()
				return true
			}
			return false
		},
		ApplyOperation: e.applyOperation,
	})
	e.Session.SetChangeHook(func(change editormodel.Change) {
		e.changeMu.Lock()
		e.pendingChanges = append(e.pendingChanges, change)
		e.changeMu.Unlock()
		if e.opts.Invalidate != nil {
			e.opts.Invalidate()
		}
	})
}

// drainSessionChanges applies committed source deltas to the incremental
// parser. Changes are queued because Session invokes the hook after releasing
// its own lock, potentially while a UI callback already holds paintMu.
func (e *Editor) drainSessionChanges() {
	e.changeMu.Lock()
	changes := e.pendingChanges
	e.pendingChanges = nil
	e.changeMu.Unlock()
	if len(changes) == 0 {
		return
	}
	for _, change := range changes {
		if change.Kind == editormodel.ChangeSelection {
			continue
		}
		if change.Kind == editormodel.ChangeReplaceSource || e.parserRevision != change.BeforeRevision {
			e.resetParserForChange(e.Session.Source(), e.Session.Revision())
			continue
		}
		ok := true
		// Edits address the transaction's original source. Apply right to left
		// so replacing a later range cannot shift an earlier range.
		for i := len(change.Edits) - 1; i >= 0; i-- {
			edit := change.Edits[i]
			if edit.Range.Start < 0 || edit.Range.End < edit.Range.Start || edit.Range.End > len(e.p.Source()) {
				ok = false
				break
			}
			if !e.p.ApplyEdit(edit.Range.Start, edit.Range.End, edit.Text) {
				ok = false
				break
			}
		}
		if !ok {
			e.resetParserForChange(e.Session.Source(), e.Session.Revision())
			continue
		}
		e.parserRevision = change.Revision
	}
}

func (e *Editor) resetParserForSource(source string) {
	e.resetParserForChange(source, e.Session.Revision())
}

func (e *Editor) resetParserForChange(source string, revision uint64) {
	// The span owns both conventions: End is where the parser's mask stops,
	// BodyStart is where the page's body begins.
	frontmatterEnd := frontmatter.SpanOf(source).End
	var imageInlines []syntax.IncrementalInline
	if frontmatterEnd == 0 {
		imageInlines, _ = syntax.LargeDataImageOnlySource(source)
	}
	e.p.Set(source, frontmatterEnd, imageInlines)
	e.pending, e.pendingMulti = nil, false
	e.parserRevision = revision
}

// Package editor is Muse's native WYSIWYG Markdown editor: one editing
// surface for the whole document, drawn by MyGo, with the Markdown source
// as its only state. The source is parsed after every edit and rendered as
// Typora renders it: block syntax (#, list markers, >, fences, pipes) is
// never shown, inline syntax (**, `, [](), $, ![]()) shows only around the
// caret, and everything else is drawn as the document reads.
//
// Every caret, selection and edit is a byte offset into the source, so
// nothing is ever serialized: what the editor saves is exactly what the
// user wrote, and an outside change (an AI tool, a file reload) is just
// another edit of the same string.

// exts is the Markdown the editor reads: GitHub's flavor, footnotes, math,
// alerts (`> [!NOTE]`, which Obsidian's callouts grow from) and mentions,
// with $…$ as inline math, as Typora writes it.
//
// GitHub's references are left out: `#123` parses as a reference to an
// issue, which would take a numeric Obsidian tag (`#2024`) away from the
// editor's own tag pass.
const exts = (syntax.IncrementalDefault &^ syntax.IncrementalExtReferences) | syntax.IncrementalExtDollarMath

// leafKind is what a leaf of the document is: the units the editor lays
// out one after another.
type leafKind uint8

const (
	kPara leafKind = iota
	kHeading
	kCode
	kMath
	kHTML
	kRule
	kTable
	// kRaw is source no block holds, as link reference definitions and
	// front matter: shown and edited as plain lines.
	kRaw
	// kPhantom is the empty paragraph the caret sits in before it holds
	// any text (see phantom).
	kPhantom
	// kBlank is a blank line of the source: a line, as every other leaf is,
	// with no text of its own. The caret stands on it, Enter opens another
	// below it and Backspace takes it away, because a blank line is a line
	// of the document and not the space between two blocks.
	kBlank
)

// contKind is what a container around a leaf is.
type contKind uint8

const (
	cQuote contKind = iota
	cItem
	cFootnote
)

// cont is a container a leaf is inside: a quotation, an item of a list or
// a footnote's definition, outermost first in leaf.conts.
type cont struct {
	kind  contKind
	alert syntax.IncrementalAlert
	title string
	// id is the container's block in the parse, which identifies it while
	// the source does not change.
	id int
	// start is the offset of its marker: >, a list item's bullet or
	// number, a footnote's [^.
	start int
	// An item's list: numbered or not, the number this item shows, its
	// bullet (-, *, +) or the delimiter after its number (. or )), whether
	// the list is tight, and how deep the list is nested in other lists.
	ordered bool
	num     int
	marker  byte
	tight   bool
	depth   int
	// task is the item's check box, taskAt the offset of its [.
	task   syntax.IncrementalTask
	taskAt int
	// label is a footnote's.
	label string
}

// line is a line of a code, math, HTML or raw leaf: its text without the
// prefixes of the containers around it, and the offset of that text.
type line struct {
	off  int
	text string
}

// leaf is a block the editor lays out: a paragraph, a heading, a block of
// code or math, a table, a rule, raw lines or the phantom paragraph.
// blockHorizontalState is toolkit-owned transient state for one rendered
// block. Scroll policy itself stays in the backend-neutral scroll package.
type blockHorizontalState struct {
	Offset    float32
	Shown     bool
	Indicator scrollbar.Indicator
}

type leaf struct {
	kind leafKind
	// Flags describing syntax owned by the leaf.
	fenced      bool
	pending     bool
	setext      bool
	frontMatter bool
	whole       bool
	// id is the leaf's block in the parse; -1 for raw lines and the
	// phantom.
	id int
	// start and end bound the leaf's editable content in the source: a
	// paragraph's text, a heading's without its #, a code block's lines
	// without the fences, a table from its first cell to its last.
	start, end int
	// lineStart is where the leaf's first line starts, prefixes included,
	// and syntaxStart where the leaf's own syntax starts on it, after the
	// prefixes of its containers: a heading's #, a fence's backticks.
	lineStart   int
	syntaxStart int
	// level is a heading's.
	level int
	// conts are the containers around the leaf, outermost first, and
	// firstOf the indices of those whose first leaf this is, which draw
	// their markers beside it.
	conts   []cont
	firstOf []int
	// tab is a table's rows and cells.
	tab *table
	// details are the cold fields used by code, HTML, raw and similar blocks.
	details *leafDetails

	// Where the last layout put the leaf, in the editor's content.
	x, y, w, h float32
	// view is the leaf as displayed and laid out (see leafView), geom a
	// table's grid, and table the table a cell is in. vp is what the view
	// was made for besides the leaf's own content.
	view       *leafView
	geom       *tableGeom
	table      *leaf
	horizontal blockHorizontalState
}

// leafDetails keeps line arrays and code-fence metadata out of the common
// prose leaf. It is allocated only for leaves that need those fields.
type leafDetails struct {
	lines              []line
	lang               string
	fenceEnd           int
	infoStart, infoEnd int
}

func (l *leaf) detail() *leafDetails {
	if l == nil {
		return nil
	}
	return l.details
}

func (l *leaf) ensureDetails() *leafDetails {
	if l.details == nil {
		l.details = &leafDetails{}
	}
	return l.details
}

func (l *leaf) codeLines() []line {
	if d := l.detail(); d != nil {
		return d.lines
	}
	return nil
}

func (l *leaf) language() string {
	if d := l.detail(); d != nil {
		return d.lang
	}
	return ""
}

func (l *leaf) fenceEndOffset() int {
	if d := l.detail(); d != nil {
		return d.fenceEnd
	}
	return 0
}

func (l *leaf) infoStartOffset() int {
	if d := l.detail(); d != nil {
		return d.infoStart
	}
	return 0
}

func (l *leaf) infoEndOffset() int {
	if d := l.detail(); d != nil {
		return d.infoEnd
	}
	return 0
}

// isText reports whether the leaf is edited as text with inline syntax.
func (l *leaf) isText() bool {
	return l.kind == kPara || l.kind == kHeading || l.kind == kPhantom || l.kind == kBlank
}

// isLine reports whether the leaf is a line of its own with no text the
// caret walks through: the phantom paragraph, or a blank line.
func (l *leaf) isLine() bool { return l.kind == kPhantom || l.kind == kBlank }

// innerItem returns the innermost list item around the leaf, if any.
func (l *leaf) innerItem() (cont, bool) {
	for i := len(l.conts) - 1; i >= 0; i-- {
		if l.conts[i].kind == cItem {
			return l.conts[i], true
		}
	}
	return cont{}, false
}

// opensItem reports whether the leaf is the first of its innermost item.
func (l *leaf) opensItem() bool {
	n := len(l.conts)
	return n > 0 && l.conts[n-1].kind == cItem && slices.Contains(l.firstOf, n-1)
}

// table is a table leaf's model: its rows of cells, each cell a text leaf
// of its own, and how its columns align.
type table struct {
	rows  [][]*leaf
	align []syntax.IncrementalAlign
	// delim is the source range of the delimiter row, below the header.
	delim [2]int
	// view is the immutable cell/line projection built on first use. Leaves
	// are rebuilt for every parse, so it cannot outlive the source it names.
	view *tablemodel.DocumentView
}

// cells returns the table's cells in reading order.
func (t *table) cells() []*leaf {
	var out []*leaf
	for _, r := range t.rows {
		out = append(out, r...)
	}
	return out
}

// cols returns the number of columns.
func (t *table) cols() int {
	n := len(t.align)
	for _, r := range t.rows {
		n = max(n, len(r))
	}
	return n
}

// lineStartAt returns the offset of the start of the line holding off.
func lineStartAt(src string, off int) int {
	off = min(max(off, 0), len(src))
	return strings.LastIndexByte(src[:off], '\n') + 1
}

// lineEndAt returns the offset of the end of the line holding off, before
// its newline.
func lineEndAt(src string, off int) int {
	off = min(max(off, 0), len(src))
	if i := strings.IndexByte(src[off:], '\n'); i >= 0 {
		return off + i
	}
	return len(src)
}

// leafArena reuses the leaves of the last parse. A document of a few
// thousand blocks would otherwise allocate a leaf, its containers and its
// lines on every keystroke; the arena keeps their memory and fills it
// again, so editing costs no allocations for the leaves it does not
// change.
type leafArena struct {
	// chunks give leaves stable addresses without one heap allocation per
	// node. The Editor keeps the parse's output order separately.
	chunks [][]leaf
	n      int
}

const leafArenaChunkSize = 256

// reset makes the arena empty, keeping the leaves to fill again. The
// lines and containers go first: they hold slices of the source, and a
// source no leaf holds can be freed even while its leaves are kept for
// their views.
func (a *leafArena) reset() {
	for i := 0; i < a.n; i++ {
		l := a.leafAt(i)
		clear(l.conts)
		l.conts = l.conts[:0]
		// Arenas can outlive the document that filled them. Drop retained
		// layouts and table projections for every used leaf, including leaves
		// the next parse is too small to reuse.
		l.view, l.geom, l.tab, l.table = nil, nil, nil, nil
		if d := l.details; d != nil {
			clear(d.lines)
			d.lines = d.lines[:0]
			d.lang = ""
			d.fenceEnd, d.infoStart, d.infoEnd = 0, 0, 0
		}
	}
	a.n = 0
}

// release drops the arena's backing chunks at a document boundary. Keeping
// them is useful between edits to one document, but can pin a large document's
// peak leaf capacity after the user opens a smaller note.
func (a *leafArena) release() {
	a.reset()
	a.chunks = nil
}

// get returns an empty leaf. The slices the leaf had keep their room;
// everything else is cleared, so a stale view or table cannot leak into
// the new parse.
func (a *leafArena) get() *leaf {
	chunkIndex := a.n / leafArenaChunkSize
	if chunkIndex == len(a.chunks) {
		a.chunks = append(a.chunks, make([]leaf, leafArenaChunkSize))
	}
	l := a.leafAt(a.n)
	a.n++
	conts, firstOf, details := l.conts[:0], l.firstOf[:0], l.details
	*l = leaf{}
	l.conts, l.firstOf, l.details = conts, firstOf, details
	return l
}

func (a *leafArena) leafAt(i int) *leaf {
	return &a.chunks[i/leafArenaChunkSize][i%leafArenaChunkSize]
}

// setConts fills l's containers with conts, reusing the room it has.
func setConts(l *leaf, conts []cont) []cont {
	l.conts = append(l.conts[:0], conts...)
	return l.conts
}

// viewText returns the source text a leaf's view is made of: its lines
// from its first line's start, through its content, and for a code or math
// block through its last line.
func viewText(src string, l *leaf) string {
	end := l.end
	if l.kind == kRule {
		end = max(end, l.lineStart)
	}
	if l.kind == kCode || l.kind == kMath {
		end = max(l.end, lineEndAt(src, l.lineStart))
	}
	return src[l.lineStart:max(end, l.lineStart)]
}

// sameText reports whether a leaf of oldSrc and one of src hold the same
// source text. Their spans sit at different offsets when an edit moved
// them, so the text is compared from each leaf's first line, as the views
// are.
func sameText(oldSrc, src string, a, b *leaf) bool {
	return viewText(oldSrc, a) == viewText(src, b)
}

// sameLeaf reports whether two leaves show the same thing: the same
// block, the same bytes of the source, the same containers and lines. A
// leaf the edit did not change then keeps the view and the height it had,
// so laying the document out again does not look up every leaf's view.
//
// Offsets are compared from the leaf's first line, not from the start of
// the document: an edit moves every offset after it, and the display a
// view holds is relative to that line too.
func sameLeaf(a, b *leaf) bool {
	rel := func(l *leaf, off int) int {
		if off < 0 {
			return off
		}
		return off - l.lineStart
	}
	if a.kind != b.kind || a.id != b.id || a.level != b.level ||
		rel(a, a.start) != rel(b, b.start) || rel(a, a.end) != rel(b, b.end) ||
		rel(a, a.syntaxStart) != rel(b, b.syntaxStart) ||
		a.fenced != b.fenced || a.language() != b.language() ||
		a.pending != b.pending || a.setext != b.setext ||
		a.frontMatter != b.frontMatter || a.whole != b.whole ||
		(a.table != nil) != (b.table != nil) ||
		(a.tab != nil) != (b.tab != nil) ||
		len(a.conts) != len(b.conts) || !slices.Equal(a.firstOf, b.firstOf) ||
		len(a.codeLines()) != len(b.codeLines()) {
		return false
	}
	// A fence's info string is only where its fence is: an unfenced block
	// has zeros in those fields, and offsets from the leaf's line would
	// make them differ for no reason.
	if a.fenced &&
		(rel(a, a.fenceEndOffset()) != rel(b, b.fenceEndOffset()) ||
			rel(a, a.infoStartOffset()) != rel(b, b.infoStartOffset()) ||
			rel(a, a.infoEndOffset()) != rel(b, b.infoEndOffset())) {
		return false
	}
	for i, c := range a.conts {
		d := b.conts[i]
		if c.kind != d.kind || c.id != d.id || rel(a, c.start) != rel(b, d.start) ||
			c.ordered != d.ordered || c.num != d.num || c.marker != d.marker ||
			c.tight != d.tight || c.depth != d.depth || c.task != d.task ||
			rel(a, c.taskAt) != rel(b, d.taskAt) || c.label != d.label {
			return false
		}
	}
	for i, ln := range a.codeLines() {
		if rel(a, ln.off) != rel(b, b.codeLines()[i].off) || ln.text != b.codeLines()[i].text {
			return false
		}
	}
	if a.tab == nil {
		return true
	}
	if !slices.Equal(a.tab.align, b.tab.align) ||
		(a.tab.delim == [2]int{}) != (b.tab.delim == [2]int{}) ||
		a.tab.delim != [2]int{} && (rel(a, a.tab.delim[0]) != rel(b, b.tab.delim[0]) ||
			rel(a, a.tab.delim[1]) != rel(b, b.tab.delim[1])) ||
		len(a.tab.rows) != len(b.tab.rows) {
		return false
	}
	for r, row := range a.tab.rows {
		if len(row) != len(b.tab.rows[r]) {
			return false
		}
		for c, cell := range row {
			if !sameLeaf(cell, b.tab.rows[r][c]) {
				return false
			}
		}
	}
	return true
}

// buildLeaves adapts detached Markdown projection values into the editor's
// arena-backed host leaves. The projection package never receives or retains
// Editor, leaf, layout, or MyGo state.
func buildLeaves(src string, d sourceview.SyntaxView, fm int, a *leafArena, projector *editorprojection.SourceProjector) []*leaf {
	return adaptDocumentBlocks(projector.Build(src, d, fm), a)
}

func adaptDocumentBlocks(projected []*editorprojection.SourceBlock, a *leafArena) []*leaf {
	if len(projected) == 0 && projected == nil {
		return nil
	}
	a.reset()
	out := make([]*leaf, 0, len(projected))
	var adapt func(*editorprojection.SourceBlock, *leaf) *leaf
	adapt = func(block *editorprojection.SourceBlock, tableOwner *leaf) *leaf {
		if block == nil {
			return nil
		}
		l := a.get()
		l.kind = hostLeafKind(block.Kind)
		l.fenced, l.pending, l.setext = block.Fenced, block.Pending, block.Setext
		l.frontMatter, l.whole = block.FrontMatter, block.Whole
		l.id, l.start, l.end = block.ID, block.Start, block.End
		l.lineStart, l.syntaxStart, l.level = block.LineStart, block.SyntaxStart, block.Level
		l.conts = l.conts[:0]
		for _, container := range block.Containers {
			l.conts = append(l.conts, cont{
				kind: hostContainerKind(container.Kind), alert: container.Alert, title: container.Title,
				id: container.ID, start: container.Start, ordered: container.Ordered,
				num: container.Number, marker: container.Marker, tight: container.Tight,
				depth: container.Depth, task: container.Task, taskAt: container.TaskAt, label: container.Label,
			})
		}
		l.firstOf = append(l.firstOf[:0], block.FirstOf...)
		l.table = tableOwner
		if details := block.Details; details != nil {
			d := l.ensureDetails()
			d.lang = details.Language
			d.fenceEnd, d.infoStart, d.infoEnd = details.FenceEnd, details.InfoStart, details.InfoEnd
			for _, sourceLine := range details.Lines {
				d.lines = append(d.lines, line{off: sourceLine.Offset, text: sourceLine.Text})
			}
		}
		if tableProjection := block.Table; tableProjection != nil {
			t := &table{align: append([]syntax.IncrementalAlign(nil), tableProjection.Align...), delim: tableProjection.Delimiter}
			l.tab = t
			for _, sourceRow := range tableProjection.Rows {
				row := make([]*leaf, 0, len(sourceRow))
				for _, cell := range sourceRow {
					row = append(row, adapt(cell, l))
				}
				t.rows = append(t.rows, row)
			}
		}
		return l
	}
	for _, block := range projected {
		out = append(out, adapt(block, nil))
	}
	return out
}

func hostLeafKind(kind editorprojection.SourceKind) leafKind {
	switch kind {
	case editorprojection.SourceParagraph:
		return kPara
	case editorprojection.SourceHeading:
		return kHeading
	case editorprojection.SourceCode:
		return kCode
	case editorprojection.SourceMath:
		return kMath
	case editorprojection.SourceHTML:
		return kHTML
	case editorprojection.SourceRule:
		return kRule
	case editorprojection.SourceTableBlock:
		return kTable
	case editorprojection.SourceRaw:
		return kRaw
	case editorprojection.SourcePhantom:
		return kPhantom
	case editorprojection.SourceBlank:
		return kBlank
	default:
		return kRaw
	}
}

func hostContainerKind(kind editorprojection.SourceContainerKind) contKind {
	switch kind {
	case editorprojection.SourceQuote:
		return cQuote
	case editorprojection.SourceItem:
		return cItem
	case editorprojection.SourceFootnote:
		return cFootnote
	default:
		return cQuote
	}
}

// rawLeaf and codeDocLeaf build host-only synthetic leaves used by embedded
// code mode and transient comment display; Markdown AST projection belongs to
// projection.
func rawLeaf(a *leafArena, src string, start, end int, front bool) *leaf {
	l := a.get()
	l.kind, l.id, l.lineStart, l.syntaxStart, l.frontMatter = kRaw, -1, start, start, front
	details := l.ensureDetails()
	for off := start; off <= end && off < len(src); {
		lineEnd := min(lineEndAt(src, off), end)
		details.lines = append(details.lines, line{off: off, text: strings.TrimSuffix(src[off:lineEnd], "\r")})
		off = lineEnd + 1
	}
	if len(details.lines) == 0 {
		l.start, l.end = start, start
		return l
	}
	l.start = details.lines[0].off
	last := details.lines[len(details.lines)-1]
	l.end = last.off + len(last.text)
	return l
}

func codeDocLeaf(a *leafArena, src, language string) *leaf {
	l := rawLeaf(a, src, 0, len(src), false)
	l.kind, l.whole = kCode, true
	details := l.ensureDetails()
	if language != "text" {
		details.lang = language
	}
	if len(details.lines) == 0 {
		details.lines = append(details.lines, line{off: 0})
	}
	if n := len(details.lines); n > 0 && len(src) > 0 && src[len(src)-1] == '\n' && details.lines[n-1].off+len(details.lines[n-1].text) < len(src) {
		details.lines = append(details.lines, line{off: len(src)})
	}
	l.start = details.lines[0].off
	last := details.lines[len(details.lines)-1]
	l.end = last.off + len(last.text)
	return l
}
