package textlayout

import (
	"slices"
	"unicode/utf16"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"
)

// Font is the font Shape and Cache lay text out in. It carries the
// pre-1.0 ui.Font fields the editor used, including LineHeight, which v1
// moved to style attributes.
type Font struct {
	Family   string
	Size     float32
	Weight   int
	Italic   bool
	Features string
	Lang     string
	// LineHeight is the height of a line as a multiple of Size, as
	// style.LineHeight takes it. 0 keeps the font's own.
	LineHeight float32
	// Thicken and Antialiased are retained for source compatibility; the
	// v1 rich-text shaper does not take them.
	Thicken     bool
	Antialiased bool
}

// styleAttrs returns the style attributes of f for the v1 shaper.
func (f Font) styleAttrs() style.Attr {
	attrs := make([]style.Attr, 0, 5)
	if f.Family != "" {
		attrs = append(attrs, style.Font(f.Family))
	}
	if f.Size > 0 {
		attrs = append(attrs, style.FontSize(f.Size))
	}
	if f.Weight != 0 {
		attrs = append(attrs, style.FontWeight(f.Weight))
	}
	if f.Italic {
		attrs = append(attrs, style.Italic(true))
	}
	if f.Features != "" {
		attrs = append(attrs, style.FontFeatures(f.Features))
	}
	if f.LineHeight != 0 {
		attrs = append(attrs, style.LineHeight(f.LineHeight))
	}
	return style.Of(attrs...)
}

// Metrics returns the font's vertical metrics, in DIPs, as ui.Font does.
// LineHeight takes no part in them.
func (f Font) Metrics() ui.FontMetrics {
	return ui.Font{Family: f.Family, Size: f.Size, Weight: f.Weight, Italic: f.Italic,
		Features: f.Features, Lang: f.Lang, Thicken: f.Thicken, Antialiased: f.Antialiased}.Metrics()
}

// TextLine is a line of a Layout, in DIPs from the layout's top-left
// corner and in UTF-16 offsets, as its other methods take them.
type TextLine struct {
	// Rect is the line's box: X includes the alignment and the indent,
	// and W the whitespace ending the line, which the layout keeps.
	Rect ui.Rect
	// Baseline is the y of the line's baseline; Ascent and Descent how
	// far its fonts and objects reach above and below it.
	Baseline, Ascent, Descent float32
	// Start and End are the offsets of the text the line holds: a newline
	// ending it is not included, and End is the next line's Start when the
	// line wraps.
	Start, End int
	// RTL reports a line of a paragraph reading right to left.
	RTL bool
}

// TextObject is an inline object of a Layout (Span.ObjectWidth): the
// UTF-16 offset of its object replacement character, and its box,
// standing on its line's baseline, ObjectDescent of it below, or as far
// off it as its span's BaselineShift.
type TextObject struct {
	Index int
	Rect  ui.Rect
}

// native is a v1 shaped text layout and the geometry the package needs.
// The v1 layout type lives in the mygo module's internal/text package, so
// it cannot be named here: shapeNative copies what it exposes and keeps
// method calls in closures that still see the inferred type.
type native struct {
	width, height float32
	lines         []TextLine
	objects       []TextObject
	spans         []ui.Span

	paint           func(p *ui.Painter, x, y float32, c style.Color)
	caret           func(index int) ui.Rect
	caretAt         func(p ui.TextCaretPosition) ui.Rect
	positionAt      func(point ui.Point) ui.TextCaretPosition
	moveCaret       func(p ui.TextCaretPosition, direction int) ui.TextCaretPosition
	selectionRanges func(anchor, caret ui.TextCaretPosition) []ui.TextInputRange
	selectionRects  func(ranges ...ui.TextInputRange) []ui.Rect
	previous        func(index int) int
	next            func(index int) int
}

func (n *native) Size() (float32, float32) { return n.width, n.height }

// Lines returns the layout's lines, from the top.
func (n *native) Lines() []TextLine { return n.lines }

// Objects returns the layout's inline objects.
func (n *native) Objects() []TextObject { return n.objects }

func (n *native) Caret(index int) ui.Rect { return n.caret(index) }

func (n *native) CaretAt(p ui.TextCaretPosition) ui.Rect { return n.caretAt(p) }

func (n *native) PositionAt(point ui.Point) ui.TextCaretPosition { return n.positionAt(point) }

func (n *native) IndexAt(point ui.Point) int { return n.positionAt(point).Index }

func (n *native) MoveCaret(p ui.TextCaretPosition, direction int) ui.TextCaretPosition {
	return n.moveCaret(p, direction)
}

func (n *native) SelectionRanges(anchor, caret ui.TextCaretPosition) []ui.TextInputRange {
	return n.selectionRanges(anchor, caret)
}

func (n *native) SelectionRects(ranges ...ui.TextInputRange) []ui.Rect {
	return n.selectionRects(ranges...)
}

func (n *native) PreviousBoundary(index int) int { return n.previous(index) }

func (n *native) NextBoundary(index int) int { return n.next(index) }

// draw paints the layout, its span styles included.
func (n *native) draw(p *ui.Painter, x, y float32, c style.Color) {
	if n == nil || n.paint == nil {
		return
	}
	n.paint(p, x, y, c)
}

// shapeNative shapes spans in font as shape says and wraps the v1 layout.
func shapeNative(spans []ui.Span, font Font, shape ui.TextShape) *native {
	if ShapeObserver != nil {
		ShapeObserver(spans, shape)
	}
	spans = slices.Clone(spans)
	l := ui.ShapeRichTextWith(spans, font.styleAttrs(), shape)
	units := make([]int, len(l.Runes)+1)
	for i, r := range l.Runes {
		units[i+1] = units[i] + utf16.RuneLen(r)
	}
	boundaries := graphemeBoundaries(l.Runes)
	runeAt := func(index int, forward bool) int {
		i, found := slices.BinarySearch(units, max(0, min(index, units[len(units)-1])))
		if !found && !forward {
			i--
		}
		b, found := slices.BinarySearch(boundaries, i)
		if !found {
			if forward {
				i = boundaries[b]
			} else {
				i = boundaries[b-1]
			}
		}
		return i
	}
	// Object metrics by rune offset, so an object glyph can be boxed
	// without decoding the shaper's encoded spans.
	objects := map[int][2]float32{}
	at := 0
	for _, sp := range spans {
		for range sp.Text {
			if sp.ObjectWidth > 0 {
				objects[at] = [2]float32{sp.ObjectHeight, sp.ObjectDescent}
			}
			at++
		}
	}
	n := &native{width: l.Width, height: l.Height, spans: spans}
	n.lines = make([]TextLine, len(l.Lines))
	for i, line := range l.Lines {
		n.lines[i] = TextLine{
			Rect:     ui.Rect{X: line.X, Y: line.Y, W: line.Width, H: line.Height},
			Baseline: line.Baseline, Ascent: line.Ascent, Descent: line.Descent,
			Start: units[line.Start], End: units[line.End],
			RTL: line.RTL,
		}
		for _, g := range line.Glyphs {
			if !g.Object {
				continue
			}
			m := objects[g.Cluster]
			n.objects = append(n.objects, TextObject{
				Index: units[g.Cluster],
				Rect:  ui.Rect{X: g.X, Y: g.Y - m[0], W: g.Advance, H: m[0] + m[1]},
			})
		}
	}
	n.paint = func(p *ui.Painter, x, y float32, c style.Color) {
		p.TextSpans(l, spans, x, y, c)
	}
	n.caret = func(index int) ui.Rect {
		x, y, h := l.Caret(runeAt(index, false))
		return ui.Rect{X: x, Y: y, W: 1, H: h}
	}
	n.caretAt = func(p ui.TextCaretPosition) ui.Rect {
		target := p
		target.Index = runeAt(p.Index, false)
		x, y, h := l.CaretAt(target)
		return ui.Rect{X: x, Y: y, W: 1, H: h}
	}
	n.positionAt = func(point ui.Point) ui.TextCaretPosition {
		p := l.PositionAt(point.X, point.Y)
		return ui.TextCaretPosition{Index: units[p.Index], Affinity: p.Affinity}
	}
	n.moveCaret = func(p ui.TextCaretPosition, direction int) ui.TextCaretPosition {
		target := p
		target.Index = runeAt(p.Index, false)
		next := l.MoveCaret(target, direction)
		return ui.TextCaretPosition{Index: units[next.Index], Affinity: next.Affinity}
	}
	n.selectionRanges = func(anchor, caret ui.TextCaretPosition) []ui.TextInputRange {
		var out []ui.TextInputRange
		for _, r := range l.SelectionRanges(anchor, caret) {
			out = append(out, ui.TextInputRange{Start: units[r.Start], End: units[r.End]})
		}
		return out
	}
	n.selectionRects = func(ranges ...ui.TextInputRange) []ui.Rect {
		var out []ui.Rect
		for _, r := range ranges {
			if r.Start > r.End {
				r.Start, r.End = r.End, r.Start
			}
			for _, b := range l.SelectionVisual(runeAt(r.Start, false), runeAt(r.End, true), false) {
				out = append(out, ui.Rect{X: b.X, Y: b.Y, W: b.W, H: b.H})
			}
		}
		return out
	}
	n.previous = func(index int) int {
		i := runeAt(index, false)
		b, _ := slices.BinarySearch(boundaries, i)
		return units[boundaries[max(0, b-1)]]
	}
	n.next = func(index int) int {
		i := runeAt(index, false)
		b, _ := slices.BinarySearch(boundaries, i)
		return units[boundaries[min(len(boundaries)-1, b+1)]]
	}
	return n
}

// graphemeBoundaries returns the start of every grapheme of runes, then
// its end, as the pre-1.0 text layout made them.
func graphemeBoundaries(runes []rune) []int {
	var seg segmenter.Segmenter
	seg.Init(runes)
	it := seg.GraphemeIterator()
	var out []int
	prev := 0
	for it.Next() {
		off := it.Grapheme().Offset
		// Keep an emoji sequence whole where the segmenter breaks after a
		// ZWJ (UAX #29 GB11).
		if off > 0 && runes[off-1] == '\u200D' && oneGrapheme(runes[prev:off+1]) {
			continue
		}
		out = append(out, off)
		prev = off
	}
	return append(out, len(runes))
}

// oneGrapheme reports whether runes are a single grapheme.
func oneGrapheme(runes []rune) bool {
	var seg segmenter.Segmenter
	seg.Init(runes)
	it := seg.GraphemeIterator()
	return it.Next() && !it.Next()
}
