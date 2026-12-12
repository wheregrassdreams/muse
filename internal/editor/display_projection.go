package editor

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	uieditor "github.com/egoist/mygo/ui/editor"
	inlineblock "github.com/wheregrassdreams/muse-editor/markdown/inline"
	"github.com/wheregrassdreams/muse-editor/markdown/source"
	syntax "github.com/wheregrassdreams/muse-editor/markdown/syntax"
	inlineui "github.com/wheregrassdreams/tarn/internal/editor/blocks/inline"
	media "github.com/wheregrassdreams/tarn/internal/editor/blocks/media"
	paragraphui "github.com/wheregrassdreams/tarn/internal/editor/blocks/paragraph"
	"github.com/wheregrassdreams/tarn/internal/editor/render"
	"github.com/wheregrassdreams/tarn/markdown/images"
	texmath "github.com/wheregrassdreams/tarn/markdown/render/math"
)

// A leaf shows as display text: the characters drawn, each piece of which
// stands for a range of the source. Text pieces are the source itself,
// character for character; atoms stand for their range as a whole, as a
// line break for its newline and the prefixes after it, or a formula for
// its TeX; decorations stand for nothing, as a fence's backticks drawn
// beside an info string. Syntax that is hidden is simply not a piece: the
// caret cannot go there, and the display skips it.

type pkind uint8

const (
	pText pkind = iota
	pAtom
	pDeco
)

// piece is a run of display text and the source range it stands for.
type piece struct {
	kind pkind
	// s0 and s1 are the source range, relative to the leaf's start; d0 and
	// d1 the display range, in UTF-16 units.
	s0, s1 int
	d0, d1 int
	text   string
	span   ui.Span
	// obj is the inline object an atom draws: an image or a formula.
	obj *object
	// marker tells syntax shown because the caret is at it.
	marker bool
}

// object is an inline object of a layout, drawn in the box the layout
// gives its object replacement character.
type object struct {
	bmp                   *ui.Bitmap
	math                  *texmath.Raster
	asset                 *images.Asset
	assetFrameVersion     uint64
	imageSettled          bool
	embed                 *Editor
	embedBlocked          string
	imagePath             string
	imageDest, imageTitle string
	imageSource           media.ImageSource
	width                 float32
	// alt is drawn in a placeholder while bmp is nil.
	alt string
	// w, h and descent are the box's size, in DIPs. A picture's box comes from
	// its source pixels and the column, not from whether this frame holds the
	// decoded bitmap: see settleImageGeometry.
	w, h, descent float32
	// block makes the object occupy its own visual line.
	block bool
	// alignCenter is presentation state for a standalone image. It is
	// independent of whether the source is currently revealed.
	alignCenter bool
	mediaImage  *media.ImageObject
	footnote    bool
	spacer      bool
	// fadeShown is the bitmap this object painted last; fadeFrom and fadeStart
	// are the pixels beneath the current one while a replacement dissolves
	// over them. They live on the object so the ramp survives the frames the
	// paint asks for, and a rebuilt object starts from the path fallback.
	fadeShown *ui.Bitmap
	fadeFrom  *ui.Bitmap
	fadeStart time.Time
	// linkMark is the external-link mark after a label, and linkRange is the
	// link it belongs to so painting can follow the link's hover lift.
	linkMark  bool
	linkRange Range
}

// istyle is the inline style a run of text is in.
type istyle struct {
	bold, italic, strike, code, mono, link, tag, under, mark, sup, sub, kbd bool
	linkHover, linkExternal, linkInvalid                                    bool
	// linkLift is the link's current hover glow, 0 at rest and 1 lifted.
	linkLift   float32
	codeJoined bool
	marker     bool
	muted      bool
	heading    bool
	// weight is the run's own weight when the block resolves one, as a
	// heading takes the scale's: zero keeps the inline style's answer.
	weight int
	// color and bg are the text's and its background's, as HTML sets
	// them; zero for the look's.
	color, bg style.Color
}

// builder makes the pieces of a leaf's display.
type builder struct {
	// A callout title is a structural row even when prose soft breaks fold.
	hardBreakAt int
	// quotePrefixMode maps and reveals quote markers on their own source
	// lines. prefixIndent is removed from the leaf origin while that happens;
	// unexpanded lines receive a fixed-width decoration to retain their old x.
	quotePrefixMode bool
	prefixIndent    float32
	quoteDepth      int
	// Quoted prose keeps source soft breaks as visible line breaks.
	preserveSoftBreaks bool
	e                  *Editor
	src                string
	// base is the offset pieces are relative to.
	base int
	// reveal is the caret's offset, which shows the syntax of what it is
	// in; -1 for none.
	reveal    int
	pos       int
	pieces    []piece
	codeBoxes []inlineCodeBox
	text      strings.Builder
	u16       int
	// The composition of an input method, inserted at composeAt.
	compose   string
	composeAt int
	composed  bool
	lastSpan  ui.Span
	// hasObjects tells a display with images or formulas.
	hasObjects bool
	// htmlTags are the formatting tags open, as <u>, and the style each
	// had before it.
	htmlTags []htmlTag
	// width is the room of the leaf, which images shrink to.
	width float32
	// alone tells a paragraph of just an image, drawn as a block; and
	// revealedAny that its source shows.
	alone, revealedAny bool
	// sourceLine tells a picture block's entered Markdown line: its image
	// draws its own source, styled, and the object below it is the caller's.
	sourceLine bool
	// fontSize is the size of the leaf's text; blockEnd is the leaf's end,
	// so a trailing external mark can hang past the last word.
	fontSize float32
	blockEnd int
	// starts are the offsets of the lines of the leaf's block, where a
	// line break inside an inline ends; cell tells a table's cell.
	starts []int
	cell   bool
	// drop is the link a settled inline drop would write, laid out at its
	// source offset as the label the link will show, so the words after it
	// take the room it takes. dropped says it is in the pieces.
	drop    inlineDrop
	dropped bool
}

type htmlTag struct {
	name string
	prev istyle
}

func (b *builder) revealed(s, e int) bool {
	return sourceRangeRevealed(b.e, s, e, b.cell, b.reveal)
}

// objectOpen reports whether an object shows its source: the caret is inside
// it, a selection covers it, or a search match touches it. A caret at either
// side does not open it — arrows pass an object as one unit.
func (b *builder) objectOpen(s, e int) bool {
	if b.e == nil {
		return false
	}
	if b.e.sourceOK && b.e.sourceAt == b.base {
		// The block's source control was used on it: it shows the Markdown
		// it is written as until the caret leaves the block.
		return true
	}
	if state, ok := b.e.vimImageRowState(); ok && state.LineStart == b.base {
		// A linewise/visual selection of virtual rows keeps the image on
		// screen; its source range is still selected and edited as one row.
		return false
	}
	if b.e.selectedObject != nil && b.e.selectedObject.lineStart == b.base {
		// A picked picture block shows its selection, not its Markdown: the
		// block selection is presentation here, and the source action is the
		// way to open the source.
		return false
	}
	if b.e.vimOneStop.active && b.e.vimOneStop.lineStart == b.base {
		// The single stop stands on the picture, so its source stays closed.
		return false
	}
	if b.alone {
		// A picture block is its picture: a caret or a selection inside its
		// Markdown range — from a click, Home/End, a drag or Vim — keeps the
		// picture, and only its source action shows the source. A search that
		// found something there still shows what it found.
		return sourceRangeSearched(b.e, s, e)
	}
	return b.reveal > s && b.reveal < e || sourceRangeTargeted(b.e, s, e, b.cell)
}

// insertDropBefore puts the settled drop's label where the drop is: before a
// piece that starts at it, or between the halves of the text piece it falls
// inside. handled says the piece was already added, split around the label.
func (b *builder) insertDropBefore(p piece) (handled bool) {
	d := b.drop
	if d.text == "" || b.dropped {
		return false
	}
	switch {
	case p.s0 >= d.at:
		b.dropPiece()
		return false
	case p.s1 <= d.at:
		return false
	}
	if p.kind == pText {
		cut := d.at - p.s0
		if cut > 0 && cut < len(p.text) && utf8.RuneStart(p.text[cut]) {
			left, right := p, p
			left.text, left.s1 = p.text[:cut], p.s0+cut
			right.text, right.s0 = p.text[cut:], p.s0+cut
			b.add(left)
			b.dropPiece()
			b.add(right)
			return true
		}
	}
	// A drop inside an atom, or on a byte no glyph boundary has, keeps its
	// room from where the atom starts.
	b.dropPiece()
	return false
}

// dropPiece appends the drop's label as a decoration: display text with no
// source extent, so neither the caret nor the source ever sees it.
func (b *builder) dropPiece() {
	if b.dropped || b.drop.text == "" {
		return
	}
	b.dropped = true
	// The label is the link's own, faint: a placeholder that says what the
	// room is for without reading as the link already written. It keeps the
	// link's rose, so its glyphs measure the same, and its underline says
	// what it will be.
	sp := b.span(istyle{link: true})
	sp.Color = b.e.lk.link.Alpha(.55)
	b.add(piece{kind: pDeco, s0: b.drop.at, s1: b.drop.at, text: b.drop.text, span: sp})
}

// add appends a piece, inserting the composition where it falls, and the
// settled link drop's label where the drop is.
func (b *builder) add(p piece) {
	if b.insertDropBefore(p) {
		return
	}
	if b.compose != "" && !b.composed && p.kind == pText && b.composeAt > p.s0+b.base && b.composeAt < p.s1+b.base {
		cut := b.composeAt - b.base - p.s0
		left, right := p, p
		left.text, left.s1 = p.text[:cut], p.s0+cut
		right.text, right.s0 = p.text[cut:], p.s0+cut
		b.add(left)
		b.addCompose(p.span)
		b.add(right)
		return
	}
	if b.compose != "" && !b.composed && b.composeAt <= p.s0+b.base && (p.kind != pDeco || b.composeAt < p.s0+b.base) {
		b.addCompose(b.lastSpan)
	}
	p.d0 = b.u16
	b.u16 += ui.UTF16Len(p.text)
	p.d1 = b.u16
	b.text.WriteString(p.text)
	b.pieces = append(b.pieces, p)
	if p.kind == pText {
		b.lastSpan = p.span
	}
}

// addCompose inserts the composition, underlined in the style around it.
func (b *builder) addCompose(sp ui.Span) {
	b.composed = true
	sp.Text = ""
	sp.Underline = true
	sp.ObjectWidth, sp.ObjectHeight, sp.ObjectDescent = 0, 0, 0
	at := b.composeAt - b.base
	p := piece{kind: pDeco, s0: at, s1: at, text: b.compose, span: sp}
	p.d0 = b.u16
	b.u16 += ui.UTF16Len(p.text)
	p.d1 = b.u16
	b.text.WriteString(p.text)
	b.pieces = append(b.pieces, p)
}

// finish inserts the composition at the end, when nothing came after it, and
// the drop when the line ends at it.
func (b *builder) finish(end int) {
	if !b.dropped && b.drop.text != "" {
		b.dropPiece()
	}
	if b.compose != "" && !b.composed && b.composeAt >= b.base && b.composeAt <= end {
		b.addCompose(b.lastSpan)
	}
}

// span returns how text in style st looks in the leaf.
func (b *builder) span(st istyle) ui.Span { return b.e.lk.span(st, b.fontSize) }

// spanRun adds source text from s to e as it is, in sp.
func (b *builder) spanRun(s, e int, sp ui.Span) {
	if e <= s {
		return
	}
	b.add(piece{kind: pText, s0: s - b.base, s1: e - b.base, text: b.src[s:e], span: sp})
}

// codeRun adds code from s to e in sp, a tab drawn as four spaces.
func (b *builder) codeRun(s, e int, sp ui.Span) {
	for s < e {
		t := strings.IndexByte(b.src[s:e], '\t')
		if t < 0 {
			b.spanRun(s, e, sp)
			return
		}
		b.spanRun(s, s+t, sp)
		b.spanAtom(s+t, s+t+1, "    ", sp)
		s += t + 1
	}
}

// spanAtom adds display text standing for the source from s to e, in sp.
func (b *builder) spanAtom(s, e int, text string, sp ui.Span) {
	b.add(piece{kind: pAtom, s0: s - b.base, s1: e - b.base, text: text, span: sp})
}

// atomSpan adds an object atom whose presentation style was resolved by the
// renderer from a detached HTML style value.
func (b *builder) atomSpan(s, e int, text string, sp ui.Span, obj *object) {
	if b.box(&sp, obj) {
		text = objectRune
	} else {
		obj = nil
	}
	b.add(piece{kind: pAtom, s0: s - b.base, s1: e - b.base, text: text, span: sp, obj: obj})
}

// textRun adds source text from s to e as it is.
func (b *builder) textRun(s, e int, st istyle) { b.lineRun(s, e, b.span(st), false) }

// marker adds syntax shown because the caret is at it.
func (b *builder) marker(s, e int, st istyle) {
	st.marker = true
	b.lineRun(s, e, b.span(st), true)
}

// prefixSpacer keeps a non-revealed quote line at its normal visual indent
// while a neighboring line in the same paragraph exposes its source marker.
// It has geometry but no source mapping, caret stop, or selection range.
func (b *builder) prefixSpacer(at int, width float32) {
	if width <= 0 {
		return
	}
	obj := &object{w: width, h: 1, spacer: true}
	sp := b.span(istyle{})
	if !b.box(&sp, obj) {
		return
	}
	b.add(piece{kind: pDeco, s0: at - b.base, s1: at - b.base, text: objectRune, span: sp, obj: obj})
}

// codeMarker keeps revealed code and math delimiters inside the same quiet
// inline container as their source text.
func (b *builder) codeMarker(s, e int, st istyle) {
	st.code, st.codeJoined = true, true
	b.marker(s, e, st)
}

// lineRun adds source text from s to e in sp. A line ending in it, as in
// code or a link's destination written over two lines, shows as a line
// break standing for the prefix of the next line too, which in a
// quotation or a list is not text.
func (b *builder) lineRun(s, e int, sp ui.Span, marker bool) {
	for s < e {
		nl := strings.IndexByte(b.src[s:e], '\n')
		if nl < 0 {
			b.add(piece{kind: pText, s0: s - b.base, s1: e - b.base, text: b.src[s:e], span: sp, marker: marker})
			return
		}
		nl += s
		t := nl
		if t > s && b.src[t-1] == '\r' {
			t--
		}
		if t > s {
			b.add(piece{kind: pText, s0: s - b.base, s1: t - b.base, text: b.src[s:t], span: sp, marker: marker})
		}
		next := b.lineContent(nl, e)
		b.add(piece{kind: pAtom, s0: t - b.base, s1: next - b.base, text: "\n", span: sp})
		s = next
	}
}

// lineContent returns where the text of the line after the line ending at
// nl starts, no further than limit: after the prefixes of the containers
// the block is in and the spaces before the text.
func (b *builder) lineContent(nl, limit int) int {
	at := nl + 1
	for _, s := range b.starts {
		if s > nl {
			at = s
			break
		}
	}
	for at < limit && (b.src[at] == ' ' || b.src[at] == '\t') {
		at++
	}
	return min(at, limit)
}

// objectRune is the character a layout gives its box to: the object
// replacement character, one per object (see ui.Span.ObjectWidth).
const objectRune = "\uFFFC"

// box gives sp the box of an object, and reports whether the layout will
// draw it. An object with no box draws nothing, and must not leave the
// replacement character in the text: with no box the shaper draws that
// character as a glyph, and a font that has none draws a box of its own —
// the empty square that stood where a picture with no size was.
func (b *builder) box(sp *ui.Span, obj *object) bool {
	if obj == nil || obj.w <= 0 || obj.h <= 0 {
		return false
	}
	b.hasObjects = true
	sp.ObjectWidth, sp.ObjectHeight, sp.ObjectDescent = obj.w, obj.h, obj.descent
	return true
}

// atom adds display text standing for the source from s to e as a whole.
func (b *builder) atom(s, e int, text string, st istyle, obj *object) {
	sp := b.span(st)
	if b.box(&sp, obj) {
		text = objectRune
	} else {
		obj = nil
	}
	b.add(piece{kind: pAtom, s0: s - b.base, s1: e - b.base, text: text, span: sp, obj: obj})
}

// deco adds display text standing for no source, at s.
func (b *builder) deco(s int, text string, sp ui.Span, obj *object) {
	if b.box(&sp, obj) {
		text = objectRune
	} else {
		obj = nil
	}
	b.add(piece{kind: pDeco, s0: s - b.base, s1: s - b.base, text: text, span: sp, obj: obj})
}

// decoBox adds an object standing for no source of its own, drawn in a box of
// w×h rather than at the size it was fitted at: the picture scaled into what
// the block's open source line leaves of the slot.
func (b *builder) decoBox(s int, sp ui.Span, obj *object, w, h float32) {
	if obj == nil || w <= 0 || h <= 0 {
		return
	}
	b.hasObjects = true
	sp.ObjectWidth, sp.ObjectHeight, sp.ObjectDescent = w, h, obj.descent
	b.add(piece{kind: pDeco, s0: s - b.base, s1: s - b.base, text: objectRune, span: sp, obj: obj})
}

// gap shows the spaces between the last piece and to, which no inline
// holds: the parser trims them, the editor shows them, so that a space
// typed at the end of a line shows with the caret after it.
func (b *builder) gap(to int, st istyle) {
	if b.pos >= to {
		return
	}
	s := b.pos
	b.pos = to
	g := b.src[s:to]
	if strings.Trim(g, " \t") != "" {
		return
	}
	b.textRun(s, to, st)
}

// inlines adds the display of a block's inlines, from the source offset
// from to to.
func (b *builder) inlines(ins []syntax.IncrementalInline, from, to int, st istyle) {
	b.pos = from
	b.blockEnd = to
	b.walk(ins, 0, len(ins), st)
	b.gap(to, st)
	b.finish(to)
}

func (b *builder) walk(ins []syntax.IncrementalInline, i, end int, st istyle) {
	marks := inlineblock.HighlightRanges(b.src, ins, i, end)
	cmts := b.e.p.Comments()
	// outer is whether the text was marked before the highlight it is in.
	outer := false
	for i < end {
		in := &ins[i]
		b.gap(in.Start, st)
		next := max(in.Next, i+1)
		// The comment the caret is in is parsed whole (see parseAll): its
		// source draws as syntax, dimmed, the way a revealed construct does —
		// so `**bold**` inside it stays the four bytes it is.
		if c, ok := source.FindComment(cmts, in.Start); ok && b.revealed(c.Start, c.End) {
			b.marker(in.Start, in.End, st)
			b.pos = max(b.pos, in.End)
			i = next
			continue
		}
		switch in.Kind {
		case syntax.IncrementalText:
			st = b.text_(in.Start, in.End, st, marks, cmts, inlineblock.ParseWikiLinks(b.src, in.Start, in.End), &outer)
		case syntax.IncrementalSoftBreak, syntax.IncrementalLineBreak:
			// A comment's line breaks are the comment's: hidden with it, so a
			// `%%` block collapses instead of leaving blank lines behind. The
			// break right after a block comment goes too — but not the one
			// after an inline comment mid-line, which separates two lines.
			if c, ok := source.FindComment(cmts, in.Start); ok && !b.revealed(c.Start, c.End) {
				b.pos = in.End
				break
			}
			if in.Start > 0 {
				if c, ok := source.FindComment(cmts, in.Start-1); ok && c.End == in.Start &&
					!b.revealed(c.Start, c.End) && (c.Start == 0 || b.src[c.Start-1] == '\n') {
					b.pos = in.End
					break
				}
			}
			// The break stands for the spaces before the next line's text
			// too, which the parser skips.
			end := in.End
			for end < len(b.src) && (b.src[end] == ' ' || b.src[end] == '\t') {
				end++
			}
			structural := b.hardBreakAt >= in.Start && b.hardBreakAt < in.End
			text := "\n"
			projection := paragraphui.ProjectBreak(paragraphui.BreakProjectionInput{
				Start: in.Start, End: in.End,
				SoftBreak:       in.Kind == syntax.IncrementalSoftBreak,
				CollapseSoft:    b.e.opts.SoftBreaksAsSpaces,
				PreserveLine:    b.preserveSoftBreaks,
				StructuralBreak: structural,
				RevealSource:    b.e.sourceOK && b.e.sourceAt == b.base,
				EditedLine:      b.e.HasTypedBreak(in.Start, in.End),
			})
			if !projection.Newline() {
				text = " "
			}
			if b.quotePrefixMode && text == "\n" {
				if prefixStart, prefixEnd, ok := quotePrefixForBreak(b.src, in.Start, end, b.quoteDepth); ok {
					newlineEnd := prefixStart
					b.atom(in.Start, newlineEnd, "\n", st, nil)
					if b.quotePrefixRevealed(prefixStart, prefixEnd) {
						b.marker(prefixStart, prefixEnd, st)
					} else {
						b.prefixSpacer(prefixEnd, b.prefixIndent)
						b.spanAtom(prefixStart, prefixEnd, "", b.span(st))
					}
					b.pos = end
					break
				}
			}
			// The parser folds indentation after a line ending into the break's
			// source range. Keep the source prefix as visible text in the editor
			// projection even though it is omitted from the parsed inline value.
			newlineEnd := in.Start
			for newlineEnd < in.End && b.src[newlineEnd] != '\n' && b.src[newlineEnd] != '\r' {
				newlineEnd++
			}
			if newlineEnd < in.End {
				newlineEnd++
				if b.src[newlineEnd-1] == '\r' && newlineEnd < in.End && b.src[newlineEnd] == '\n' {
					newlineEnd++
				}
			}
			continuation := b.e.leafAt(newlineEnd)
			plainIndent := newlineEnd < end && continuation != nil && continuation.kind == kPara && len(continuation.conts) == 0
			revealPrefix := b.reveal >= newlineEnd && b.reveal <= end
			if plainIndent || revealPrefix {
				b.atom(in.Start, newlineEnd, text, st, nil)
				b.textRun(newlineEnd, end, st)
			} else {
				b.atom(in.Start, end, text, st, nil)
			}
			b.pos = end
		case syntax.IncrementalCode:
			b.codeSpan(in, st)
		case syntax.IncrementalEmphasis, syntax.IncrementalStrong, syntax.IncrementalStrikethrough:
			b.wrapped(ins, i, st)
		case syntax.IncrementalLink:
			b.link(ins, i, st)
		case syntax.IncrementalImage:
			b.image(ins, i, st)
		case syntax.IncrementalHTML:
			st = b.htmlInline(in, st)
		case syntax.IncrementalMath:
			b.math(in, st)
		case syntax.IncrementalFootnoteRef:
			b.footnoteRef(in, st)
		default:
			b.textRun(in.Start, in.End, st)
		}
		b.pos = max(b.pos, in.End)
		i = next
	}
}

func (b *builder) quotePrefixRevealed(s, end int) bool {
	a := s
	z := end
	caret := b.reveal
	if caret >= a && caret < z {
		return true
	}
	if b.e == nil {
		return false
	}
	for _, r := range b.e.SelectionRanges() {
		if r.Start < z && r.End > a {
			return true
		}
	}
	return false
}

// children returns where the children of inline i start and end in the
// source: the first one's start and the last one's end, or from and from
// when it has none.
func children(ins []syntax.IncrementalInline, i int, from int) (int, int) {
	in := &ins[i]
	if i+1 >= in.Next || i+1 >= len(ins) {
		return from, from
	}
	s := ins[i+1].Start
	e := s
	for j := i + 1; j < in.Next && j < len(ins); j = max(ins[j].Next, j+1) {
		e = max(e, ins[j].End)
	}
	return s, e
}

// text_ adds a Text inline's source, with its escapes and character
// references as the characters they stand for, unless the caret is at
// them, and its ==s of highlight among marks hidden, unless the caret is
// in what they mark. Its %%comments%% draw nothing, and its [[wiki links]]
// draw their label, with the delimiters hidden unless the caret is at
// them. It returns the style after it, marked after an == that opens;
// outer keeps whether it was marked before.
func (b *builder) text_(s, e int, st istyle, marks []inlineblock.HighlightMark, cmts []source.Comment, wikis []inlineblock.WikiLink, outer *bool) istyle {
	src := b.src
	run := s
	m := 0
	for m < len(marks) && marks[m].Offset < s {
		m++
	}
	w := 0
	for w < len(wikis) && wikis[w].To <= s {
		w++
	}
	for p := s; p < e; {
		if c, ok := source.FindComment(cmts, p); ok {
			// Only this inline's slice of the comment: a block comment spans
			// several Text inlines, and each draws its own part.
			from, to := max(c.Start, s), min(c.End, e)
			b.textRun(run, p, st)
			if b.revealed(c.Start, c.End) {
				b.marker(from, to, st)
			}
			p = to
			run = p
			continue
		}
		if w < len(wikis) && wikis[w].From <= p {
			wk := wikis[w]
			if wk.From < p {
				w++
				continue
			}
			b.textRun(run, p, st)
			b.wiki(wk, st)
			p = wk.To
			run = p
			w++
			continue
		}
		if m < len(marks) && marks[m].Offset == p {
			b.textRun(run, p, st)
			if mk := marks[m]; b.revealed(mk.From, mk.To) {
				b.marker(p, p+2, st)
			}
			if marks[m].Open {
				*outer = st.mark
				st.mark = true
			} else {
				st.mark = *outer
			}
			p += 2
			run = p
			m++
			continue
		}
		c := src[p]
		if c == '#' {
			if te := inlineblock.TagAt(src, p, s, e); te > 0 {
				b.textRun(run, p, st)
				ts := st
				ts.tag = true
				b.textRun(p, te, ts)
				p = te
				run = p
				continue
			}
		}
		if c == '\\' && p+1 < e && isASCIIPunct(src[p+1]) {
			b.textRun(run, p, st)
			if b.revealed(p, p+2) {
				b.marker(p, p+1, st)
				b.textRun(p+1, p+2, st)
			} else {
				b.atom(p, p+2, src[p+1:p+2], st, nil)
			}
			p += 2
			run = p
			continue
		}
		if c == '&' {
			if n, txt := syntax.IncrementalEntity(src[p:e]); n > 0 && txt != "" {
				b.textRun(run, p, st)
				if b.revealed(p, p+n) {
					b.marker(p, p+n, st)
				} else {
					b.atom(p, p+n, txt, st, nil)
				}
				p += n
				run = p
				continue
			}
		}
		p++
	}
	b.textRun(run, e, st)
	return st
}

// wiki draws a wiki link's label in the link color. Its brackets (and the
// `|` before a label) show only while the caret is in the link, like the
// markers of every other construct, so the source can be edited in place.
func (b *builder) wiki(w inlineblock.WikiLink, st istyle) {
	inner := st
	inner.link = true
	inner.linkLift = b.e.linkGlowAt(Range{Start: w.From, End: w.To})
	if b.e.opts.ResolveWikiLink != nil && b.e.opts.ResolveWikiLink(b.e.opts.CurrentPath, w.Target) == inlineui.LinkTargetInvalid {
		inner.linkInvalid = true
	}
	// An embed of a picture is the picture, as Obsidian draws it. A note
	// embed transcludes later; for now it reads as its label.
	if w.Embed && !b.objectOpen(w.From, w.To) && inlineblock.IsImageName(w.Target) {
		if obj := b.wikiPicture(w); obj != nil {
			b.atom(w.From, w.To, "", st, obj)
			return
		}
	}
	if w.Embed && !b.objectOpen(w.From, w.To) {
		if obj := b.e.wikiNoteObject(w.Target, b.width); obj != nil {
			lineStart, lineEnd := lineStartAt(b.src, w.From), lineEndAt(b.src, w.To)
			before := strings.TrimSpace(b.src[lineStart:w.From]) != ""
			after := strings.TrimSpace(b.src[w.To:lineEnd]) != ""
			if before {
				b.deco(w.From, "\n", b.span(st), nil)
			}
			b.atom(w.From, w.To, "", st, obj)
			if after {
				b.deco(w.To, "\n", b.span(st), nil)
			}
			return
		}
	}
	if b.revealed(w.From, w.To) {
		b.marker(w.From, w.LabelFrom, st)
		b.textRun(w.LabelFrom, w.LabelTo, inner)
		b.marker(w.LabelTo, w.To, st)
		return
	}
	b.textRun(w.LabelFrom, w.LabelTo, inner)
}

// wrapped adds emphasis, strong emphasis or strikethrough: its markers
// while the caret is at it, and its text in its style.
func (b *builder) wrapped(ins []syntax.IncrementalInline, i int, st istyle) {
	in := &ins[i]
	cs, ce := children(ins, i, in.Start)
	if cs == in.Start {
		// Nothing inside: show it as written.
		b.textRun(in.Start, in.End, st)
		return
	}
	rev := b.revealed(in.Start, in.End)
	inner := st
	switch in.Kind {
	case syntax.IncrementalEmphasis:
		inner.italic = true
	case syntax.IncrementalStrong:
		inner.bold = true
	case syntax.IncrementalStrikethrough:
		inner.strike = true
	}
	if rev {
		markerStyle := st
		if in.Kind == syntax.IncrementalStrong {
			markerStyle.bold = true
		}
		b.marker(in.Start, cs, markerStyle)
	}
	b.pos = cs
	b.walk(ins, i+1, in.Next, inner)
	b.gap(ce, inner)
	if rev {
		markerStyle := st
		if in.Kind == syntax.IncrementalStrong {
			markerStyle.bold = true
		}
		b.marker(ce, in.End, markerStyle)
	}
	b.pos = in.End
}

// link adds a link: its text, and its brackets and destination while the
// caret is in it.
func (b *builder) link(ins []syntax.IncrementalInline, i int, st istyle) {
	in := &ins[i]
	cs, ce := children(ins, i, in.Start)
	inner := st
	inner.link = true
	inner.linkExternal = isExternalLinkTarget(in.Dest)
	inner.linkLift = b.e.linkGlowAt(Range{Start: in.Start, End: in.End})
	if i+1 >= in.Next || i+1 >= len(ins) {
		// A link without text shows its source, as there is nothing else
		// to click or to see.
		b.marker(in.Start, in.End, st)
		return
	}
	rev := b.revealed(in.Start, in.End)
	if rev {
		b.marker(in.Start, cs, st)
	}
	b.pos = cs
	if in.Auto {
		// An address, between angle brackets or not, shows as written:
		// it has no escapes.
		b.textRun(cs, ce, inner)
	} else {
		b.walk(ins, i+1, in.Next, inner)
		b.gap(ce, inner)
	}
	if rev {
		b.marker(ce, in.End, st)
	} else if inner.linkExternal {
		// The mark follows the label in display space but has no source bytes.
		// It is an inline object so the following text keeps the gap; the
		// Solar path is painted into its box.
		mark := &object{linkMark: true, linkRange: Range{Start: in.Start, End: in.End}}
		mark.w, mark.h, mark.descent = ExternalMarkBox(b.fontSize)
		if strings.TrimSpace(b.src[in.End:b.blockEnd]) == "" {
			// The link ends the block, and so its last line: the mark may hang
			// past the last word into the margin rather than widen the line
			// and wrap the link to keep room for furniture.
			mark.w = ExternalMarkGap(b.fontSize)
		}
		sp := b.span(inner)
		sp.Underline, sp.DottedUnderline = false, false
		b.deco(in.End, "", sp, mark)
	}
	b.pos = in.End
}

func isExternalLinkTarget(target string) bool {
	target = strings.ToLower(strings.TrimSpace(target))
	return strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://")
}

// codeSpan adds code within text: its backticks while the caret is at it.
func (b *builder) codeSpan(in *syntax.IncrementalInline, st istyle) {
	n := 0
	for in.Start+n < in.End && b.src[in.Start+n] == '`' {
		n++
	}
	cs, ce := in.Start+n, in.End-n
	if ce < cs {
		ce = cs
	}
	inner := st
	inner.code = true
	inner.codeJoined = true
	boxStart := b.u16
	if b.revealed(in.Start, in.End) {
		b.codeMarker(in.Start, cs, st)
		b.textRun(cs, ce, inner)
		b.codeMarker(ce, in.End, st)
		b.codeBoxes = append(b.codeBoxes, inlineCodeBox{
			range_: ui.TextInputRange{Start: boxStart, End: b.u16},
			padY:   b.fontSize * 0.1,
			size:   b.fontSize * 0.875,
		})
		return
	}
	if ce == cs {
		b.codeMarker(in.Start, in.End, st)
		return
	}
	for b.cell {
		// In a table's cell, \| is the pipe it stands for, in code too.
		k := strings.Index(b.src[cs:ce], `\|`)
		if k < 0 {
			break
		}
		b.textRun(cs, cs+k, inner)
		b.atom(cs+k, cs+k+2, "|", inner, nil)
		cs += k + 2
	}
	b.textRun(cs, ce, inner)
	if b.u16 > boxStart {
		b.codeBoxes = append(b.codeBoxes, inlineCodeBox{
			range_: ui.TextInputRange{Start: boxStart, End: b.u16},
			padY:   b.fontSize * 0.1,
			size:   b.fontSize * 0.875,
		})
	}
}

// math adds a formula within text: typeset, or its TeX while the caret is
// at it.
func (b *builder) math(in *syntax.IncrementalInline, st istyle) {
	if b.revealed(in.Start, in.End) || b.objectOpen(in.Start, in.End) {
		b.mathSource(in.Start, in.End, st)
		return
	}
	if obj := b.e.mathObject(in.Text, b.fontSize, in.Display); obj != nil {
		b.atom(in.Start, in.End, "", st, obj)
		return
	}
	inner := st
	inner.italic = true
	b.atom(in.Start, in.End, texFallback(in.Text), inner, nil)
}

// pictureObject returns the picture an image inline draws: its alt, the size
// it was fitted at, the alignment it keeps, and the source range its resize
// and preview act on. A picture block's source line reuses it, so the object
// it draws below the line is the one the picture alone would draw.
func (b *builder) pictureObject(ins []syntax.IncrementalInline, i int) *object {
	in := &ins[i]
	if w, ok := wikiImageAt(b.src, *in); ok {
		return b.wikiPicture(w)
	}
	alt := b.e.plainText(ins[i+1 : max(in.Next, i+1)])
	alt, inlineWidth := media.AltWidth(alt)
	var obj *object
	if inlineWidth > 0 {
		obj = b.e.sizedImage(in.Dest, alt, media.ImageSize{Width: inlineWidth}, b.width, b.alone)
	} else {
		obj = b.e.imageObject(in.Dest, alt, b.width, b.alone)
	}
	if obj != nil && in.Dest != "" {
		obj.imageSource = media.ImageSource{From: in.Start, To: in.End, Syntax: media.ImageSyntaxMarkdown}
		obj.imageDest, obj.imageTitle = in.Dest, in.Title
		obj.imageSource.WidthFrom, obj.imageSource.WidthTo = media.AltWidthRange(b.src, in.Start, in.End)
		obj.width = obj.w
		if b.alone {
			obj.alignCenter = b.e.imageAlignCenter(in.Start)
		}
		b.e.applyImagePreview(obj, in.Start, in.End)
	}
	return obj
}

// wikiPicture builds the picture a wiki embed shows: the same object an image
// inline makes, from the wiki's own target as its destination and its label as
// the alt or the size. The source stays the embed's bytes, so a resize writes
// the wiki's own `|width` suffix rather than Markdown's.
func (b *builder) wikiPicture(w inlineblock.WikiLink) *object {
	alt, size := wikiImageLabel(b.src, w)
	obj := b.e.sizedImage(w.Target, alt, size, b.width, b.alone)
	if obj == nil {
		return nil
	}
	obj.imageSource = media.ImageSource{From: w.From, To: w.To, Syntax: media.ImageSyntaxWiki}
	obj.width = obj.w
	if b.alone {
		obj.alignCenter = b.e.imageAlignCenter(w.From)
	}
	b.e.applyImagePreview(obj, w.From, w.To)
	return obj
}

// imageSourceLine adds an image's own Markdown as a styled line of text:
// `![` and `](` as markers, the alt walked as the paragraph's text — so its
// emphasis is styled too — and the destination in the link colour. This is
// the display a picture block's entered line shows, rather than its picture.
func (b *builder) imageSourceLine(ins []syntax.IncrementalInline, i int, st istyle) {
	in := &ins[i]
	if w, ok := wikiImageAt(b.src, *in); ok {
		// The same line, in the wiki's own brackets: `![[` and `]]` as
		// markers, the target and any label in the link colour.
		b.wikiImageSource(w, st)
		return
	}
	cs, ce := children(ins, i, in.Start+2)
	b.marker(in.Start, cs, st)
	b.pos = cs
	b.walk(ins, i+1, in.Next, st)
	b.gap(ce, st)
	// ]( the destination )
	open := min(ce+2, in.End)
	b.marker(ce, open, st)
	closeAt := max(in.End-1, open)
	dest := st
	dest.link = true
	b.textRun(open, closeAt, dest)
	b.marker(closeAt, in.End, st)
	b.pos = in.End
}

// wikiImageSource draws a wiki image embed as it is written: its brackets as
// markers and its target, alias or width in the link colour. The bytes are the
// document's own, so the line edits the embed and not a rewritten image.
func (b *builder) wikiImageSource(w inlineblock.WikiLink, st istyle) {
	b.marker(w.From, w.LabelFrom, st)
	inner := st
	inner.link = true
	b.textRun(w.LabelFrom, w.LabelTo, inner)
	b.marker(w.LabelTo, w.To, st)
	b.pos = w.To
}

// image adds an image: drawn, and its source too while the caret is at it.
func (b *builder) image(ins []syntax.IncrementalInline, i int, st istyle) {
	in := &ins[i]
	if b.sourceLine {
		// A picture block's entered line is the image's own Markdown, read
		// through the ordinary inline walk: markers dimmed, the alt styled
		// as the paragraph's text, the destination in the link colour.
		b.imageSourceLine(ins, i, st)
		return
	}
	obj := b.pictureObject(ins, i)
	if !b.objectOpen(in.Start, in.End) || syntax.IsLargeDataImageDestination(in.Dest) {
		b.atom(in.Start, in.End, "", st, obj)
		return
	}
	b.revealedAny = true
	if w, ok := wikiImageAt(b.src, *in); ok {
		b.wikiImageSource(w, st)
		if obj != nil && obj.block {
			b.deco(in.End, "\n", b.span(st), nil)
		}
		b.deco(in.End, "", b.span(st), obj)
		return
	}
	cs, ce := children(ins, i, in.Start+2)
	altStyle := st
	altStyle.muted = true
	b.marker(in.Start, cs, st)
	b.pos = cs
	b.walk(ins, i+1, in.Next, altStyle)
	b.gap(ce, altStyle)
	b.marker(ce, in.End, st)
	b.pos = in.End
	if obj != nil && obj.block {
		b.deco(in.End, "\n", b.span(st), nil)
	}
	b.deco(in.End, "", b.span(st), obj)
}

// footnoteRef adds a reference to a footnote: its label raised, or its
// source while the caret is at it.
func (b *builder) footnoteRef(in *syntax.IncrementalInline, st istyle) {
	if b.revealed(in.Start, in.End) {
		b.marker(in.Start, in.End, st)
		return
	}
	sp := ui.Span{Text: in.Text, Style: style.Of(style.FontSize(b.fontSize*0.78), style.TextColor(b.e.lk.accent))}
	font := ui.Font{Family: b.e.lk.font, Size: sp.Size}
	// TODO(mygo 1.0): ui.ShapeRichTextWith takes style attributes in place of a ui.Font in 1.0: s.Of(s.Font(family), s.FontSize(size), s.FontWeight(weight), s.Italic(…), s.FontFeatures(…), s.LineHeight(…))
	w, _ := ui.ShapeRichTextWith([]ui.Span{sp}, font, ui.TextShape{}).Size()
	sp.ObjectWidth = w
	// Reserve horizontal room only. The raised label is painted separately
	// so it cannot enlarge or shift the paragraph's line box.
	sp.ObjectHeight = 0.01 // Keep a drawable object rect without changing line metrics.
	o := &object{alt: in.Text, w: w, footnote: true}
	b.hasObjects = true
	b.add(piece{kind: pAtom, s0: in.Start - b.base, s1: in.End - b.base, text: "\uFFFC", span: sp, obj: o})
}

// htmlInline adds a tag within text. The tags of formatting, as <u> and
// <b>, are hidden, unless the caret is at them, and style the text up to
// their closing tags; others show as written.
func (b *builder) htmlInline(in *syntax.IncrementalInline, st istyle) istyle {
	if src, alt, sz, ok := imgTag(in.Text); ok {
		b.htmlImage(in, src, alt, sz, st)
		return st
	}
	name, closing, ok := htmlTagName(in.Text)
	if !ok {
		b.marker(in.Start, in.End, st)
		return st
	}
	rev := b.revealed(in.Start, in.End)
	if name == "br" {
		if rev {
			b.marker(in.Start, in.End, st)
		} else {
			b.atom(in.Start, in.End, "\n", st, nil)
		}
		return st
	}
	if rev {
		b.marker(in.Start, in.End, st)
	} else {
		b.pos = in.End
	}
	if closing {
		for k := len(b.htmlTags) - 1; k >= 0; k-- {
			if b.htmlTags[k].name == name {
				prev := b.htmlTags[k].prev
				b.htmlTags = b.htmlTags[:k]
				return prev
			}
		}
		return st
	}
	b.htmlTags = append(b.htmlTags, htmlTag{name: name, prev: st})
	return htmlTagStyle(name, in.Text, st)
}

// htmlImage adds an <img> within text: drawn at the size it asks for, and
// its tag too while the caret is at it.
func (b *builder) htmlImage(in *syntax.IncrementalInline, src, alt string, sz imgSize, st istyle) {
	obj := b.e.sizedImage(src, alt, media.ImageSize{Width: sz.w, Height: sz.h, Zoom: sz.zoom}, b.width, false)
	if obj != nil {
		obj.imageSource = media.ImageSource{From: in.Start, To: in.End, Syntax: media.ImageSyntaxHTML}
		obj.width = obj.w
		b.e.applyImagePreview(obj, in.Start, in.End)
	}
	if !b.revealed(in.Start, in.End) {
		b.atom(in.Start, in.End, "", st, obj)
		return
	}
	b.revealedAny = true
	b.marker(in.Start, in.End, st)
	b.deco(in.End, "", b.span(st), obj)
}

// htmlTagName reads the name of a tag of formatting, and whether it
// closes, from the text of an HTML inline.
func htmlTagName(tag string) (name string, closing, ok bool) {
	if !strings.HasPrefix(tag, "<") || !strings.HasSuffix(tag, ">") {
		return "", false, false
	}
	t := strings.TrimSpace(tag[1 : len(tag)-1])
	t = strings.TrimSuffix(t, "/")
	if strings.HasPrefix(t, "/") {
		closing = true
		t = t[1:]
	}
	t = strings.ToLower(strings.TrimSpace(t))
	if i := strings.IndexAny(t, " \t\n"); i >= 0 {
		t = t[:i]
	}
	switch t {
	case "b", "strong", "i", "em", "u", "ins", "s", "del", "strike", "mark", "sup", "sub", "kbd", "code", "br", "span", "font":
		return t, closing, true
	}
	return "", false, false
}

func isASCIIPunct(c byte) bool {
	return c >= '!' && c <= '/' || c >= ':' && c <= '@' || c >= '[' && c <= '`' || c >= '{' && c <= '~'
}

// texFallback shows TeX that could not be typeset as readable text.
func texFallback(tex string) string {
	return strings.TrimSpace(tex)
}

// display is a leaf's display: its text, pieces and spans.
type display struct {
	text       string
	pieces     []piece
	codeBoxes  []inlineCodeBox
	hasObjects bool
}

type inlineCodeBox struct {
	range_ ui.TextInputRange
	padY   float32
	size   float32
}

func (b *builder) display() display {
	return display{text: b.text.String(), pieces: b.pieces, codeBoxes: b.codeBoxes, hasObjects: b.hasObjects}
}

func (d *display) MappedPieceCount() int { return len(d.pieces) }

func (d *display) MappedPieceAt(index int) render.MappedPiece {
	if d == nil || index < 0 || index >= len(d.pieces) {
		return render.MappedPiece{}
	}
	piece := d.pieces[index]
	kind := render.MappingText
	switch piece.kind {
	case pAtom:
		kind = render.MappingAtom
	case pDeco:
		kind = render.MappingDecoration
	}
	return render.MappedPiece{
		Kind: kind, SourceStart: piece.s0, SourceEnd: piece.s1,
		DisplayStart: piece.d0, DisplayEnd: piece.d1, Text: piece.text,
	}
}

// ensure gives an empty display a piece at the content's start, the one
// place the caret can be.
func (b *builder) ensure(at int) {
	if len(b.pieces) == 0 {
		b.add(piece{kind: pText, s0: at - b.base, s1: at - b.base})
	}
}

// ---------------------------------------------------------------------------
// Mapping between the display and the source

// srcToDisp returns the display offset of the source offset rel (relative
// to the leaf), and whether the caret can be there: in a text piece, or at
// the edge of an atom.
func (d *display) srcToDisp(rel int) (int, bool) {
	return render.SourceToDisplay(d, rel)
}

// dispToSrc returns the source offset (relative to the leaf) of display
// offset u: of the smallest candidate when several pieces meet there with
// hidden syntax between them and up is set, else of the largest.
func (d *display) dispToSrc(u int, up bool) int {
	return render.DisplayToSource(d, u, up)
}

// stops returns the source offsets (relative) the caret can take in the
// display, in order.
func (d *display) stops() []int {
	return render.CaretStops(d)
}

// plainText returns the text of inlines, as syntax.IncrementalPlainText does. When a
// Text inline is the parsed source as written, it reads from the editor's
// source so inline masking and source-preserving display stay in step.
func (e *Editor) plainText(ins []syntax.IncrementalInline) string {
	parsed := e.p.Parser().Source()
	marks := inlineblock.AllHighlightRanges(e.Source(), ins, 0, len(ins))
	var b strings.Builder
	for k := range ins {
		switch in := &ins[k]; in.Kind {
		case syntax.IncrementalText:
			if in.End <= len(parsed) && in.End <= len(e.Source()) && in.Text == parsed[in.Start:in.End] {
				// The text as written, but for its ==s of highlight.
				at := in.Start
				for _, m := range marks {
					if m.Offset >= in.Start && m.Offset < in.End {
						b.WriteString(e.Source()[at:m.Offset])
						at = m.Offset + 2
					}
				}
				b.WriteString(e.Source()[at:in.End])
			} else {
				b.WriteString(in.Text)
			}
		case syntax.IncrementalCode, syntax.IncrementalHTML, syntax.IncrementalMath:
			b.WriteString(in.Text)
		case syntax.IncrementalSoftBreak, syntax.IncrementalLineBreak:
			b.WriteByte(' ')
		case syntax.IncrementalFootnoteRef:
			b.WriteString("[^" + in.Text + "]")
		}
	}
	return b.String()
}

// rawRange replaces only the editing session's source interval. The parser
// may no longer recognize it as math; surrounding inline projections survive.
func (b *builder) rawRange(start, end int, st istyle) {
	old := b.pieces
	b.pieces = nil
	b.text.Reset()
	b.u16 = 0
	s, z := start-b.base, end-b.base
	inserted := false
	emit := func() {
		if !inserted {
			b.mathSource(start, end, st)
			inserted = true
		}
	}
	for _, p := range old {
		if p.s1 <= s {
			b.add(p)
			continue
		}
		if p.s0 >= z {
			emit()
			b.add(p)
			continue
		}
		if p.kind == pText && p.s0 < s {
			left := p
			left.s1 = s
			left.text = p.text[:s-p.s0]
			b.add(left)
		}
		emit()
		if p.kind == pText && p.s1 > z {
			right := p
			right.s0 = z
			right.text = p.text[z-p.s0:]
			b.add(right)
		}
	}
	emit()
}

// mathSource uses the same source styling for parsed and incomplete formulas.
func (b *builder) mathSource(start, end int, st istyle) {
	content := inlineblock.MathContentBounds(b.src[start:end])
	inner := st
	inner.code = true
	inner.codeJoined = true
	boxStart := b.u16
	b.codeMarker(start, start+content.Start, st)
	tex := b.src[start+content.Start : start+content.End]
	at := 0
	for _, tok := range syntax.HighlightTeXSource(tex) {
		tokStart, tokEnd := max(0, tok.Start), min(len(tex), tok.End)
		if tokEnd <= tokStart || tokStart < at {
			continue
		}
		b.textRun(start+content.Start+at, start+content.Start+tokStart, inner)
		tokenStyle := inner
		paletteKind := mathTokenKind(tok.Kind)
		if color := b.e.lk.code.TokenColor(paletteKind); color.A != 0 {
			tokenStyle.color = color
		}
		ts := b.e.lk.code.Tokens[paletteKind]
		tokenStyle.bold = ts.Bold
		tokenStyle.italic = ts.Italic
		b.textRun(start+content.Start+tokStart, start+content.Start+tokEnd, tokenStyle)
		at = tokEnd
	}
	b.textRun(start+content.Start+at, start+content.End, inner)
	b.codeMarker(start+content.End, end, st)
	b.codeBoxes = append(b.codeBoxes, inlineCodeBox{
		range_: ui.TextInputRange{Start: boxStart, End: b.u16},
		padY:   b.fontSize * 0.1,
		size:   b.fontSize * 0.875,
	})
}

// mathTokenKind explicitly adapts Markdown's neutral TeX token vocabulary to
// MyGo's editor palette. The enums are intentionally unrelated and must not
// be converted by numeric cast.
func mathTokenKind(kind syntax.SourceTokenKind) uieditor.TokenKind {
	switch kind {
	case syntax.SourceTokenKeyword:
		return uieditor.TokenKeyword
	case syntax.SourceTokenType:
		return uieditor.TokenType
	case syntax.SourceTokenFunction:
		return uieditor.TokenFunction
	case syntax.SourceTokenVariable:
		return uieditor.TokenVariable
	case syntax.SourceTokenNumber:
		return uieditor.TokenNumber
	case syntax.SourceTokenString:
		return uieditor.TokenString
	case syntax.SourceTokenEscape:
		return uieditor.TokenEscape
	case syntax.SourceTokenComment:
		return uieditor.TokenComment
	case syntax.SourceTokenOperator:
		return uieditor.TokenOperator
	case syntax.SourceTokenPunctuation:
		return uieditor.TokenPunctuation
	default:
		return uieditor.TokenText
	}
}
