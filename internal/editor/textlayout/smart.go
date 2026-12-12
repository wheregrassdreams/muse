// Package textlayout adds bounded paragraph optimization to native text layouts.
// It never inserts characters: all line ranges retain the original UTF-16 indices.
package textlayout

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"
	knuth "github.com/tdewolff/canvas/text"
)

// ShapeObserver, when set, sees every native shaping call this package makes.
// Tests use it to prove that scrolling never shapes a paragraph twice; it is
// nil in the app, where its check costs nothing.
var ShapeObserver func(spans []ui.Span, shape ui.TextShape)

// disableFastLane is a test seam: the tests compare the fast lane's geometry
// with the smart path's, which a fast-lane result would hide.
var disableFastLane bool

// TODO(mygo 1.0): ui.TextLayout is gone: lay text out with ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and paint it with p.Text(l, x, y, color)
func shapeNative(spans []ui.Span, font ui.Font, shape ui.TextShape) *ui.TextLayout {
	if ShapeObserver != nil {
		ShapeObserver(spans, shape)
	}
	// TODO(mygo 1.0): ui.ShapeRichTextWith takes style attributes in place of a ui.Font in 1.0: s.Of(s.Font(family), s.FontSize(size), s.FontWeight(weight), s.Italic(…), s.FontFeatures(…), s.LineHeight(…))
	return ui.ShapeRichTextWith(spans, font, shape)
}

// Shape keeps native shaping, with optional Knuth-Plass paragraph breaks and
// bounded glue adjustment. Unsupported/oversized paragraphs use native wrapping.
func Shape(spans []ui.Span, font ui.Font, shape ui.TextShape, smart bool) *Layout {
	// TODO(mygo 1.0): ui.TextLayout is gone: lay text out with ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and paint it with p.Text(l, x, y, color)
	var base *ui.TextLayout
	native := func() *Layout {
		if base == nil {
			base = shapeNative(spans, font, shape)
		}
		return &Layout{TextLayout: base}
	}
	if !smart || shape.Width <= 0 || shape.Align != style.Start || shape.Direction == ui.RightToLeft {
		return native()
	}
	// Reject oversized paragraphs before copying their text or allocating a
	// rune slice. The Knuth-Plass path is bounded to 4096 runes; paragraphs
	// beyond that limit already use the native layout above.
	runeCount, ok := boundedRuneCount(spans, 4096)
	if !ok {
		return native()
	}
	textString := ""
	if len(spans) == 1 {
		textString = spans[0].Text
	} else {
		var text strings.Builder
		for _, sp := range spans {
			text.WriteString(sp.Text)
		}
		textString = text.String()
	}
	runes := []rune(textString)
	// Bound the quadratic search of potential line breaks.
	if runeCount < 2 {
		return native()
	}
	for _, r := range runes {
		// Hard breaks and bidi paragraphs stay entirely on the native path.
		if r == '\r' || r == '\t' || r == '\u2028' || r == '\u2029' || unicode.In(r, unicode.Arabic, unicode.Hebrew) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return native()
		}
	}
	units := make([]int, len(runes)+1)
	for i, r := range runes {
		units[i+1] = units[i] + utf16.RuneLen(r)
	}
	plain := plainLatinRunes(runes)
	if strings.ContainsRune(textString, '\n') {
		out := native()
		// Fast lane: plain Latin prose whose source lines each fit the column.
		// Smart typography wraps every source line on its own; when no source
		// line needs a second break, that is exactly one native layout of the
		// whole paragraph. A source line that wraps stays on the smart path,
		// where its Knuth-Plass break can differ from native wrapping.
		if plain && nativeKeepsSourceLines(out, runes, units) {
			return out
		}
		start := 0
		for _, part := range strings.Split(textString, "\n") {
			end := start + utf16Length(part)
			chunk := Shape(sliceSpans(spans, start, end, nil), font, shape, true)
			if len(chunk.segments) == 0 {
				out.segments = append(out.segments, segment{layout: chunk, start: start, end: end, y: out.height})
			} else {
				for _, seg := range chunk.segments {
					seg.start, seg.end, seg.y = seg.start+start, seg.end+start, seg.y+out.height
					out.segments = append(out.segments, seg)
				}
			}
			w, h := chunk.Size()
			out.width, out.height = max(out.width, w), out.height+h
			start = end + 1
		}
		return out
	}
	em := font.Size
	if em <= 0 {
		em = 16
	}
	// Fast lane, first try: shape the paragraph justified natively. A justified
	// layout is the same geometry the smart path builds line by line when its
	// Knuth-Plass breaks agree; measuring the tokens from that one layout keeps
	// a plain paragraph at a single shaping call.
	var just *ui.TextLayout
	if plain && !disableFastLane {
		just = shapeNative(spans, font, ui.TextShape{Width: shape.Width, Justify: true})
		if fast, ok := justifiedFromLayout(just, runes, units, spans, em, shape.Width); ok {
			return fast
		}
		// One line fits: the justified layout is the unwrapped measurement.
		if len(just.Lines()) <= 1 {
			return &Layout{TextLayout: just}
		}
	}
	measure := shapeNative(spans, font, ui.TextShape{})
	measureLines := measure.Lines()
	if len(measureLines) != 1 || measureLines[0].RTL {
		return native()
	}
	var compressed map[int]float32
	if !plain {
		// Plain Latin prose has no CJK punctuation to compress; skipping the
		// per-rune scan keeps the common paragraph cheap.
		compressed = make(map[int]float32)
		addPunctuationCompression(compressed, runes, units, spans, 0, len(runes), measure, em)
	}
	measureWidth, _ := measure.Size()
	if measureWidth <= shape.Width {
		// Smart segments supply all wrapped geometry. Keep the unwrapped native
		// layout only for source grapheme boundaries; shaping a second wrapped
		// layout here would be discarded by Lines, CaretAt, and the other
		// segment methods below.
		if just != nil {
			return &Layout{TextLayout: just}
		}
		return trackedLine(measure, compressed, spans)
	}
	tokens, breaks, ends, ok := paragraphBreaks(runes, units, spans, measure, em, shape.Width)
	if !ok {
		return native()
	}
	// Fast lane, second try: when the token reconstruction could not read the
	// justified layout, the measure gives the exact tokens the smart path
	// itself uses. The justified layout is already shaped; only its breaks and
	// glue capacities are checked here.
	if plain && just != nil {
		if fast, ok := justifiedFrom(just, runes, units, tokens, breaks, ends, shape.Width); ok {
			return fast
		}
	}
	out := &Layout{TextLayout: measure}
	start := 0
	for i, br := range breaks {
		if br.Position < 0 || br.Position >= len(ends) {
			return native()
		}
		end := ends[br.Position]
		if end <= start {
			return native()
		}
		trim := end
		for trim > start && unicode.IsSpace(runes[trim-1]) {
			trim--
		}
		lineSpans := sliceSpans(spans, units[start], units[end], nil)
		line := trackedLine(shapeNative(lineSpans, font, ui.TextShape{}), relativeGaps(compressed, units[start], units[end]), lineSpans)
		contentWidth := line.Caret(units[trim]-units[start]).X - line.Caret(0).X
		// Each chosen line is reshaped in context, rather than assuming that
		// widths measured in the whole paragraph are additive (kerning/padding).
		if contentWidth > shape.Width+0.5 {
			return native()
		}
		if i < len(breaks)-1 {
			extra := shape.Width - contentWidth
			positive, capacity := lineGaps(tokens, runes, units, start, trim)
			gaps := justifiedGaps(positive, capacity, extra)
			lineSpans = sliceSpans(spans, units[start], units[end], gaps)
			line = trackedLine(shapeNative(lineSpans, font, ui.TextShape{}), relativeGaps(compressed, units[start], units[end]), lineSpans)
			adjustedWidth := line.Caret(units[trim]-units[start]).X - line.Caret(0).X
			if adjustedWidth > shape.Width+0.5 {
				// Native shaping is not perfectly additive. If the scaled glue
				// still overfills after reshaping, keep this line ragged.
				line = trackedLine(shapeNative(sliceSpans(spans, units[start], units[end], nil), font, ui.TextShape{}), relativeGaps(compressed, units[start], units[end]), lineSpans)
			}
		}
		_, h := line.Size()
		out.segments = append(out.segments, segment{layout: line, start: units[start], end: units[end], y: out.height})
		out.height += h
		w, _ := line.Size()
		out.width = max(out.width, w)
		start = end
	}
	if start != len(runes) {
		return native()
	}
	return out
}

// TODO(mygo 1.0): ui.TextLayout is gone: lay text out with ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and paint it with p.Text(l, x, y, color)
// paragraphBreaks builds the Knuth-Plass items of an unwrapped paragraph and
// solves them for width. The fast and smart lanes share this decision, so a
// fast-lane paragraph is accepted only when its breaks are exactly these.
func paragraphBreaks(runes []rune, units []int, spans []ui.Span, measure *ui.TextLayout, em, width float32) (tokens []paragraphToken, breaks []knuth.Break, ends []int, ok bool) {
	tokens = paragraphTokens(runes, units, spans, measure, em)
	return breakTokens(tokens, runes, em, width)
}

// breakTokens solves the Knuth-Plass break decision for measured tokens. Both
// lanes use it, so a fast-lane paragraph is accepted only when its breaks are
// exactly the smart path's.
func breakTokens(tokens []paragraphToken, runes []rune, em, width float32) ([]paragraphToken, []knuth.Break, []int, bool) {
	if len(tokens) < 2 || len(tokens) > 512 {
		return nil, nil, nil, false
	}
	// Keep a short tail together so an isolated character or tiny code
	// fragment cannot become the final line. This is a box constraint,
	// not inserted whitespace or a forced source break.
	tail, tailWidth := len(tokens)-1, tokens[len(tokens)-1].width
	for tail > 1 && tailWidth < min(em*6, width*0.25) {
		tail--
		tailWidth += tokens[tail].width + tokens[tail].space
	}
	if tail < len(tokens)-1 {
		last := tokens[len(tokens)-1]
		last.start, last.width = tokens[tail].start, tailWidth
		tokens = append(tokens[:tail], last)
	}
	items := make(knuth.Items, 0, 6*len(tokens)+2)
	ends := make([]int, 0, cap(items))
	for i, token := range tokens {
		items = append(items, knuth.Box(float64(token.width)))
		ends = append(ends, token.end)
		if i < len(tokens)-1 {
			// A penalized ragged-right option prevents the solver's emergency
			// overfull lines when bounded interword glue cannot fill the width.
			// Opposing glue cancels inside a line; only at this penalty is
			// there extra right-side room. Zero-width CJK glue otherwise isn't
			// a legal breakpoint in Canvas's Knuth-Plass implementation.
			items = append(items, knuth.Glue(0, float64(em*3), 0), knuth.Penalty(0, 40, false), knuth.Glue(0, -float64(em*3), 0))
			ends = append(ends, token.end, token.end, token.end)
			items = append(items, knuth.Glue(float64(token.space), float64(token.stretch), float64(token.shrink)))
			ends = append(ends, token.end)
		}
	}
	items = append(items, knuth.Glue(0, math.Inf(1), 0), knuth.Penalty(0, -knuth.Infinity, true))
	ends = append(ends, len(runes), len(runes))
	// Glue capacities already encode the maximum acceptable adjustment.
	breaks := knuth.KnuthLinebreak(items, float64(width), 1, 0)
	if len(breaks) < 2 {
		return nil, nil, nil, false
	}
	return tokens, breaks, ends, true
}

// plainLatinRunes reports whether the paragraph is plain Latin prose: the
// scripts and punctuation smart typography treats differently (CJK break
// opportunities and punctuation compression, bidi controls) are absent.
func plainLatinRunes(runes []rune) bool {
	for _, r := range runes {
		switch {
		case r < 0x80:
		case r == '\u3000':
			return false
		case unicode.Is(unicode.Latin, r), unicode.Is(unicode.M, r), unicode.Is(unicode.Zs, r):
		case strings.ContainsRune("–—‘’“”…•·", r):
		default:
			return false
		}
	}
	return true
}

// nativeKeepsSourceLines reports whether a native layout of a paragraph with
// source newlines breaks exactly where the source does: every line but the
// last ends at a newline, so no source line needed a second break. Such a
// layout is already the geometry the smart path's per-line wrapping produces.
func nativeKeepsSourceLines(l *Layout, runes []rune, units []int) bool {
	if len(runes) == 0 || runes[0] == '\n' || runes[len(runes)-1] == '\n' {
		return false
	}
	for i := 1; i < len(runes); i++ {
		if runes[i] == '\n' && runes[i-1] == '\n' {
			return false
		}
	}
	lines := l.Lines()
	if len(lines) == 0 || lines[0].Start != 0 {
		return false
	}
	for i := 0; i+1 < len(lines); i++ {
		idx := sort.SearchInts(units, lines[i].End)
		for idx < len(runes) && runes[idx] != '\n' && unicode.IsSpace(runes[idx]) {
			idx++
		}
		if idx >= len(runes) || runes[idx] != '\n' || lines[i+1].Start != units[idx]+1 {
			return false
		}
	}
	return true
}

// TODO(mygo 1.0): ui.TextLayout is gone: lay text out with ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and paint it with p.Text(l, x, y, color)
// justifiedFromLayout reconstructs the paragraph's tokens from one justified
// native layout and accepts it when the smart path would build the same
// geometry. Justification only widens the spaces, so a word's advance is the
// same one the unwrapped measure gives; the last line is never justified and
// supplies the natural space width. A paragraph accepted here costs one
// shaping call instead of one per line.
func justifiedFromLayout(l *ui.TextLayout, runes []rune, units []int, spans []ui.Span, em, width float32) (*Layout, bool) {
	lines := l.Lines()
	if len(lines) < 2 {
		return nil, false
	}
	tokens, ok := justifiedTokens(l, lines, runes, units, spans)
	if !ok {
		return nil, false
	}
	tokens, breaks, ends, ok := breakTokens(tokens, runes, em, width)
	if !ok {
		return nil, false
	}
	return justifiedFrom(l, runes, units, tokens, breaks, ends, width)
}

// TODO(mygo 1.0): ui.TextLayout is gone: lay text out with ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and paint it with p.Text(l, x, y, color)
// justifiedFrom accepts a justified layout when its breaks and glue are the
// smart path's for the given tokens.
func justifiedFrom(l *ui.TextLayout, runes []rune, units []int, tokens []paragraphToken, breaks []knuth.Break, ends []int, width float32) (*Layout, bool) {
	lines := l.Lines()
	if len(lines) != len(breaks) {
		return nil, false
	}
	start := 0
	for i, br := range breaks {
		if br.Position < 0 || br.Position >= len(ends) {
			return nil, false
		}
		end := ends[br.Position]
		if end <= start {
			return nil, false
		}
		if lines[i].Start != units[start] || lines[i].End != units[end] {
			return nil, false
		}
		trim := end
		for trim > start && unicode.IsSpace(runes[trim-1]) {
			trim--
		}
		if i < len(breaks)-1 {
			// Smart glue is bounded: a line is justified only while the
			// shortfall fits its stretch, and left ragged otherwise. Native
			// justification always fills, so keep a margin at that bound and
			// let a borderline line take the smart path.
			ragged := lineRagged(tokens, start, trim)
			if ragged < 0 {
				return nil, false
			}
			positive, capacity := lineGaps(tokens, runes, units, start, trim)
			extra := width - ragged
			if capacity <= 0 || extra <= 0 || extra > capacity*0.95 {
				return nil, false
			}
			if got := l.Caret(units[trim]).X - l.Caret(units[start]).X; got < width-0.5 || got > width+0.5 {
				return nil, false
			}
			// Native justification distributes the shortfall its own way.
			// Compare the position it gave every token with the position the
			// smart path's glue produces, and keep the common case only when
			// they agree to a hundredth of a pixel.
			gaps := justifiedGaps(positive, capacity, extra)
			expected := l.Caret(units[start]).X
			for _, t := range tokens {
				if t.start < start || t.start >= trim {
					continue
				}
				if got := l.Caret(units[t.start]).X; got < expected-0.05 || got > expected+0.05 {
					return nil, false
				}
				expected += t.width
				if t.end < trim {
					expected += t.space
					for u := t.trim; u < t.end; u++ {
						expected += gaps[units[u]]
					}
				}
			}
		}
		start = end
	}
	if start != len(runes) {
		return nil, false
	}
	return &Layout{TextLayout: l}, true
}

// lineRagged returns the natural width of a line's tokens and internal
// spaces, or -1 when the line cuts a token's trailing whitespace.
func lineRagged(tokens []paragraphToken, start, trim int) float32 {
	var w float32
	for _, t := range tokens {
		if t.start < start || t.start >= trim {
			continue
		}
		if t.trim > trim {
			return -1
		}
		w += t.width
		if t.end < trim {
			w += t.space
		}
	}
	return w
}

// TODO(mygo 1.0): ui.TextLayout is gone: lay text out with ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and paint it with p.Text(l, x, y, color)
// TODO(mygo 1.0): ui.TextLine is gone: lay text out with ui.ShapeText and read its Lines
// justifiedTokens measures paragraph tokens from an already shaped justified
// layout. It reports false for anything the layout cannot answer exactly: a
// token split by a line break, or a space whose natural width no unjustified
// space on the last line supplies.
func justifiedTokens(l *ui.TextLayout, lines []ui.TextLine, runes []rune, units []int, spans []ui.Span) ([]paragraphToken, bool) {
	ends := spanUnitEnds(spans)
	lineAt := func(unit int, upstream bool) int {
		i := sort.Search(len(lines), func(i int) bool { return lines[i].Start > unit }) - 1
		if i < 0 || unit > lines[i].End {
			return -1
		}
		if unit == lines[i].End && i+1 < len(lines) && lines[i+1].Start == unit {
			if upstream {
				return i
			}
			return i + 1
		}
		return i
	}
	x := func(runeIdx int, upstream bool) (float32, bool) {
		unit := units[runeIdx]
		i := lineAt(unit, upstream)
		if i < 0 || unit < lines[i].Start || unit > lines[i].End {
			return 0, false
		}
		aff := ui.TextDownstream
		if upstream {
			aff = ui.TextUpstream
		}
		return l.CaretAt(ui.TextCaretPosition{Index: unit, Affinity: aff}).X, true
	}
	// The last line is never justified: its spaces are natural, and give the
	// width of the same span's spaces where they were widened elsewhere.
	spaceOfSpan := map[int]float32{}
	last := lines[len(lines)-1]
	for i := 0; i+1 < len(runes); i++ {
		if units[i] < last.Start || units[i] >= last.End || !unicode.IsSpace(runes[i]) {
			continue
		}
		a, ok1 := x(i, false)
		b, ok2 := x(i+1, true)
		if !ok1 || !ok2 || b <= a {
			continue
		}
		spaceOfSpan[spanIndexAt(ends, units[i])] = b - a
	}
	var seg segmenter.Segmenter
	seg.Init(runes)
	iter := seg.LineIterator()
	start := 0
	var out []paragraphToken
	for iter.Next() {
		part := iter.Line()
		end := part.Offset + len(part.Text)
		if end < len(runes) && protectedBoundaryAt(spans, ends, units[end]) {
			continue
		}
		trim := end
		for trim > start && unicode.IsSpace(runes[trim-1]) {
			trim--
		}
		if trim <= start || lineAt(units[start], false) != lineAt(units[trim], true) {
			return nil, false
		}
		x0, ok0 := x(start, false)
		x1, ok1 := x(trim, true)
		if !ok0 || !ok1 || x1 < x0 {
			return nil, false
		}
		var space float32
		if trim < end {
			for i := trim; i < end; i++ {
				w, ok := spaceOfSpan[spanIndexAt(ends, units[i])]
				if !ok {
					return nil, false
				}
				space += w
			}
		}
		token := paragraphToken{start: start, end: end, trim: trim, width: x1 - x0, space: space}
		if trim < end {
			token.stretch = space * 0.5 // no glyph compression
		}
		out = append(out, token)
		start = end
	}
	return out, true
}

// spanIndexAt returns the index of the span holding the UTF-16 unit.
func spanIndexAt(ends []int, unit int) int {
	i := sort.Search(len(ends), func(i int) bool { return ends[i] > unit })
	if i >= len(ends) {
		return len(ends) - 1
	}
	return i
}

// boundedRuneCount stops as soon as the smart-layout limit is exceeded, so
// huge source blocks cost only a short scan before falling back to native
// wrapping. DecodeRune matches the replacement-rune behavior of []rune for
// malformed UTF-8.
func boundedRuneCount(spans []ui.Span, limit int) (int, bool) {
	n := 0
	for _, span := range spans {
		text := span.Text
		for len(text) > 0 {
			_, size := utf8.DecodeRuneInString(text)
			text = text[size:]
			n++
			if n > limit {
				return n, false
			}
		}
	}
	return n, true
}

type paragraphToken struct {
	start, end, trim              int // rune offsets
	width, space, stretch, shrink float32
}

// TODO(mygo 1.0): ui.TextLayout is gone: lay text out with ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and paint it with p.Text(l, x, y, color)
func paragraphTokens(runes []rune, units []int, spans []ui.Span, measure *ui.TextLayout, em float32) []paragraphToken {
	ends := spanUnitEnds(spans)
	var seg segmenter.Segmenter
	seg.Init(runes)
	iter := seg.LineIterator()
	start := 0
	var out []paragraphToken
	for iter.Next() {
		part := iter.Line()
		end := part.Offset + len(part.Text)
		if end < len(runes) && protectedBoundaryAt(spans, ends, units[end]) {
			continue
		}
		trim := end
		for trim > start && unicode.IsSpace(runes[trim-1]) {
			trim--
		}
		x0, x1, x2 := measure.Caret(units[start]).X, measure.Caret(units[trim]).X, measure.Caret(units[end]).X
		if x1 < x0 || x2 < x1 {
			return nil
		}
		token := paragraphToken{start: start, end: end, trim: trim, width: x1 - x0, space: x2 - x1}
		if trim < end {
			token.stretch, token.shrink = token.space*0.5, 0 // no glyph compression
		} else if end > start && unicode.In(runes[end-1], unicode.Han, unicode.Hiragana, unicode.Katakana) {
			token.stretch = em * 0.12
			if punctuationAdjacent(runes, end-1) {
				// Keep punctuation from becoming a conspicuous expansion point.
				token.stretch = em * 0.025
			}
		}
		out = append(out, token)
		start = end
	}
	return out
}

// spanUnitEnds returns the UTF-16 end of each span, measured once per
// paragraph: protectedBoundaryAt would otherwise re-measure every span for
// every line opportunity.
func spanUnitEnds(spans []ui.Span) []int {
	ends := make([]int, len(spans))
	at := 0
	for i, sp := range spans {
		at += utf16Length(sp.Text)
		ends[i] = at
	}
	return ends
}

// Inline code/object spans are kept whole. Line opportunities otherwise come
// from Unicode UAX #14, including CJK punctuation and grapheme constraints.
func protectedBoundaryAt(spans []ui.Span, ends []int, unit int) bool {
	start := 0
	for i, sp := range spans {
		end := ends[i]
		shortStyle := end-start <= 16 && (sp.Weight >= 600 || sp.Italic || sp.Strikethrough || sp.Underline)
		if start < unit && unit < end && (sp.Font != "" || sp.ObjectWidth != 0 || shortStyle) {
			return true
		}
		start = end
	}
	return false
}

func lineGaps(tokens []paragraphToken, runes []rune, units []int, start, trim int) (map[int]float32, float32) {
	gaps := make(map[int]float32)
	var capacity float32
	for _, token := range tokens {
		if token.start < start || token.end >= trim || token.stretch <= 0 {
			continue
		}
		if token.trim < token.end {
			count := token.end - token.trim
			for i := token.trim; i < token.end; i++ {
				stretch := token.stretch
				if spaceNearCJKPunctuation(runes, i) {
					stretch = 0 // preserve authored spaces at their natural width
				}
				gaps[units[i]] = stretch / float32(count)
				capacity += stretch / float32(count)
			}
		} else {
			stretch := token.stretch
			if punctuationAdjacent(runes, token.end-1) || punctuationAdjacent(runes, token.end) {
				stretch *= 0.25
			}
			gaps[units[token.end-1]] += stretch
			capacity += stretch
		}
	}
	return gaps, capacity
}

func justifiedGaps(positive map[int]float32, capacity, extra float32) map[int]float32 {
	if capacity <= 0 || extra <= 0 || extra > capacity {
		return make(map[int]float32)
	}
	gaps := make(map[int]float32, len(positive))
	for index, weight := range positive {
		if weight > 0 {
			gaps[index] = weight * extra / capacity
		}
	}
	return gaps
}

// TODO(mygo 1.0): ui.TextLayout is gone: lay text out with ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and paint it with p.Text(l, x, y, color)
func addPunctuationCompression(gaps map[int]float32, runes []rune, units []int, spans []ui.Span, start, trim int, measure *ui.TextLayout, em float32) {
	for i := start; i < trim; i++ {
		if !plainSpanAt(spans, units[i]) || (i+1 < trim && !plainSpanAt(spans, units[i+1])) {
			continue
		}
		fraction := float32(0)
		if i+1 < trim {
			fraction = punctuationPairCompression(runes[i], runes[i+1])
		}
		if isOpeningPunctuation(runes[i]) && i+1 < trim && isCJK(runes[i+1]) {
			fraction = max(fraction, .2)
		}
		if isClosingPunctuation(runes[i]) && i > 0 && isCJK(runes[i-1]) {
			fraction = max(fraction, .2)
		}
		if fraction == 0 {
			continue
		}
		advance := measure.Caret(units[i+1]).X - measure.Caret(units[i]).X
		// Reclaim fullwidth bracket outer sidebearings and redundant space
		// between punctuation. Keep at least 70% of native advance; never squeeze
		// letters, code, authored spaces or ASCII punctuation.
		amount := min(em*fraction, max(0, advance*0.3))
		if amount > 0 {
			gaps[units[i]] -= amount
		}
	}
}

func plainSpanAt(spans []ui.Span, unit int) bool {
	at := 0
	for _, sp := range spans {
		end := at + utf16Length(sp.Text)
		if at <= unit && unit < end {
			return sp.Font == "" && sp.ObjectWidth == 0 && sp.LetterSpacing == 0 && sp.Weight == 0 && !sp.Italic && !sp.Underline && !sp.WavyUnderline && !sp.DottedUnderline && !sp.Strikethrough && sp.BaselineShift == 0
		}
		at = end
	}
	return false
}

func spaceNearCJKPunctuation(runes []rune, i int) bool {
	if i < 0 || i >= len(runes) || !unicode.IsSpace(runes[i]) {
		return false
	}
	left, right := i-1, i+1
	for left >= 0 && unicode.IsSpace(runes[left]) {
		left--
	}
	for right < len(runes) && unicode.IsSpace(runes[right]) {
		right++
	}
	return left >= 0 && isCJKPunctuation(runes[left]) || right < len(runes) && isCJKPunctuation(runes[right])
}

func punctuationAdjacent(runes []rune, i int) bool {
	if i < 0 || i >= len(runes) {
		return false
	}
	if isCJKPunctuation(runes[i]) {
		return i > 0 && isCJK(runes[i-1]) || i+1 < len(runes) && isCJK(runes[i+1])
	}
	return isCJK(runes[i]) && (i > 0 && isCJKPunctuation(runes[i-1]) || i+1 < len(runes) && isCJKPunctuation(runes[i+1]))
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

func isCJKPunctuation(r rune) bool {
	return strings.ContainsRune("，。；：、！？（）［］【】｛｝〈〉《》「」『』〔〕〝〟", r)
}

// Opening marks are right-aligned and closing/separating marks left-aligned
// in CJK fonts. Adjacent marks otherwise accumulate full sidebearings.
func isOpeningPunctuation(r rune) bool {
	return strings.ContainsRune("（［【｛〈《「『〔〝", r)
}
func isClosingPunctuation(r rune) bool {
	return strings.ContainsRune("）］】｝〉》」』〕〟", r)
}

func punctuationPairCompression(left, right rune) float32 {
	closing := isClosingPunctuation(left)
	separator := strings.ContainsRune("，。；：、！？", left)
	if (closing || separator) && isOpeningPunctuation(right) {
		return .25
	}
	if closing && strings.ContainsRune("，。；：、！？）］】｝〉》」』〕〟", right) {
		return .1
	}
	return 0
}

func utf16Length(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// sliceSpans preserves every native style and object metric. Glue changes only
// the advance of selected whitespace/Han characters, never source characters.
func sliceSpans(spans []ui.Span, from, to int, gaps map[int]float32) []ui.Span {
	var out []ui.Span
	at := 0
	for _, sp := range spans {
		var run strings.Builder
		flush := func() {
			if run.Len() > 0 {
				copy := sp
				copy.Text = run.String()
				out = append(out, copy)
				run.Reset()
			}
		}
		for _, r := range sp.Text {
			n := utf16.RuneLen(r)
			if at >= from && at+n <= to {
				if gap, ok := gaps[at]; ok {
					flush()
					copy := sp
					copy.Text = string(r)
					copy.LetterSpacing += gap
					out = append(out, copy)
				} else {
					run.WriteRune(r)
				}
			}
			at += n
		}
		flush()
		if at >= to {
			break
		}
	}
	return out
}
