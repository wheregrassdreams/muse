package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/paragraph"
	editorprojection "github.com/wheregrassdreams/tarn/editor/core/markdown/render"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"
	paragraphui "github.com/wheregrassdreams/tarn/internal/editor/blocks/paragraph"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
)

// foldSection describes the source range hidden by one heading fold.
type foldSection struct {
	heading *leaf
	model   paragraph.FoldSection
}

func (e *Editor) resetFolds() {
	e.folded = nil
	e.foldRevision++
	e.foldSectionsCache = nil
	e.foldCacheStamp.clear()
	e.unitStamp.clear()
	e.unitList = nil
}

func (e *Editor) foldSections() []foldSection {
	e.sync()
	if e.foldCacheStamp.is(e.Session.Revision()) && e.foldSectionsCache != nil {
		return e.foldSectionsCache
	}
	headings := make([]*leaf, 0, len(e.railLeaves))
	modelHeadings := make([]paragraph.HeadingRange, 0, len(e.railLeaves))
	for _, l := range e.leaves {
		if l.kind == kHeading {
			headings = append(headings, l)
			modelHeadings = append(modelHeadings, paragraph.HeadingRange{
				Start: l.lineStart, End: l.end,
				ContentStart: paragraph.HeadingContentStart(e.Source(), blockEnd(e.Source(), l)),
				Level:        l.level, Pending: l.pending,
			})
		}
	}
	blocks := make([]paragraph.BlockRange, 0, len(e.leaves))
	for _, l := range e.leaves {
		blocks = append(blocks, paragraph.BlockRange{LineStart: l.lineStart, Structural: l.isLine()})
	}
	models := paragraph.BuildFoldSections(len(e.Source()), modelHeadings, blocks)
	byStart := make(map[int]*leaf, len(headings))
	for _, h := range headings {
		byStart[h.lineStart] = h
	}
	sections := make([]foldSection, 0, len(models))
	for _, model := range models {
		if h := byStart[model.HeadingStart]; h != nil {
			sections = append(sections, foldSection{heading: h, model: model})
		}
	}
	e.foldSectionsCache = sections
	e.foldCacheStamp.set(e.Session.Revision())
	return sections
}

func (e *Editor) foldSectionAtHeading(h *leaf) (foldSection, bool) {
	if h == nil || h.kind != kHeading || h.pending {
		return foldSection{}, false
	}
	for _, section := range e.foldSections() {
		if section.model.HeadingStart == h.lineStart {
			return section, section.model.HasContent
		}
	}
	return foldSection{}, false
}

func (e *Editor) isFoldedHeading(h *leaf) bool {
	return h != nil && e.folded[h.lineStart]
}

func (e *Editor) foldHidden(l *leaf) bool {
	if l == nil || len(e.folded) == 0 {
		return false
	}
	for _, section := range e.foldSections() {
		if l != section.heading && section.model.Hides(e.folded[section.heading.lineStart], l.lineStart) {
			return true
		}
	}
	return false
}

// isFoldedSourceOffset reports whether a source offset belongs to hidden
// content. Source selection can remain intact while the presentation stays
// folded; only explicit navigation to the offset expands its parents.
func (e *Editor) isFoldedSourceOffset(off int) bool {
	sections := e.foldSections()
	models := make([]paragraph.FoldSection, len(sections))
	folded := make([]int, 0, len(e.folded))
	for i, section := range sections {
		models[i] = section.model
		if e.folded[section.heading.lineStart] {
			folded = append(folded, section.heading.lineStart)
		}
	}
	return paragraph.FoldedContains(models, folded, off)
}

// nextVisibleSourceOffset advances from a hidden source offset to the next
// visible logical block in dir, without changing the document or fold state.
func (e *Editor) nextVisibleSourceOffset(off, dir int) int {
	if dir == 0 || !e.isFoldedSourceOffset(off) {
		return off
	}
	for _, l := range e.leaves {
		if e.foldHidden(l) {
			continue
		}
		if dir > 0 && l.lineStart > off {
			if s, ok := e.edgeStop(l, false); ok {
				return s
			}
		}
	}
	for i := len(e.leaves) - 1; i >= 0; i-- {
		l := e.leaves[i]
		if e.foldHidden(l) {
			continue
		}
		if dir < 0 && l.lineStart < off {
			if s, ok := e.edgeStop(l, true); ok {
				return s
			}
		}
	}
	for _, section := range e.foldSections() {
		if e.folded[section.heading.lineStart] && off >= section.model.From && off < section.model.To {
			return section.heading.end
		}
	}
	return off
}

func (e *Editor) toggleFold(h *leaf) {
	_, ok := e.foldSectionAtHeading(h)
	if !ok {
		return
	}
	wasFolded := e.folded[h.lineStart]
	caret := 0
	if wasFolded {
		caret, _ = e.edgeStop(h, false)
	}
	sections, folded := e.foldModels()
	result := paragraph.ApplyFold(sections, folded, paragraph.FoldToggle, h.lineStart, e.selectionFocus())
	e.applyFoldResult(result)
	if result.Changed {
		if wasFolded {
			e.setCaret(caret, false)
		}
		for _, start := range result.Folded {
			if start == h.lineStart {
				e.clearTableSelection()
				break
			}
		}
	}
}

func (e *Editor) expandFoldsAt(off int) bool {
	sections, folded := e.foldModels()
	result := paragraph.ExpandFoldsAt(sections, folded, off)
	e.applyFoldResult(result)
	return result.Changed
}

func (e *Editor) expandFoldsForRange(start, end int) {
	sections, folded := e.foldModels()
	e.applyFoldResult(paragraph.ExpandFoldsForRange(sections, folded, start, end))
}

func (e *Editor) foldChevronRect(h *leaf) (x, y, size float32, ok bool) {
	if _, ok := e.foldSectionAtHeading(h); !ok || e.foldHidden(h) || h.view == nil || h.view.layout == nil {
		return 0, 0, 0, false
	}
	lines := h.view.layout.Lines()
	if len(lines) == 0 {
		return 0, 0, 0, false
	}
	column := e.gutterColumn()
	foldSize := paragraphui.ChevronSize(e.lk.size)
	if column.W < foldSize {
		// The same narrow window that leaves no handle column leaves no fold
		// column: the control must not slide into the heading it belongs to.
		return 0, 0, 0, false
	}
	anchor := h.y + h.view.ty + lines[0].Rect.Y + lines[0].Rect.H/2
	chevron := column.slots(anchor, foldSize).Fold
	return chevron.X, chevron.Y, chevron.W, true
}

// foldFrame supplies detached heading geometry to paragraphui. It keeps
// leaf/layout ownership in the editor host while leaving hit-testing to the
// UI adapter.
func (e *Editor) foldFrame() paragraphui.FoldFrame {
	e.layoutIfNeeded()
	views := make([]paragraphui.FoldHeadingView, 0, len(e.railLeaves))
	for _, h := range e.leaves {
		if h.kind != kHeading || e.foldHidden(h) || h.view == nil || h.view.layout == nil {
			continue
		}
		cx, cy, size, ok := e.foldChevronRect(h)
		if !ok {
			continue
		}
		layoutLines := h.view.layout.Lines()
		lines := make([]paragraphui.HeadingLine, 0, len(layoutLines))
		for lineIndex, line := range layoutLines {
			lines = append(lines, paragraphui.HeadingLine{Rect: ui.Rect{
				X: h.x + h.view.tx + line.Rect.X,
				Y: h.y + h.view.ty + line.Rect.Y,
				W: line.Rect.W,
				H: line.Rect.H,
			}, First: lineIndex == 0})
		}
		views = append(views, paragraphui.FoldHeadingView{
			SourceStart: h.lineStart,
			Foldable:    true,
			Folded:      e.isFoldedHeading(h),
			Chevron:     ui.Rect{X: cx, Y: cy, W: size, H: size},
			Lines:       lines,
		})
	}
	return paragraphui.FoldFrame{Headings: views, HoveredStart: e.foldHover}
}

// foldHeadingAt returns the foldable heading under the pointer. The visible
// title lines and chevron corridor are tested by paragraphui against a
// detached geometry snapshot.
func (e *Editor) foldHeadingAt(x, y float32) *leaf {
	action, ok := paragraphui.HeadingAt(e.foldFrame(), x, y)
	if !ok {
		return nil
	}
	for _, h := range e.leaves {
		if h.kind == kHeading && h.lineStart == action.SourceStart {
			return h
		}
	}
	return nil
}

func (e *Editor) foldChevronAt(x, y float32) *leaf {
	action, ok := paragraphui.ChevronAt(e.foldFrame(), x, y)
	if !ok {
		return nil
	}
	for _, h := range e.leaves {
		if h.kind == kHeading && h.lineStart == action.SourceStart {
			return h
		}
	}
	return nil
}

// Typed breaks are view-local source anchors, not extra source characters.
// They preserve a line the user explicitly filled/created while keeping
// imported Markdown soft wrapping stable during all caret/focus movement.
func (e *Editor) rememberTypedBreak(at int) {
	e.typedBreaks.Remember(e.Source(), at)
}

func (e *Editor) trackBlankLineInput(text string, kind stepKind) {
	input := paragraph.BlankInput{
		Enabled:            e.opts.PreserveTypedLineBreaks,
		CollapseSoftBreaks: e.opts.SoftBreaksAsSpaces,
		CollapsedSelection: e.Session.Selection().Anchor == e.Caret(),
		PhantomParagraph:   e.phantom != nil,
		Source:             e.Source(),
		Caret:              e.Caret(),
		Text:               text,
	}
	// Avoid forcing a layout/unit lookup for ordinary input. Policy still lives
	// in paragraph; this is only a cheap gate before supplying its parser fact.
	if !paragraph.ShouldProcessInput(input) {
		return
	}
	blankLine := false
	if e.phantom == nil {
		start := lineStartAt(e.Source(), e.Caret())
		l := e.unitAt(start)
		blankLine = l != nil && l.kind == kBlank
	}
	input.BlankSourceLine = blankLine
	plan := paragraph.PlanBlankInput(input)
	if !plan.BeginHistory {
		return
	}
	e.begin(kind)
	for _, at := range plan.RememberBreaks {
		e.rememberTypedBreak(at)
	}
}

func (e *Editor) rememberInsertedBreaks(at int, text string) {
	if !e.opts.PreserveTypedLineBreaks {
		return
	}
	e.typedBreaks.RememberInserted(at, text)
}

func (e *Editor) moveTypedBreaks(from, to int, text string) {
	e.typedBreaks.ApplyEdit(from, to, text, e.preserveInsertedBreaks)
}

// HasTypedBreak is the narrow paragraph UI capability for determining whether
// a rendered source break was explicitly introduced or preserved by editing.
func (e *Editor) HasTypedBreak(from, to int) bool {
	if !e.opts.PreserveTypedLineBreaks {
		return false
	}
	return e.typedBreaks.Contains(from, to)
}

// TypedBreakCacheKey returns the relative break projection used in a paragraph
// view's cache identity.
func (e *Editor) TypedBreakCacheKey(lineStart, lineEnd int) string {
	if !e.opts.PreserveTypedLineBreaks {
		return ""
	}
	return e.typedBreaks.Key(lineStart, lineEnd)
}

// quoteContainer preserves parser-owned containers and extends alert headers
// with Obsidian's optional title; source and byte offsets remain untouched.
func quoteContainer(src string, id int, b syntax.IncrementalBlock) cont {
	projected := editorprojection.SourceQuoteContainer(src, id, b)
	return cont{kind: hostContainerKind(projected.Kind), alert: projected.Alert, title: projected.Title, id: projected.ID, start: projected.Start}
}
func isCalloutContainer(c cont) bool {
	kind := editorprojection.SourceQuote
	if c.kind == cItem {
		kind = editorprojection.SourceItem
	} else if c.kind == cFootnote {
		kind = editorprojection.SourceFootnote
	}
	return editorprojection.IsSourceCalloutContainer(editorprojection.SourceContainer{Kind: kind, Alert: c.alert})
}

// paintCallouts must run before quote bars and text. The caller excludes
// isCalloutContainer containers from ordinary quotation bars.
func (e *Editor) paintCallouts(p *ui.Painter, ox, oy float32) {
	vis := p.Visible()
	top, bottom := vis.Y-oy-40, vis.Y-oy+vis.H+40
	// Only leaves that can contribute pixels to this frame are needed here.
	// A callout that extends beyond the viewport is clipped by the painter, so
	// its visible portion can be accumulated from the visible leaves alone.
	lines := e.calloutLines(e.paintVisibleSpan(top, bottom))
	for _, block := range render.ProjectCallouts(lines, top, bottom) {
		block.Bounds.X += ox
		block.Bounds.Y += oy
		e.renderScratch.addBlock(block)
	}
}

func (e *Editor) calloutLines(visible []*leaf) []render.CalloutLine {
	var lines []render.CalloutLine
	for _, l := range visible {
		x := e.colX
		for _, c := range l.conts {
			if isCalloutContainer(c) {
				header := &leaf{lineStart: lineStartAt(e.Source(), c.start), conts: []cont{c}}
				lines = append(lines, render.CalloutLine{
					ID: c.id, X: x, Y: l.y, Height: l.h, Right: e.colX + e.colW,
					FontSize: e.lk.size, Title: c.title, Alert: renderAlertKind(c.alert),
					HeaderSourceRevealed: e.calloutHeaderSourceOpen(header),
				})
			}
			x += e.indentOf([]cont{c})
		}
	}
	return lines
}

func renderAlertKind(alert syntax.IncrementalAlert) render.AlertKind {
	switch alert {
	case syntax.IncrementalAlertTip:
		return render.AlertTip
	case syntax.IncrementalAlertImportant:
		return render.AlertImportant
	case syntax.IncrementalAlertWarning:
		return render.AlertWarning
	case syntax.IncrementalAlertCaution:
		return render.AlertCaution
	default:
		return render.AlertNote
	}
}

// calloutHeader identifies the source line rather than comparing its text to
// body content. Keeping that line as a leaf makes every header byte addressable.
func (e *Editor) calloutHeader(l *leaf) (cont, int, bool) {
	for i := len(l.conts) - 1; i >= 0; i-- {
		c := l.conts[i]
		if isCalloutContainer(c) && lineStartAt(e.Source(), c.start) == l.lineStart {
			return c, lineEndAt(e.Source(), c.start), true
		}
	}
	return cont{}, 0, false
}

// calloutHeaderSourceOpen is shared by the source projection and semantic
// chrome: the preview title/icon is hidden exactly while the header's source
// line is under the caret or a real source selection.
func (e *Editor) calloutHeaderSourceOpen(l *leaf) bool {
	return e.calloutHeaderSourceOpenAt(l, e.revealCaret())
}

func (e *Editor) calloutHeaderSourceOpenAt(l *leaf, caret int) bool {
	_, end, ok := e.calloutHeader(l)
	if !ok {
		return false
	}
	return caret >= l.lineStart && caret <= end ||
		sourceRangeTargeted(e, l.lineStart, end, false)
}

func (e *Editor) projectCalloutHeader(b *builder, l *leaf, at int) {
	_, end, ok := e.calloutHeader(l)
	if !ok {
		return
	}
	sourceOpen := e.calloutHeaderSourceOpenAt(l, b.reveal)
	old := append([]piece(nil), b.pieces...)
	b.pieces = nil
	b.text.Reset()
	b.u16 = 0
	if sourceOpen {
		b.marker(l.lineStart, end, istyle{})
	} else {
		if b.quotePrefixMode {
			b.prefixSpacer(l.start, b.prefixIndent)
		}
		// Invisible atom retains the line's source extent and hit target.
		b.spanAtom(l.start, end, " ", b.span(istyle{}))
	}
	for _, v := range old {
		a, z := b.base+v.s0, b.base+v.s1
		if z <= end {
			continue
		}
		if a < end {
			if v.kind == pText {
				v.text = v.text[end-a:]
				v.s0 = end - b.base
			} else {
				continue
			}
		}
		b.add(v)
	}
}
