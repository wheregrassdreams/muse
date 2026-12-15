package editor

import (
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/wheregrassdreams/tarn/editor/core/markdown/paragraph"
	syntax "github.com/wheregrassdreams/tarn/editor/core/markdown/syntax"

	"github.com/wheregrassdreams/tarn/editor/core/markdown/diagrams"
	"github.com/wheregrassdreams/tarn/editor/core/text/layout"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	"github.com/wheregrassdreams/tarn/internal/editor/provider"
	render "github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/internal/editor/textlayout"
	"github.com/wheregrassdreams/tarn/internal/ui/scrollbar"
)

func uiMarkdownColor(c color.RGBA) style.Color {
	return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}

// look is how the document looks, resolved from the window's theme and the
// editor's options as a frame builds.
type look struct {
	dark          bool
	smart         bool
	softBreaks    bool
	editingBreaks bool
	// size is the body text's, lh its line height as a multiple of it.
	size, lh    float32
	font, mono  string
	headingFont string
	bodyWeight  int
	monoWeight  int
	// headingW12 and headingW36 are the heading scale's two weights, or zero
	// for the shared typography defaults. They are part of the look so a lab
	// change re-lays the leaves that were shaped with the old ones.
	headingW12 int
	headingW36 int
	text       style.Color
	muted      style.Color
	accent     style.Color
	heading    style.Color
	link       style.Color
	linkHover  style.Color
	marker     style.Color
	codeBg     style.Color
	codeText   style.Color
	panel      style.Color
	border     style.Color
	quoteBar   style.Color
	selection  style.Color
	caret      style.Color
	markBg     style.Color
	code       *editor.Theme
	prov       provider.Theme
}

// lookKey is what of the look the shaped leaves depend on.
type lookKey struct {
	dark          bool
	smart         bool
	softBreaks    bool
	editingBreaks bool
	size, lh      float32
	font, mono    string
	headingFont   string
	bodyWeight    int
	monoWeight    int
	headingW12    int
	headingW36    int
	text          style.Color
	accent        style.Color
	prov          provider.Theme
}

func (lk *look) key() lookKey {
	return lookKey{dark: lk.dark, smart: lk.smart, softBreaks: lk.softBreaks, editingBreaks: lk.editingBreaks, size: lk.size, lh: lk.lh, font: lk.font, mono: lk.mono, headingFont: lk.headingFont, bodyWeight: lk.bodyWeight, monoWeight: lk.monoWeight, headingW12: lk.headingW12, headingW36: lk.headingW36, text: lk.text, accent: lk.accent, prov: lk.prov}
}

// setLook resolves the look from the theme and the options.
func (e *Editor) setLook(t *ui.Theme) {
	lk := &e.lk
	lk.dark = t.Dark
	lk.smart = !e.opts.DisableSmartTypography
	lk.softBreaks = e.opts.SoftBreaksAsSpaces
	lk.editingBreaks = e.opts.PreserveTypedLineBreaks
	lk.size = e.opts.FontSize
	if lk.size <= 0 {
		lk.size = defaultBodySize
	}
	lk.lh = e.opts.LineHeight
	if lk.lh <= 0 {
		lk.lh = defaultLineHeight
	}
	lk.font = e.opts.Font
	if lk.font == "" {
		lk.font = t.Font
	}
	lk.mono = e.opts.MonoFont
	if lk.mono == "" {
		lk.mono = "monospace"
	}
	// The heading face and the text weights are saved-choice overrides: empty
	// or zero keeps the look the shipped type has.
	lk.headingFont = e.opts.HeadingFont
	lk.bodyWeight = e.opts.BodyWeight
	lk.monoWeight = e.opts.MonoWeight
	lk.headingW12, lk.headingW36 = e.opts.HeadingWeightH12, e.opts.HeadingWeightH36
	lk.prov = e.opts.Theme
	markdownColors := lk.prov.MarkdownColors(t.Dark)
	lk.text = uiMarkdownColor(markdownColors.Body)
	lk.heading = uiMarkdownColor(markdownColors.Heading)
	lk.muted = uiMarkdownColor(lk.prov.MutedColor(t.Dark))
	lk.accent = lk.prov.AccentColor(t.Accent)
	lk.link, lk.linkHover = lk.prov.LinkColors(lk.accent, t.Dark)
	lk.marker = uiMarkdownColor(markdownColors.Marker)
	lk.border = lk.prov.BorderColor(t.Border)
	lk.selection = lk.prov.SelectionColor(t.Selection)
	lk.caret = lk.prov.CaretColor(lk.accent)
	lk.codeBg = uiMarkdownColor(markdownColors.InlineCodeBackground)
	lk.codeText = uiMarkdownColor(markdownColors.InlineCodeText)
	lk.panel = uiMarkdownColor(markdownColors.CodePanel)
	lk.quoteBar = uiMarkdownColor(markdownColors.Rule)
	// Palette.Soft is intentionally faint; lift it enough for Markdown marks
	// to remain visible at paragraph scale across every accent preset.
	lk.markBg = lk.prov.MarkBackground(lk.accent, t.Dark)
	lk.code = lk.prov.CodeTheme(t)
}

// span returns how text in style st looks, in a leaf of text of size.
func (lk *look) span(st istyle, size float32) ui.Span {
	sp := render.ResolveInlineStyle(lk.renderStyle(), render.InlineStyle{
		Bold: st.bold, Italic: st.italic, Strike: st.strike, Code: st.code,
		Mono: st.mono, Link: st.link, Tag: st.tag, Under: st.under,
		Mark: st.mark, Sup: st.sup, Sub: st.sub, Kbd: st.kbd,
		LinkHover: st.linkHover, LinkExternal: st.linkExternal, LinkInvalid: st.linkInvalid,
		LinkGlow:   st.linkLift,
		CodeJoined: st.codeJoined, Marker: st.marker, Muted: st.muted,
		Heading: st.heading, Color: st.color, Background: st.bg,
	}, size)
	if st.weight > 0 && !st.bold {
		sp = spanWith(sp, style.FontWeight(st.weight))
	}
	return sp
}

func (lk *look) renderStyle() render.Style {
	return render.Style{
		Dark: lk.dark, Text: lk.text, Muted: lk.muted, Accent: lk.accent,
		Marker: lk.marker, Heading: lk.heading, Link: lk.link, LinkHover: lk.linkHover,
		InlineCodeText: lk.codeText, InlineCodeBackground: lk.codeBg, MarkBackground: lk.markBg,
		Font: lk.font, Mono: lk.mono, HeadingFont: lk.headingFont,
		BodyWeight: lk.bodyWeight, MonoWeight: lk.monoWeight,
	}
}

// headingSize returns the size of the text of a heading of level.
func (lk *look) headingSize(level int) float32 {
	if level >= 1 && level <= 6 && lk.prov.HeadingSizesOverride[level-1] > 0 {
		return lk.prov.HeadingSizesOverride[level-1]
	}
	return render.HeadingSize(level, lk.size)
}

func headingWeight(level int) int { return render.HeadingWeight(level) }

// lookHeadingWeight is the heading scale's weight for a level as this frame's
// look resolved it, falling back to the shared typography when the lab is off.
func (lk *look) lookHeadingWeight(level int) int {
	if level >= 1 && level <= 6 && lk.prov.HeadingWeightsOverride[level-1] > 0 {
		return lk.prov.HeadingWeightsOverride[level-1]
	}
	if level <= 2 && lk.headingW12 > 0 {
		return lk.headingW12
	}
	if level > 2 && lk.headingW36 > 0 {
		return lk.headingW36
	}
	return headingWeight(level)
}

// Spacing, in ems of the body text.
const (
	quoteIndent = layout.QuoteIndentEm
	itemIndent  = layout.ListIndentEm
	// headingBlankGap is what the first blank line under a heading takes, in
	// ems of body text: with the heading's own bottom margin it reads as one
	// margin rather than as an empty line of text.
	headingBlankGap = float32(0.7)

	// panelTopEm is the least air above a table, code or math panel, in ems of
	// body text.
	panelTopEm = float32(1.2)

	codePadX = layout.CodePaddingXEm
	codePadY = layout.CodePaddingYEm
	// Tables sit tighter than the dependency's 0.7em / 0.55em: they are the
	// densest block in a document, and the taller rows read as cards.
	cellPadX = float32(0.6)
	cellPadY = float32(0.32)
)

// leafView is a leaf as the editor shows it: its display, laid out, and
// the boxes around it, relative to the leaf's box.
type leafView struct {
	disp   display
	layout *textlayout.Layout
	params viewParams
	// empty tells a layout of nothing: shaped from a space, for its height.
	empty bool
	// tx and ty place the layout in the leaf's box.
	tx, ty float32
	h      float32
	// panel fills the box behind the text: code, math being edited, front
	// matter.
	panel bool
	// slotOverflow is how the slot holding this view treats a line wider than
	// the column: the raw table source scrolls across instead of wrapping.
	slotOverflow SlotOverflow
	// pictureEntered tells a picture block's view that shows its own Markdown
	// on the first line of the slot, with the picture scaled below it.
	pictureEntered bool
	// block is an object drawn below the text, or alone: a formula, an
	// image of HTML; bx and by place it.
	block  *object
	bx, by float32
	// label is a code block's language, drawn in its corner.
	// reveal tells a block showing its source because the caret is in
	// it: a rule, a formula, a fence's info string.
	reveal bool
	// drop is the display range of the settled link drop's placeholder when
	// the line holds one: the room it keeps, painted behind the text.
	drop [2]int
	// natural is the width of a table cell's text on one line.
	natural float32
	// font is the text's, which the caret is as tall as.
	font textlayout.Font
	// diagramModel is the neutral Mermaid layout drawn instead of its code;
	// diagX is how far it is scrolled sideways when wider than the column.
	diagramModel  *diagrams.Model
	diagX         float32
	diagIndicator scrollbar.Indicator
	diagBarShown  bool
	used          uint64
}

// hasImageAsset reports whether keeping this layout alive also keeps decoded
// pixels alive. Image assets have their own bounded process-wide cache, so an
// offscreen leaf should not retain another copy through the editor's view LRU.
func (v *leafView) hasImageAsset() bool {
	if v == nil {
		return false
	}
	if v.block != nil && v.block.asset != nil {
		return true
	}
	for _, piece := range v.disp.pieces {
		if piece.obj != nil && piece.obj.asset != nil {
			return true
		}
	}
	return false
}

// viewKey is what a leaf's view is made of: views of the same key are the
// same, and the editor keeps them across frames.
type viewKey struct {
	typedBreaks         string
	kind                leafKind
	level               int
	flags               uint16
	width               float32
	reveal              int
	headingMarkerReveal bool
	mathRange           [2]int
	selection           [2]int
	sourceReveal        uint64
	blockRev            uint64
	compose             string
	composeAt           int
	text                string
	look                lookKey
	assets              uint64
	linkRev             uint64
	linkContext         string
	hoverLink           Range
	linkGlow            uint64
	align               syntax.IncrementalAlign
	// linkDrop is the settled drop's label laid out in this leaf, if any.
	linkDrop inlineDrop
}

// viewParams is what a view depends on besides the leaf's text. A leaf
// keeps its view while these stay equal and its content does not change
// (see sameLeaf), which is what makes laying out an edited document cost
// nothing for the leaves the edit did not touch.
type viewParams struct {
	typedBreaks         string
	kind                leafKind
	level               int
	flags               uint16
	width               float32
	reveal              int
	headingMarkerReveal bool
	mathRange           [2]int
	selection           [2]int
	sourceReveal        uint64
	blockRev            uint64
	compose             string
	composeAt           int
	look                lookKey
	assets              uint64
	linkRev             uint64
	linkContext         string
	hoverLink           Range
	linkGlow            uint64
	align               syntax.IncrementalAlign
	linkDrop            inlineDrop
}

func (k *viewKey) params() viewParams {
	return viewParams{
		typedBreaks: k.typedBreaks,
		kind:        k.kind, level: k.level, flags: k.flags, width: k.width,
		reveal: k.reveal, headingMarkerReveal: k.headingMarkerReveal, mathRange: k.mathRange, selection: k.selection, sourceReveal: k.sourceReveal, blockRev: k.blockRev, compose: k.compose, composeAt: k.composeAt,
		look: k.look, assets: k.assets, linkRev: k.linkRev, linkContext: k.linkContext, hoverLink: k.hoverLink,
		linkGlow: k.linkGlow, align: k.align,
		linkDrop: k.linkDrop,
	}
}

const (
	fPending uint16 = 1 << iota
	fSetext
	fHeader
	fFront
	fQuote
	fNatural
	// fSource is a block showing its source: its view is not the view it
	// draws, so it is not the view to keep across frames.
	fSource
	fFolded
	// fPictureEntered is a picture block whose own Markdown is open on the
	// first line of its slot: a different view of the same text.
	fPictureEntered
)

// leafFlags returns the flags of a leaf's view key, the editor's own above
// the leaf's.
func (e *Editor) leafFlags(l *leaf, header bool) uint16 {
	f := leafFlags(l, header)
	if e.sourceOK && e.sourceAt == l.lineStart {
		f |= fSource
	}
	if e.pictureEntered(l) {
		f |= fPictureEntered
	}
	if e.isFoldedHeading(l) {
		f |= fFolded
	}
	return f
}

// leafFlags returns the flags of a leaf's key.
func leafFlags(l *leaf, header bool) uint16 {
	var f uint16
	if l.pending {
		f |= fPending
	}
	if l.setext {
		f |= fSetext
	}
	if header {
		f |= fHeader
	}
	if l.frontMatter {
		f |= fFront
	}
	for _, c := range l.conts {
		if c.kind == cQuote {
			f |= fQuote
			break
		}
	}
	return f
}

// revealAt returns the caret's offset relative to the leaf's first line
// when it shows the syntax of the leaf, or -1.
func (e *Editor) revealAt(l *leaf) int {
	return e.revealFor(l, e.revealCaret())
}

// view returns the leaf's view at width, as it shows with the caret where
// it is. The view is kept on the leaf: the leaf the next layout sees with
// the same content and parameters keeps it (see sameLeaf).
func (e *Editor) view(l *leaf, width float32, header bool, align syntax.IncrementalAlign) *leafView {
	reveal := e.revealAt(l)
	if _, end, ok := e.calloutHeader(l); ok && e.Caret() >= l.lineStart && e.Caret() <= end {
		reveal = e.Caret() - l.lineStart
	}
	return e.viewAt(l, width, header, align, reveal, true)
}

// viewWith returns the leaf's view at width as it shows with the caret at
// reveal (relative to the leaf's first line; -1 for elsewhere), from the
// cache when it has it. It does not keep the view on the leaf: it may be a
// view for a caret the leaf does not have (see unitView).
func (e *Editor) viewWith(l *leaf, width float32, header bool, align syntax.IncrementalAlign, reveal int) *leafView {
	return e.viewAt(l, width, header, align, reveal, false)
}

// viewAt returns the leaf's view, and keeps it on the leaf when settle is
// set.
func (e *Editor) viewAt(l *leaf, width float32, header bool, align syntax.IncrementalAlign, reveal int, settle bool) *leafView {
	hoverLink := Range{}
	if e.hoverLink.End > e.hoverLink.Start && e.hoverLink.Start < l.end && e.hoverLink.End > l.lineStart {
		hoverLink = e.hoverLink
	}
	k := viewKey{
		typedBreaks:         e.TypedBreakCacheKey(l.lineStart, l.end),
		kind:                l.kind,
		level:               l.level,
		flags:               e.leafFlags(l, header),
		width:               width,
		reveal:              reveal,
		headingMarkerReveal: e.opts.HeadingMarkerReveal,
		look:                e.lk.key(),
		blockRev: func() uint64 {
			if e.block != nil {
				return e.block.revision
			}
			return 0
		}(),
		assets:      e.assetGen.Load(),
		linkRev:     e.opts.LinkRevision,
		linkContext: e.opts.LinkContext,
		hoverLink:   hoverLink,
		linkGlow:    e.linkGlowKey(l),
		align:       align,
		linkDrop:    e.dropInline().forLeaf(l),
	}
	at := -1
	if reveal >= 0 {
		at = reveal + l.lineStart
	}
	if start, end, ok := e.inlineMathRange(l, at); ok {
		k.mathRange = [2]int{start - l.lineStart, end - l.lineStart}
	}
	if a, z := e.textSelectionForUnit(l); a != z && a < l.end && z > l.lineStart {
		k.selection = [2]int{max(a, l.lineStart) - l.lineStart, min(z, l.end) - l.lineStart}
	}
	k.sourceReveal = e.sourceRevealFingerprint(l.lineStart, blockEnd(e.Source(), l))
	// Leaves can meet at the caret: a heading and the empty paragraph Enter
	// opens after it end and start at the same offset. Only the unit the
	// caret is in shows the composition, just as only it shows the caret.
	withCompose := e.compositionText() != "" && at == e.Caret() && e.unitAt(e.Caret()) == l
	if withCompose {
		k.compose, k.composeAt = e.compositionText(), e.Caret()-l.lineStart
	}
	p := k.params()
	// The leaf's own view is the one it had the last time it was laid out:
	// a leaf the edit did not change keeps it, and its text is not hashed
	// again for the cache below.
	if settle && l.view != nil && l.view.params == p {
		l.view.used = e.frame
		return l.view
	}
	k.text = viewText(e.Source(), l)
	if v, ok := e.views[k]; ok {
		v.used = e.frame
		v.params = p
		if settle {
			l.view = v
		}
		return v
	}
	var v *leafView
	switch l.kind {
	case kCode:
		v = e.codeView(l, width, at, withCompose)
	case kMath:
		v = e.mathView(l, width, at, withCompose)
	case kHTML:
		v = e.htmlView(l, width, at, withCompose)
	case kRaw:
		if _, _, ok := e.calloutHeader(l); ok {
			v = e.textView(l, width, at, withCompose, header, align)
		} else {
			v = e.linesView(l, width, at, withCompose, false)
		}
	case kRule:
		v = e.ruleView(l, width, at, withCompose)
	default:
		v = e.textView(l, width, at, withCompose, header, align)
	}
	v.used = e.frame
	v.params = p
	if settle {
		l.view = v
	}
	if !v.hasImageAsset() {
		e.views[k] = v
	}
	return v
}

// newBuilder returns a builder of the display of leaf l, with the caret
// at at (-1 for elsewhere), and the composition there when withCompose.
func (e *Editor) newBuilder(l *leaf, at int, withCompose bool, size, width float32) *builder {
	b := &builder{e: e, src: e.Source(), base: l.lineStart, reveal: at, fontSize: size, width: width, hardBreakAt: -1}
	if _, end, ok := e.calloutHeader(l); ok {
		b.hardBreakAt = end
	}
	if withCompose {
		b.compose, b.composeAt = e.compositionText(), e.Caret()
	}
	return b
}

// textFont returns the font of a text leaf.
func (e *Editor) textFont(l *leaf) textlayout.Font {
	f := textlayout.Font{Family: e.lk.font, Size: e.lk.size, LineHeight: e.lk.lh}
	if l.kind == kHeading && !l.pending {
		f.Size = e.lk.headingSize(l.level)
		f.Weight = e.lk.lookHeadingWeight(l.level)
		f.LineHeight = render.HeadingLineHeight(l.level)
	}
	return f
}

// textView lays out a paragraph, a heading, a table cell or the phantom.
func (e *Editor) textView(l *leaf, width float32, at int, withCompose, header bool, align syntax.IncrementalAlign) *leafView {
	if e.pictureEntered(l) {
		// The block is its own Markdown on the first line of the slot, and
		// the picture below it: not the paragraph it draws as.
		return e.pictureEnteredView(l, width, at, withCompose)
	}
	f := e.textFont(l)
	b := e.newBuilder(l, at, withCompose, f.Size, width)
	b.drop = e.dropInline().forLeaf(l)
	b.quoteDepth = quoteDepth(l)
	b.quotePrefixMode = e.quotePrefixOpenAt(l, at-l.lineStart)
	containerPrefixVisible := false
	if s, end, ok := containerPrefixRange(l); ok {
		containerPrefixVisible = b.containerPrefixRevealed(s, end, l.end)
	}
	var quoteFirst Range
	quoteFirstVisible := false
	for _, r := range quoteSourcePrefixes(e, l) {
		if r.Start == l.lineStart {
			quoteFirst = r
			quoteFirstVisible = b.quotePrefixRevealed(r.Start, r.End)
			break
		}
	}
	if b.quotePrefixMode {
		b.prefixIndent = e.quotePrefixShift(l)
	}
	st := istyle{}
	if l.kind == kHeading && !l.pending {
		st.heading = true
		st.weight = e.lk.lookHeadingWeight(l.level)
	}
	if header {
		st.bold = true
	}
	for _, c := range l.conts {
		if c.kind == cQuote {
			b.preserveSoftBreaks = true
		}
		if c.kind == cQuote && !isCalloutContainer(c) {
			st.muted = true
		}
	}
	if task, ok := l.innerItem(); ok && task.task == syntax.IncrementalChecked && l.opensItem() {
		st.muted, st.strike = true, true
	}
	switch {
	case l.pending || l.isLine() || l.id < 0:
		if l.isLine() && b.quotePrefixMode && quoteFirst.End > quoteFirst.Start {
			if b.quotePrefixRevealed(quoteFirst.Start, quoteFirst.End) {
				b.marker(quoteFirst.Start, quoteFirst.End, st)
			} else {
				b.prefixSpacer(l.start, b.prefixIndent)
			}
			b.finish(l.end)
		} else {
			b.textRun(l.start, l.end, st)
			b.finish(l.end)
		}
	default:
		ins := e.viewInlines(l)
		b.alone = aloneImage(ins, e.Source())
		b.starts, b.cell = e.lineStarts(l.id), l.table != nil
		// A heading's `#`s are chrome, hidden like every other block marker —
		// but the caret in its source prefix shows them, so the level can be
		// edited in place. In the optional boundary mode, the first heading
		// character itself stays rendered as a heading; moving left onto the
		// separating space reveals the prefix and exposes its source positions.
		revealHeading := at >= l.lineStart && at <= l.end
		if e.opts.HeadingMarkerReveal {
			emptyHeading := !l.pending && strings.TrimSpace(e.Source()[l.start:l.end]) == ""
			revealHeading = emptyHeading || at >= l.lineStart && at < l.start
		}
		if l.kind == kHeading && !l.pending && (revealHeading || sourceRangeTargeted(e, l.lineStart, l.end, false)) {
			b.marker(l.lineStart, l.start, st)
		}
		prefixVisible := false
		if s, end, ok := containerPrefixRange(l); ok && e.tableOf(l) == nil {
			prefixVisible = containerPrefixVisible
			if prefixVisible {
				b.marker(s, end, st)
			}
		}
		if !prefixVisible && quoteFirst.End > quoteFirst.Start && quoteFirstVisible {
			b.marker(quoteFirst.Start, quoteFirst.End, st)
			prefixVisible = true
		}
		if b.quotePrefixMode && !prefixVisible {
			if _, _, calloutHeader := e.calloutHeader(l); !calloutHeader {
				b.prefixSpacer(l.start, b.prefixIndent)
			}
		}
		inlineStart := l.start
		// CommonMark parsers omit leading indentation from a paragraph's inline
		// range. Keep that source prefix in the display at all times so source
		// whitespace stays visible and retains its own caret stops.
		if l.kind == kPara {
			if prefixStart, _, ok := paragraph.SourcePrefix(e.Source(), l.lineStart, l.start); ok {
				inlineStart = prefixStart
			}
		}
		b.inlines(ins, inlineStart, l.end, st)
		if l.kind == kHeading && e.isFoldedHeading(l) {
			b.deco(l.end, " …", ui.Span{Style: style.Of(style.TextColor(e.lk.muted), style.FontSize(f.Size*0.9))}, nil)
		}
	}
	if start, end, ok := e.inlineMathRange(l, at); ok {
		// Parsed formulas already have the correct inherited inline style.
		parsed := false
		if l.id >= 0 {
			for _, in := range e.p.Parser().Inlines(l.id) {
				if in.Kind == syntax.IncrementalMath && in.Start == start && in.End == end {
					parsed = true
					break
				}
			}
		}
		if !parsed {
			b.rawRange(start, end, st)
		}
	}
	e.projectCalloutHeader(b, l, at)
	v := &leafView{}
	shape := ui.TextShape{Width: width}
	switch align {
	case syntax.IncrementalAlignCenter:
		shape.Align = style.Center
	case syntax.IncrementalAlignRight:
		shape.Align = style.End
	}
	if b.alone {
		shape.Align = style.Start
		// The display is built from b.pieces; v.disp is only filled in by
		// finishLeafView below. Reading b.pieces here keeps a standalone
		// image's centered alignment from being lost before shaping.
		for i := range b.pieces {
			if pc := &b.pieces[i]; pc.obj != nil && pc.obj.block {
				if pc.obj.alignCenter {
					shape.Align = style.Center
				}
				break
			}
		}
	}
	smart := e.lk.smart && l.kind == kPara && l.table == nil && !b.alone && !e.isComposing()
	var cache *textlayout.Cache
	if smart {
		cache = &e.typographyCache
	}
	finishLeafView(b, v, f, shape, -1, l.start, 0, width == 0, cache)
	return v
}

// finishLeafView turns the builder's source-mapped display into a shaped leaf
// view. A negative finishEnd leaves composition timing to the caller. Callers
// keep their source projection, shaping policy and block padding; this owns
// only common finalization and size writeback.
func finishLeafView(b *builder, v *leafView, font textlayout.Font, shape ui.TextShape, finishEnd, ensureAt int, heightExtra float32, naturalWidth bool, cache *textlayout.Cache) {
	if finishEnd >= 0 {
		b.finish(finishEnd)
	}
	if ensureAt >= 0 {
		b.ensure(ensureAt)
	}
	v.disp = b.display()
	if b.dropped {
		v.drop = dropRange(v.disp.pieces, b.drop)
	}
	v.layout, v.empty = shapeDisplay(&v.disp, font, shape, cache)
	v.font = font
	_, v.h = v.layout.Size()
	v.h += heightExtra
	if naturalWidth {
		v.natural, _ = v.layout.Size()
	}
}

// dropRange returns the display range the settled placeholder occupies in
// pieces, which is the room its paint marks.
func dropRange(pieces []piece, drop inlineDrop) [2]int {
	for _, p := range pieces {
		if p.kind == pDeco && p.s0 == drop.at && p.s1 == drop.at && p.text == drop.text {
			return [2]int{p.d0, p.d1}
		}
	}
	return [2]int{}
}

// shapeDisplay lays out a display, or a space for an empty one.
func shapeDisplay(d *display, f textlayout.Font, shape ui.TextShape, cache ...*textlayout.Cache) (*textlayout.Layout, bool) {
	if d.text == "" {
		return textlayout.Shape([]ui.Span{{Text: " "}}, f, shape, false), true
	}
	spans := make([]ui.Span, 0, len(d.pieces))
	for _, p := range d.pieces {
		if p.text == "" {
			continue
		}
		sp := p.span
		sp.Text = p.text
		spans = append(spans, sp)
	}
	if len(cache) > 0 && cache[0] != nil {
		return cache[0].Shape(spans, f, shape), false
	}
	return textlayout.Shape(spans, f, shape, false), false
}

// lineStarts returns the offsets of the lines of block id's text, when it
// has more than one.
func (e *Editor) lineStarts(id int) []int {
	n := e.p.Parser().LineCount(id)
	if n < 2 {
		return nil
	}
	out := make([]int, n)
	for k := range out {
		_, out[k] = e.p.Parser().Line(id, k)
	}
	return out
}

// aloneImage reports whether a paragraph's inlines are one image and
// nothing else but spaces.
func aloneImage(ins []syntax.IncrementalInline, src string) bool {
	img := false
	for i := 0; i < len(ins); i = max(ins[i].Next, i+1) {
		switch ins[i].Kind {
		case syntax.IncrementalImage:
			if img {
				return false
			}
			img = true
		case syntax.IncrementalText:
			if strings.TrimSpace(src[ins[i].Start:ins[i].End]) != "" {
				return false
			}
		default:
			return false
		}
	}
	return img
}

// codeFont returns the font of code.
func (e *Editor) codeFont() textlayout.Font {
	return textlayout.Font{Family: e.lk.mono, Size: e.lk.size * 0.875, Weight: e.lk.monoWeight, LineHeight: 1.6}
}

// isMermaid reports whether l is a fenced block of Mermaid.
func isMermaid(l *leaf) bool {
	return l.kind == kCode && l.fenced && strings.EqualFold(l.language(), "mermaid")
}

// codeView lays out a block of code: its lines, highlighted, in a panel,
// with its fence's info string above them while the caret is there.
func (e *Editor) codeView(l *leaf, width float32, at int, withCompose bool) *leafView {
	codeLines := l.codeLines()
	codeStart, codeEnd := 0, 0
	var codeWindow render.CodeWindowResult
	if len(codeLines) > 0 {
		codeStart = codeLines[0].off
		last := codeLines[len(codeLines)-1]
		codeEnd = last.off + len(last.text)
		codeWindow = render.CodeWindow(codeStart, codeEnd, at, render.CodeBlockBudgetBytes)
	}
	compactCode := codeWindow.Compact()
	f := e.codeFont()
	padX, padY := e.lk.size*codePadX, e.lk.size*codePadY
	inner := max(width-2*padX, 40)
	b := e.newBuilder(l, at, withCompose, f.Size, inner)
	caretIn := at >= 0
	if l.whole {
		padX, padY = 0, 0
		inner = max(width, 40)
		b.width = inner
	}
	v := &leafView{panel: !l.whole, tx: padX, ty: padY}
	plain := ui.Span{Style: style.TextColor(e.lk.text)}
	// The block's source shows: its control was used on it, or the caret is
	// on its fence's info string. Then the fence closes the block on screen
	// as it does in the file — a source that stops at the last line of code
	// is half a fence.
	open := e.codeFenceSourceShown(l)
	infoLine := l.fenced && caretIn && b.reveal >= l.infoStartOffset() && b.reveal <= l.infoEndOffset()
	fenceShown := open || infoLine
	var mermaidModel *diagrams.Model
	if !open && !caretIn && isMermaid(l) && !compactCode {
		if model, ok := diagrams.ParseModel(e.codeText(l), e.sketchOptions()); ok {
			mermaidModel = &model
		}
	}
	if fenceShown {
		mark := ui.Span{Style: style.TextColor(e.lk.marker)}
		fence := strings.TrimLeft(e.Source()[l.lineStart:l.fenceEndOffset()], " \t>")
		b.deco(l.infoStartOffset(), fence, mark, nil)
		b.spanRun(l.infoStartOffset(), l.infoEndOffset(), ui.Span{Style: style.TextColor(e.lk.muted)})
		if len(codeLines) > 0 {
			b.spanAtom(l.infoEndOffset(), codeLines[0].off, "\n", plain)
		}
		// Only the caret on the fence itself is the block's editing state;
		// a block opened by its control keeps its tag and its diagram
		// control.
		v.reveal = infoLine
	}
	lang := editor.LanguageNamed(l.language())
	var state uint64
	var toks []editor.Token
	previousEnd, previousLine, wroteCode := codeStart, -1, false
	for k, ln := range codeLines {
		lineEnd := ln.off + len(ln.text)
		if compactCode && !render.CodeLineInRanges(render.CodeLine{
			Start: ln.off, End: lineEnd, ByteLength: len(ln.text),
		}, codeWindow) {
			continue
		}
		if !wroteCode {
			if ln.off > codeStart {
				b.spanAtom(codeStart, ln.off, render.CodeOmittedLabel(ln.off-codeStart), ui.Span{Style: style.TextColor(e.lk.muted)})
			}
		} else if k == previousLine+1 {
			b.spanAtom(previousEnd, ln.off, "\n", plain)
		} else if ln.off > previousEnd {
			b.spanAtom(previousEnd, ln.off, render.CodeOmittedLabel(ln.off-previousEnd), ui.Span{Style: style.TextColor(e.lk.muted)})
		}
		wroteCode = true
		previousEnd, previousLine = lineEnd, k
		if len(ln.text) > render.CodeLineBudgetBytes {
			appendCodeLineWindow(b, ln, at, plain, ui.Span{Style: style.TextColor(e.lk.muted)})
			continue
		}
		if strings.EqualFold(strings.TrimSpace(l.language()), "mermaid") && (open || caretIn || mermaidModel == nil) {
			renderSourceTokens(b, ln.off, ln.text, syntax.HighlightMermaidLine(ln.text), plain)
			continue
		}
		if lang == nil || lang.Tokenizer == nil {
			b.codeRun(ln.off, ln.off+len(ln.text), plain)
			continue
		}
		toks, state = lang.Tokenizer.Tokenize(ln.text, state, toks[:0])
		at := 0
		for _, tk := range toks {
			end := min(tk.End, len(ln.text))
			if end <= at {
				continue
			}
			sp := plain
			if c := e.lk.code.TokenColor(tk.Kind); c.A != 0 {
				sp = spanWith(sp, style.TextColor(c))
			}
			ts := e.lk.code.Tokens[tk.Kind]
			sp = spanWith(sp, style.Italic(ts.Italic))
			if ts.Bold {
				sp = spanWith(sp, style.FontWeight(700))
			}
			b.codeRun(ln.off+at, ln.off+end, sp)
			at = end
		}
		b.codeRun(ln.off+at, ln.off+len(ln.text), plain)
	}
	if compactCode && wroteCode && previousEnd < codeEnd {
		b.spanAtom(previousEnd, codeEnd, render.CodeOmittedLabel(codeEnd-previousEnd), ui.Span{Style: style.TextColor(e.lk.muted)})
	}
	if fenceShown && l.fenced {
		// The closing fence is part of the source while the block is open.
		// Keep its real source range so the caret and selections can occupy
		// this row just as they can occupy the opening fence's info line.
		if at := lineEndAt(e.Source(), l.end) + 1; at <= len(e.Source()) {
			if end := blockEnd(e.Source(), l); end > at {
				b.spanAtom(l.end, at, "\n", plain)
				closeEnd := end
				if closeEnd > at && e.Source()[closeEnd-1] == '\r' {
					closeEnd--
				}
				if closeEnd > at {
					b.add(piece{kind: pText, s0: at - b.base, s1: closeEnd - b.base,
						text: e.Source()[at:closeEnd], span: ui.Span{Style: style.TextColor(e.lk.marker)}})
				}
			}
		}
	}
	finishLeafView(b, v, f, ui.TextShape{}, l.end, l.start, 2*padY, false, nil)
	if mermaidModel != nil {
		v.diagramModel = mermaidModel
		v.h = mermaidModel.Height(width) + 2*padY
	}
	return v
}

// appendCodeLineWindow keeps opaque, unbroken code payloads editable without
// asking CoreText to allocate per-glyph layout state for the entire source.
// The caret gets a window around its source offset; otherwise the display
// keeps both ends and marks the omitted range as one source atom.
func appendCodeLineWindow(b *builder, ln line, caret int, text, muted ui.Span) {
	sourceLen := len(ln.text)
	window := min(sourceLen, render.CodeLineBudgetBytes)
	if caret < ln.off || caret > ln.off+sourceLen {
		prefixEnd := window / 2
		suffixStart := sourceLen - (window - prefixEnd)
		for !utf8.RuneStart(ln.text[prefixEnd]) {
			prefixEnd--
		}
		for suffixStart < sourceLen && !utf8.RuneStart(ln.text[suffixStart]) {
			suffixStart++
		}
		b.codeRun(ln.off, ln.off+prefixEnd, text)
		if suffixStart > prefixEnd {
			b.spanAtom(ln.off+prefixEnd, ln.off+suffixStart,
				" "+render.CodeOmittedLabel(suffixStart-prefixEnd)+" ", muted)
		}
		b.codeRun(ln.off+suffixStart, ln.off+sourceLen, text)
		return
	}
	center := caret - ln.off
	start := max(0, center-window/2)
	end := min(sourceLen, start+window)
	start = max(0, end-window)
	for start > 0 && !utf8.RuneStart(ln.text[start]) {
		start--
	}
	for end < sourceLen && !utf8.RuneStart(ln.text[end]) {
		end++
	}
	if start > 0 {
		b.spanAtom(ln.off, ln.off+start, "…", muted)
	}
	b.codeRun(ln.off+start, ln.off+end, text)
	if end < sourceLen {
		label := " " + render.CodeOmittedLabel(sourceLen-end-start) + " "
		b.spanAtom(ln.off+end, ln.off+sourceLen, label, muted)
	}
}

// codeText returns the text of a code or math leaf's lines.
func (e *Editor) codeText(l *leaf) string {
	var sb strings.Builder
	for k, ln := range l.codeLines() {
		if k > 0 {
			sb.WriteByte('\n')
		}
		sb.WriteString(ln.text)
	}
	return sb.String()
}

// mathView lays out a block of math: typeset, or its TeX above the
// typeset formula while the caret is in it.
func (e *Editor) mathView(l *leaf, width float32, at int, withCompose bool) *leafView {
	caretIn := at >= 0
	// The block's own source action opens the TeX, as a code fence's opens its
	// fence: CapSourceView is the fact, sourceOpen is the state.
	sourceTargeted := e.sourceOpen(l) || sourceRangeTargeted(e, l.lineStart, blockEnd(e.Source(), l), false)
	tex := e.codeText(l)
	obj := e.mathBlockObject(tex, 0)
	if sourceTargeted && !caretIn {
		return e.markdownBlockSourceView(l, width)
	}
	if !caretIn && !sourceTargeted {
		v := &leafView{block: obj}
		if obj == nil {
			// Nothing to typeset, or TeX the typesetter cannot read: its
			// source shows, in the panel of code.
			return e.linesView(l, width, -1, false, true)
		}
		pad := e.lk.size * 0.5
		v.bx, v.by = max((width-obj.w)/2, 0), pad
		v.h = obj.h + 2*pad
		return v
	}
	v := e.linesView(l, width, at, withCompose, true)
	v.reveal = true
	if obj != nil {
		gap := e.lk.size * 0.6
		v.block = obj
		v.bx, v.by = max((width-obj.w)/2, 0), v.h+gap
		v.h += obj.h + 2*gap
	}
	return v
}

func (e *Editor) markdownBlockSourceView(l *leaf, width float32) *leafView {
	f := e.codeFont()
	b := e.newBuilder(l, -1, false, f.Size, width)
	end := blockEnd(e.Source(), l)
	b.spanRun(l.lineStart, end, ui.Span{Style: style.TextColor(e.lk.text)})
	v := &leafView{panel: true, tx: e.lk.size * codePadX, ty: e.lk.size * codePadY, reveal: true}
	inner := max(width-2*v.tx, 40)
	finishLeafView(b, v, f, ui.TextShape{Width: inner}, end, -1, 2*v.ty, false, nil)
	return v
}

// htmlView lays out a block of HTML: its source, or the image of a block
// of just an image while the caret is elsewhere.
func (e *Editor) htmlView(l *leaf, width float32, at int, withCompose bool) *leafView {
	html := e.codeText(l)
	obj := e.htmlImageObject(html, width)
	sourceTargeted := sourceRangeTargeted(e, l.lineStart, blockEnd(e.Source(), l), false)
	if obj != nil {
		obj.imageSource = media.ImageSource{From: l.start, To: l.end, Syntax: media.ImageSyntaxHTML}
		obj.width = obj.w
		e.applyImagePreview(obj, l.start, l.end)
		if at < 0 && !sourceTargeted {
			return &leafView{block: obj, bx: (width - obj.w) / 2, h: obj.h}
		}
		if at < 0 {
			return e.linesView(l, width, at, withCompose, false)
		}
		v := e.linesView(l, width, at, withCompose, false)
		gap := e.lk.size * 0.5
		v.block, v.bx, v.by = obj, (width-obj.w)/2, v.h+gap
		v.h += obj.h + gap
		return v
	}
	if at < 0 && !sourceTargeted {
		if v := e.htmlTextView(l, width); v != nil {
			return v
		}
		// A block that reads as nothing, as a closing tag on a line of its
		// own does, draws nothing while the caret is elsewhere. Its source
		// shows as soon as the caret enters it, through linesView below.
		return &leafView{}
	}
	return e.linesView(l, width, at, withCompose, false)
}

// htmlTextView lays a block of HTML out as the HTML reads, or returns nil
// when it holds nothing to draw, as a closing tag alone does.
func (e *Editor) htmlTextView(l *leaf, width float32) *leafView {
	f := e.textFont(l)
	b := e.newBuilder(l, -1, false, f.Size, width)
	htmlBlockDisplay(b, l)
	if b.text.Len() == 0 {
		return nil
	}
	v := &leafView{}
	finishLeafView(b, v, f, ui.TextShape{Width: width}, l.end, l.start, 0, false, nil)
	return v
}

// linesView lays out a leaf's lines as they are, in the code font: in a
// panel, or muted.
func (e *Editor) linesView(l *leaf, width float32, at int, withCompose, panel bool) *leafView {
	f := e.codeFont()
	inner := width
	v := &leafView{panel: panel}
	if panel {
		v.tx, v.ty = e.lk.size*codePadX, e.lk.size*codePadY
		inner = max(width-2*v.tx, 40)
	}
	b := e.newBuilder(l, at, withCompose, f.Size, inner)
	sp := ui.Span{Style: style.TextColor(e.lk.muted)}
	if panel {
		sp = spanWith(sp, style.TextColor(e.lk.text))
	}
	for k, ln := range l.codeLines() {
		if k > 0 {
			prev := l.codeLines()[k-1]
			b.spanAtom(prev.off+len(prev.text), ln.off, "\n", sp)
		}
		if l.kind == kMath {
			renderSourceTokens(b, ln.off, ln.text, syntax.HighlightTeXSource(ln.text), sp)
		} else {
			b.codeRun(ln.off, ln.off+len(ln.text), sp)
		}
	}
	// A slot that scrolls across lays its lines out unwrapped: one source line
	// is one line, and the width it needs is the width it takes.
	shape := ui.TextShape{Width: inner}
	if !panel && e.slotOverflow(l) == SlotScrollX {
		shape = ui.TextShape{}
		v.slotOverflow = SlotScrollX
	}
	finishLeafView(b, v, f, shape, l.end, l.start, 2*v.ty, false, nil)
	return v
}

// ruleView lays out a thematic break: a line, or its source while the
// caret is at it.
func (e *Editor) ruleView(l *leaf, width float32, at int, withCompose bool) *leafView {
	if at < 0 && !sourceRangeTargeted(e, l.lineStart, blockEnd(e.Source(), l), false) {
		return &leafView{h: e.lk.size * 1.2}
	}
	f := textlayout.Font{Family: e.lk.font, Size: e.lk.size, LineHeight: e.lk.lh}
	b := e.newBuilder(l, at, withCompose, f.Size, width)
	b.spanRun(l.start, l.end, ui.Span{Style: style.TextColor(e.lk.marker)})
	v := &leafView{reveal: true}
	finishLeafView(b, v, f, ui.TextShape{Width: width}, l.end, l.start, 0, false, nil)
	return v
}

// ---------------------------------------------------------------------------
// The document

// indentOf returns how far the containers of a leaf move it in.
func (e *Editor) indentOf(conts []cont) float32 {
	x := float32(0)
	for _, c := range conts {
		kind := layout.ListContainer
		switch c.kind {
		case cQuote:
			kind = layout.QuoteContainer
		case cFootnote:
			x += e.footnoteIndent(c)
			continue
		}
		x += layout.ContainerIndent(kind, e.lk.size, 0, isCalloutContainer(c))
	}
	return x
}

func (e *Editor) footnoteIndent(c cont) float32 {
	sp := ui.Span{Text: c.label + ": ", Style: style.Of(style.FontSize(e.lk.size), style.TextColor(e.lk.accent))}
	l := ui.ShapeRichTextWith([]ui.Span{sp}, style.Of(style.Font(e.lk.font), style.FontSize(e.lk.size)), ui.TextShape{})
	w := l.Width
	return layout.ContainerIndent(layout.FootnoteContainer, e.lk.size, w, false)
}

func sameContainerPath(a, b []cont) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].kind != b[i].kind || a[i].id != b[i].id {
			return false
		}
	}
	return true
}

// margins returns the room above and below a leaf.
func (e *Editor) margins(l *leaf) (top, bottom float32) {
	s := e.lk.size
	callout := false
	for _, i := range l.firstOf {
		if i < len(l.conts) && isCalloutContainer(l.conts[i]) {
			callout = true
			break
		}
	}
	kind := layout.ParagraphBlock
	switch l.kind {
	case kHeading:
		kind = layout.HeadingBlock
	case kCode:
		kind = layout.CodeBlock
	case kMath:
		kind = layout.MathBlock
	case kTable:
		kind = layout.TableBlock
	case kHTML:
		kind = layout.HTMLBlock
	case kRule:
		kind = layout.RuleBlock
	case kRaw:
		kind = layout.RawBlock
	case kBlank:
		kind = layout.BlankBlock
	case kPhantom:
		kind = layout.PhantomBlock
	}
	headingTop := float32(0)
	if l.kind == kHeading && !l.pending {
		headingTop = render.HeadingTopMargin(l.level, s)
	}
	top, bottom = layout.BlockMargins(kind, s, headingTop, l.pending, callout)
	switch kind {
	case layout.TableBlock, layout.CodeBlock, layout.MathBlock:
		// A panel's edge is a line, not a line of text: it has none of the
		// leading a text block carries above its glyphs, so it needs more air
		// when a blank line is the only thing separating it from its heading.
		top = max(top, s*panelTopEm)
	}
	return top, bottom
}

// tightAfter reports whether a leaf follows the one before it closely: an
// item of a tight list, or the content of an item after its first leaf.
func tightAfter(prev, l *leaf) bool {
	if prev == nil || prev.isLine() {
		// A blank line is not an item of a list, whatever item it sits in.
		return false
	}
	if it, ok := l.innerItem(); ok && it.tight {
		if _, pin := prev.innerItem(); pin {
			return true
		}
	}
	return false
}

// layoutDoc lays the leaves out one below the other, in the content
// column of the element, from x to x+width. When virtual is set it shapes
// only the leaves near the viewport and the one the caret is in, giving
// the rest an estimated height: the text of a large document is not
// shaped off screen, where nobody reads it.
func (e *Editor) layoutDoc(x, width float32, virtual bool) {
	e.virtualIndex.Reset()
	// Only the real caret starts a session. Speculative navigation views
	// must be pure projections and must not replace the editing interval.
	e.activeInlineMath()
	if virtual && (width != e.estW || e.lk.size != e.estSize || e.lk.lh != e.estLH) {
		// The heights below were estimated for another width or text size,
		// where the text wrapped another way: measure them again.
		for _, l := range e.leaves {
			l.h = 0
		}
	}
	e.estW, e.estSize, e.estLH = width, e.lk.size, e.lk.lh
	lk, assets := e.lk.key(), e.assetGen.Load()
	// The rail's ticks are the headings of this parse, in order: a heading
	// still being typed is no heading yet, and has no tick until it is.
	rebuildRail := !e.railStamp.is(e.Session.Revision())
	if rebuildRail {
		e.railLeaves = e.railLeaves[:0]
	}
	if !e.visibleIndex.matches(e.Session.Revision(), e.foldRevision) {
		e.visibleLeaves = e.visibleLeaves[:0]
		// This index contains at most one pointer per source leaf. Reserve its
		// final size once so a large document does not repeatedly copy the
		// growing pointer array while building the first layout.
		if cap(e.visibleLeaves) < len(e.leaves) {
			e.visibleLeaves = make([]*leaf, 0, len(e.leaves))
		}
		for _, l := range e.leaves {
			if e.foldHidden(l) {
				l.y = -1e6
				continue
			}
			e.visibleLeaves = append(e.visibleLeaves, l)
		}
		e.visibleIndex.set(e.Session.Revision(), e.foldRevision)
	}
	y := e.padTop
	var prev *leaf
	var previousBlock *leaf
	previousBlockEnd := float32(0)
	prevBottom := float32(0)
	s := e.lk.size
	// The page's first block, when it is a heading, is the note's title.
	// The page inset places it, so its own top margin is dropped, and the
	// page rhythm spaces what follows instead of a section margin.
	blockSeen, titleBlankUsed, afterTitle := false, false, false
	for _, l := range e.visibleLeaves {
		if rebuildRail && l.kind == kHeading && !l.pending {
			e.railLeaves = append(e.railLeaves, l)
		}
		isTitle := !blockSeen && l.kind == kHeading && !l.pending
		if !blockSeen && l.kind != kBlank {
			blockSeen = true
		}
		// Empty source lines outside containers are common in long prose: a
		// Markdown paragraph contributes one after every block. They need only
		// one line of height and no shaping, so skip the container, margin and
		// estimate checks below for this hot case.
		if l.kind == kBlank && len(l.conts) == 0 && l.start == l.end && !e.isComposing() {
			l.x, l.w = x, max(width, 60)
			l.h = s * e.lk.lh
			caretOnLine := e.Caret() >= l.start && e.Caret() <= l.end
			switch {
			case afterTitle && !titleBlankUsed:
				// The blank line under the title is the page's air, not a
				// full source line: the title gap is titleToBody, once.
				l.h = titleToBody
				titleBlankUsed = true
			case prev != nil && prev.kind == kHeading && !prev.pending && !caretOnLine:
				// The first blank line under a heading belongs to that
				// heading: it joins its bottom margin, so the heading and the
				// text under it read as one group instead of two paragraphs.
				// Further blank lines stay lines, and the caret on this one
				// gives it its full height back so it can be edited.
				l.h = s * headingBlankGap
			}
			l.view, l.y = nil, y
			y += l.h
			prev, prevBottom = l, 0
			continue
		}
		ind := float32(0)
		if len(l.conts) > 0 {
			ind = e.indentOf(l.conts)
			prefixOpen := e.containerPrefixOpen(l)
			if e.quotePrefixOpen(l) {
				if prefixOpen {
					ind = 0
				} else {
					ind = max(ind-e.quotePrefixShift(l), 0)
				}
			} else if prefixOpen {
				ind = 0
			}
		}
		// Empty source lines inside a container sit on the same text column as
		// their surrounding block. Their markers are source, but there is no
		// visible content for the container indent to offset independently.
		if l.kind == kBlank && prev != nil && sameContainerPath(l.conts, prev.conts) {
			ind = max(prev.x-x, 0)
		}
		l.x = x + ind
		l.w = max(width-ind, 60)
		if l.kind == kBlank {
			// A blank line is one line, with no margins. Its source whitespace
			// is shaped only while the caret is on it, so it stays visually blank
			// at rest but still gives the caret a real position while editing.
			l.h, l.view = s*e.lk.lh, nil
			if e.quotePrefixOpen(l) {
				l.view = e.view(l, l.w, false, syntax.IncrementalAlignNone)
				l.h = max(l.h, l.view.h)
				e.rememberHeight(l, l.view.h)
			} else if (l.end > l.start && e.Caret() >= l.start && e.Caret() <= l.end) || (e.isComposing() && e.Caret() == l.start) {
				// Shape source whitespace only while editing that blank line.
				// This preserves a visible caret position within spaces without
				// turning whitespace-only Markdown into a paragraph elsewhere.
				l.view = e.view(l, l.w, false, syntax.IncrementalAlignNone)
				l.h = max(l.h, l.view.h)
				e.rememberHeight(l, l.view.h)
			}
			l.y = y
			y += l.h
			prev, prevBottom = l, 0
			continue
		}
		top, bottom := float32(0), float32(0)
		if l.kind == kPara && len(l.conts) == 0 && len(l.firstOf) == 0 {
			top, bottom = s*0.5, s*0.5
		} else {
			top, bottom = e.margins(l)
		}
		tight := prev != nil && tightAfter(prev, l)
		if prev == nil {
			// The page inset places the first block: only the user's own
			// leading blank lines sit above it, never a section margin.
			// Blank lines before the first block are lines too — pressing
			// Enter on the first line must show the line it adds.
			start := 0
			if e.opts.HideFrontmatter {
				// BodyStart is already after the closing delimiter's own line
				// break, so only the user's empty lines above the first block
				// count.
				start = e.frontmatter.BodyStart
			}
			top = float32(e.newlinesBetween(start, l.start)) * e.lk.size * e.lk.lh
		} else if tight {
			top = s * 0.2
		} else if prev.kind == kBlank {
			// Editable blank lines count toward the section gap: the block's
			// own top margin is the floor, and the blank lines add only as far
			// as they exceed it. A paragraph's 0.5 em is below any blank line,
			// so paragraph spacing is unchanged; a heading's 2.4 em or a
			// panel's 1.3 em reach past the blank line and open real air.
			top = max(0, top-(y-previousBlockEnd))
		} else if n := e.blankLines(prev.end, l.start); n > 0 && !e.isFoldedHeading(prev) {
			// Blank lines are lines: a paragraph break is one blank line, and
			// every Enter on an empty line leaves one more. Hidden source
			// inside a folded heading must not reappear as a vertical gap.
			// Visible blank lines take the
			// height of the line they are, so the document's lines and its
			// look agree — pressing Enter there now shows the new line.
			top = max(top, float32(n)*e.lk.size*e.lk.lh)
		}
		if l.kind == kHeading && previousBlock != nil && previousBlock.kind == kHeading && previousBlock.level != 1 {
			// A title followed by a subtitle is one group, not two sections.
			top = min(top, s*.65)
		}
		if isTitle {
			// The page rhythm, not a section margin, spaces the title from
			// what follows; the next block keeps its own top margin and the
			// larger of the two wins.
			bottom = max(bottom, titleToBody)
		}
		// The height this leaf is expected to take, until it is shaped:
		// the one it had where it was last laid out, or an estimate.
		est := l.h
		if l.view != nil && l.view.params.width == l.w && l.view.params.look == lk && l.view.params.assets == assets {
			est = l.view.h
		}
		if est <= 0 {
			est = e.estimateHeight(l, l.w)
			if h, ok := e.measuredHeight(l); ok {
				est = h
			}
		}
		at := y + max(top, prevBottom)
		// A leaf near the viewport is shaped, and so is the one the caret
		// is in, wherever that is: the caret has to be drawn on the frame
		// it moves. Everything else keeps its estimate.
		show := !e.measureOnly && layout.ShouldShapeBlock(layout.ShapeQuery{
			Virtualized: virtual, Y: at, Height: est,
			ViewportTop: e.viewTop, ViewportBottom: e.viewBottom, Overscan: s,
			Caret: e.Caret(), SourceStart: leafLo(e, l), SourceEnd: l.end,
		})
		switch {
		case l.kind == kTable:
			// The cells are laid out below, once the table has its y.
			l.h = est
		case show:
			imageCandidate := l.view.hasImageAsset() || leafMayContainImage(e.Source(), l)
			// An unknown viewport (the first frame before the window resolves
			// its bounds) cannot call a leaf outside it; keep the view rather
			// than drop a decoded image that may be on screen.
			scroll := e.contentScroll()
			outsideViewport := e.viewH > 0 && (at > scroll+e.viewH || at+max(est, s) < scroll)
			if virtual && imageCandidate && outsideViewport {
				// Keep text layout prefetched, but don't start an image read/decode
				// until the image is on screen. A semaphore limits active decoders,
				// yet every prefetched asset still creates a waiting goroutine and
				// pins its source until that job completes.
				l.view = nil
				l.h = est
				break
			}
			view := e.view(l, l.w, false, syntax.IncrementalAlignNone)
			l.h = view.h
			if e.tableSourceOpen(l) && e.sourceTableHeight > l.h {
				// The raw lines are shorter than the grid they replace: keep
				// the table's height so opening or closing them moves nothing.
				l.h = e.sourceTableHeight
			}
			if view.hasImageAsset() && e.viewH > 0 &&
				(at > e.contentScroll()+e.viewH || at+max(view.h, s) < e.contentScroll()) {
				// Text views are cheap to keep in the shaped band, but a view can
				// own a full decoded bitmap. Prefetch its geometry and let the
				// process-wide byte-bounded image LRU own the asset until it enters
				// the actual viewport.
				l.view = nil
			} else {
				l.view = view
			}
		default:
			if l.view.hasImageAsset() {
				// Keep decoded pixels only while this image is inside the virtual
				// layout band. Revisited images can reuse the bounded asset LRU.
				l.view = nil
			}
			l.h = est
		}
		if l.kind == kHTML && l.h == 0 {
			// A block of HTML that reads as nothing, as a closing tag on a
			// line of its own does, leaves no gap where it sits.
			top, bottom = 0, 0
		}
		if tight {
			prevBottom = 0
		}
		gap := max(top, prevBottom)
		if l.kind == kPhantom && prev != nil {
			// The phantom is the line the caret opens where the source has
			// none — below a block that has no line to type on. It takes the
			// line below the block: one line, its own.
			gap = e.lk.size * e.lk.lh
		}
		y += gap
		l.y = y
		if l.kind == kTable && show {
			e.layoutTable(l)
		} else if l.view != nil {
			l.horizontal.Offset = min(l.horizontal.Offset, max(blockContentWidth(l)-l.w, 0))
		}
		y += l.h
		previousBlock, previousBlockEnd = l, y
		prevBottom = bottom
		prev = l
		if l.kind != kBlank {
			afterTitle = isTitle
		}
	}
	// In a virtual layout the height below the viewport is made of
	// estimates, so the document's height is approximate too. It only
	// gives the scroll bar its range: every leaf that comes into view is
	// shaped, and takes its exact height.
	e.docH = y + e.padBottom
	if virtual {
		e.captureVirtualLayoutIndex()
		// Height corrections above can expose more of the viewport after the
		// first pass. Converge it without another document-wide layout pass.
		if !e.measureOnly {
			e.layoutVirtualBand()
		}
	}
	if rebuildRail {
		e.railStamp.set(e.Session.Revision())
		// The preview tells a heading's text and the first lines of its
		// section: the paragraph right after it, if one comes before the
		// next heading.
		e.railNext = e.railNext[:0]
		at := 0
		for _, h := range e.railLeaves {
			for at < len(e.leaves) && e.leaves[at] != h {
				at++
			}
			var next *leaf
			for k := at + 1; k < len(e.leaves); k++ {
				l := e.leaves[k]
				if l.isLine() || l.kind == kRule {
					continue
				}
				if l.kind == kPara {
					next = l
				}
				break
			}
			e.railNext = append(e.railNext, next)
		}
	}
}

// leafMayContainImage is a cheap preflight for leaves in the virtual layout
// band. It avoids constructing a display view (and therefore starting image
// loads) for likely image syntax outside the actual viewport. The scan stays
// within a candidate leaf and never walks the whole source document.
func leafMayContainImage(src string, l *leaf) bool {
	if l == nil || l.start < 0 || l.end > len(src) || l.start >= l.end {
		return false
	}
	switch l.kind {
	case kPara, kHeading, kHTML, kRaw:
	default:
		return false
	}
	text := src[l.start:l.end]
	return strings.Contains(text, "![") || strings.Contains(text, "![[") ||
		strings.Contains(text, "<img") || strings.Contains(text, "<IMG")
}

// estimateHeight returns the height to give a leaf that is not shaped.
// The blocks whose lines are known are nearly exact; text is estimated
// from the bytes it takes at the column's width. Long lines wrap, which
// the count of lines alone would miss, and an underestimate would leave
// a leaf that reaches into the viewport unshaped: its text would draw
// nothing where it starts above the viewport and ends inside it. The
// estimate is therefore on the generous side.
func (e *Editor) estimateHeight(l *leaf, width float32) float32 {
	s := e.lk.size
	switch l.kind {
	case kCode, kMath, kHTML:
		lineCount, byteCount := codeLineMetrics(l)
		return layout.EstimateCodeLines(lineCount, byteCount, width, s, l.whole, l.kind != kHTML)
	case kRaw:
		lineCount, byteCount := codeLineMetrics(l)
		return layout.EstimateCodeLines(lineCount, byteCount, width, s, l.whole, false)
	case kTable:
		return e.tableEstimate(l, width, s)
	case kRule:
		return s * 1.2
	}
	return e.estimateTextHeight(l, width)
}

// estimateTextHeight counts the lines shaping will make instead of guessing
// from the byte count. The library's estimate assumes Latin script — a byte is
// about half an em — so a Chinese paragraph is measured as roughly 1.8 times
// the lines it has; the first real shaping then shortens the document, which is
// the page moving on its own. A Han character is one em wide, a Latin letter
// about half of one, so the estimate follows the text it measures.
func (e *Editor) estimateTextHeight(l *leaf, width float32) float32 {
	s := e.lk.size
	line := s * e.lk.lh
	if l.kind == kHeading {
		line = render.HeadingLineHeight(l.level)
	}
	if width <= 0 {
		return line
	}
	lines, run := float32(0), float32(0)
	flush := func() {
		lines += max(1, float32(math.Ceil(float64(run/width))))
		run = 0
	}
	for _, r := range viewText(e.Source(), l) {
		switch {
		case r == '\n':
			flush()
		case r == '\t':
			run += s * 4
		case r >= 0x1100 && (r <= 0x115f || r >= 0x2e80 && r <= 0xa4cf ||
			r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff ||
			r >= 0xfe30 && r <= 0xfe4f || r >= 0xff00 && r <= 0xff60 ||
			r >= 0xffe0 && r <= 0xffe6):
			run += s
		case r < 0x80:
			run += s * 0.5
		default:
			run += s * 0.6
		}
	}
	flush()
	return max(lines, 1) * line
}

func codeLineMetrics(l *leaf) (count, byteCount int) {
	lines := l.codeLines()
	for _, line := range lines {
		byteCount += len(line.text)
	}
	return len(lines), byteCount
}

// tableEstimate returns the height of a table that is not laid out: its
// rows as tall as the cell that wraps the most, its columns guessed to be
// of the same width.
func (e *Editor) tableEstimate(l *leaf, width, s float32) float32 {
	t := l.tab
	cols := max(t.cols(), 1)
	total := float32(0)
	for _, row := range t.rows {
		maxCellBytes := 0
		for _, cell := range row {
			maxCellBytes = max(maxCellBytes, max(cell.end-cell.start, 0))
		}
		total += layout.EstimateTableRow(maxCellBytes, cols, width, s, e.lk.lh)
	}
	return max(total, s*e.lk.lh)
}

// layoutTable lays a table out: its columns as wide as their widest
// cells, narrowed to the table's room when they would not fit, and its
// rows as tall as their tallest cells.
func (e *Editor) layoutTable(l *leaf) {
	t := l.tab
	cols := t.cols()
	padX, padY := e.lk.size*cellPadX, e.lk.size*cellPadY
	g := l.geom
	if g == nil || g.boxW != l.w || len(g.colW) != cols {
		natural := make([]float32, cols)
		for r, row := range t.rows {
			for c, cell := range row {
				v := e.view(cell, 0, r == 0, alignAt(t.align, c))
				natural[c] = max(natural[c], v.natural+2*padX+2)
			}
		}
		total := float32(0)
		minW := e.lk.size * 6
		for c := range natural {
			natural[c] = max(natural[c], minW)
			total += natural[c]
		}
		widths := natural
		if total < l.w {
			// Empty and short tables use the document column, rather than
			// shrinking to a cluster of tiny cells. Keep content proportions.
			widths = make([]float32, cols)
			extra := (l.w - total) / float32(max(cols, 1))
			for c := range natural {
				widths[c] = natural[c] + extra
			}
		} else if total > l.w {
			// Narrow the columns in proportion, none below the narrowest.
			widths = make([]float32, cols)
			room := l.w
			for c := range natural {
				widths[c] = max(natural[c]*room/total, minW)
			}
		}
		g = &tableGeom{colX: make([]float32, cols+1), colW: widths, boxW: l.w}
		for c := range widths {
			g.colX[c+1] = g.colX[c] + widths[c]
		}
		l.geom = g
	}
	g.w = g.colX[cols]
	l.horizontal.Offset = min(l.horizontal.Offset, max(g.w-l.w, 0))
	if cap(g.rowY) < len(t.rows)+1 {
		g.rowY = make([]float32, len(t.rows)+1)
	} else {
		g.rowY = g.rowY[:len(t.rows)+1]
	}
	for r, row := range t.rows {
		h := e.lk.size * e.lk.lh
		for c, cell := range row {
			if c >= cols {
				break
			}
			v := e.view(cell, max(g.colW[c]-2*padX, 10), r == 0, alignAt(t.align, c))
			cell.view = v
			h = max(h, v.h)
		}
		h += 2 * padY
		g.rowY[r+1] = g.rowY[r] + h
		for c, cell := range row {
			if c >= cols {
				break
			}
			cell.x = l.x + g.colX[c] + padX - l.horizontal.Offset
			cell.y = l.y + g.rowY[r] + padY
			cell.w = max(g.colW[c]-2*padX, 10)
			cell.h = cell.view.h
		}
	}
	l.h = g.rowY[len(t.rows)]
}

// tableGeom is where a table's columns and rows are, relative to its box.
// boxW is the table's width when the columns were measured: a table laid
// out again at the same width keeps its columns, and only a table whose
// cells changed is measured anew.
type tableGeom struct {
	colX, colW []float32
	rowY       []float32
	w          float32
	boxW       float32
}

func alignAt(a []syntax.IncrementalAlign, c int) syntax.IncrementalAlign {
	if c < len(a) {
		return a[c]
	}
	return syntax.IncrementalAlignNone
}

// pruneViews forgets the views no frame has used for a while.
func (e *Editor) pruneViews() {
	if e.frame%120 != 0 {
		return
	}
	for k, v := range e.views {
		if e.frame-v.used > 240 {
			delete(e.views, k)
		}
	}
	if !e.virtualLayout() {
		return
	}
	// Removing an entry from the lookup cache does not release its view if a
	// leaf still points at it. Large virtual documents keep every visited leaf
	// in memory, so detach stale views once they are well outside the viewport.
	// Keep a few screens around for quick back-and-forth scrolling and always
	// retain the caret's view. The next visit can still recover a view from the
	// cache if it remains there, or reshape it otherwise.
	margin := max(e.viewH*2, e.lk.size*24)
	scroll := e.contentScroll()
	keepTop, keepBottom := scroll-margin, scroll+e.viewH+margin
	for _, l := range e.visibleLeaves {
		v := l.view
		if v == nil || e.frame-v.used <= 240 || l.y+l.h >= keepTop && l.y <= keepBottom {
			continue
		}
		if e.Caret() >= leafLo(e, l) && e.Caret() <= l.end {
			continue
		}
		l.view = nil
	}
}

// blankLines counts the empty lines between two leaves: the source between
// them, less the line break that ends the first one. A leaf right below
// another, as a list's items are, has none.
func (e *Editor) blankLines(from, to int) int {
	if n := e.newlinesBetween(from, to); n > 0 {
		return n - 1
	}
	return 0
}

// newlinesBetween counts the line breaks in the source between two leaves.
func (e *Editor) newlinesBetween(from, to int) int {
	if from >= to || to > len(e.Source()) {
		return 0
	}
	return strings.Count(e.Source()[from:to], "\n")
}
